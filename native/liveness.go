package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"
)

type heldTemp struct {
	name  string
	typ   types.Type
	bytes bool
}

// A conservative collector can see a spilled intermediate long after its last
// use. For programs with finalizers, release private copies once the enclosing
// expression is evaluated. A nested call or branch owns its own suffix.
func (f *fn) temporary(name string, t types.Type) {
	if f.temps != nil && !pointerless(t) {
		f.temps = append(f.temps, heldTemp{name: name, typ: t})
	}
}

// A typed assignment can leave padding visible to the conservative
// collector. For small struct and tuple results, overlay the private slot with
// a byte array so a single volatile assignment also clears the padding.
func paddedRecord(t types.Type) bool {
	record, ok := under(t).(*types.Struct)
	if !ok {
		return false
	}
	n := sizes.Sizeof(record)
	return n > 0 && n <= copyLimit && !pointerless(record) && !wordRecord(record)
}

func (f *fn) byteResult(t types.Type) bool {
	if f.temps == nil {
		return false
	}
	if paddedRecord(t) {
		return true
	}
	r, ok := t.(*types.Tuple)
	if !ok || pointerless(r) || wordRecord(r) {
		return false
	}
	// Bound the size of the zero literal, rounding each field up to a word.
	left := int64(copyLimit)
	for i := range r.Len() {
		n := sizes.Sizeof(r.At(i).Type())
		if n < 0 || n > left {
			return false
		}
		left -= (n + 7) &^ 7
	}
	return true
}

// A new unboxed variable can own the whole private result of its initializer.
// Move the clear from the end of the expression to the variable's last use.
// A tuple field, conversion or previously assigned variable is not this slot.
func (f *fn) takeResult(object types.Object, t types.Type, value string) bool {
	if len(f.temps) == 0 || f.boxed[object] || f.again {
		return false
	}
	last := len(f.temps) - 1
	temp := f.temps[last]
	if !types.Identical(t, temp.typ) {
		return false
	}
	if !temp.bytes {
		if value != temp.name || !strings.HasPrefix(value, "v_") {
			return false
		}
		f.temps = f.temps[:last]
		f.names[object] = value
		return true
	}
	if value != temp.name+".v" {
		return false
	}
	if f.byteLocals == nil {
		f.byteLocals = make(map[types.Object]string)
	}
	f.temps = f.temps[:last]
	f.byteLocals[object] = temp.name
	f.names[object] = value
	return true
}

// Use an overlay rather than a typed zero so the volatile store spans
// every byte of a small padded record, including any trailing padding.
func (f *fn) byteSlot(result string, t types.Type, value string) {
	c := f.g.c(t)
	f.line("union { %s v; struct Clear_%s { uint8_t bytes[sizeof(%s)]; } volatile clear; } %s;", c, result, c, result)
	f.line("%s.v = %s;", result, value)
}

func (f *fn) clearBytes(name string) {
	f.line("%s.clear = (struct Clear_%s){};", name, name)
}

func (f *fn) releaseTemps(start int) {
	for _, temp := range f.temps[start:] {
		if temp.bytes {
			f.clearBytes(temp.name)
		} else {
			f.releaseSlot(temp.name, temp.typ)
		}
	}
	f.temps = f.temps[:start]
}

func (f *fn) releaseSlot(name string, t types.Type) {
	f.out = append(f.out, f.g.clearSlot("&"+name, t))
}

// A small record of whole words has no padding that a typed zero could
// leave visible to the conservative stack scanner. Limit the literal size
// and leave opaque pointer slots and padded records to the byte clear.
func wordRecord(t types.Type) bool {
	word := func(t types.Type) bool {
		switch u := under(t).(type) {
		case *types.Basic:
			return isString(t) || sizes.Sizeof(u) == 8
		case *types.Pointer, *types.Map, *types.Signature, *types.Chan, *types.Slice, *types.Interface:
			return true
		}
		return false
	}
	var n int
	var field func(int) *types.Var
	switch u := under(t).(type) {
	case *types.Struct:
		n, field = u.NumFields(), u.Field
	case *types.Tuple:
		n, field = u.Len(), u.At
	default:
		return false
	}
	if n == 0 || n > 4 {
		return false
	}
	for i := range n {
		if !word(field(i).Type()) {
			return false
		}
	}
	return true
}

func (g *gen) clearSlot(address string, t types.Type) string {
	// Clear private headers and pointers with a single typed volatile
	// assignment. Other slots can have padding or an opaque C type.
	_, slice := under(t).(*types.Slice)
	if isString(t) || slice || isInterface(t) || (scalar(t) && under(t) != types.Typ[types.UnsafePointer]) || wordRecord(t) {
		return fmt.Sprintf("*(%s volatile *)%s = %s;", g.c(t), address, g.zero(t))
	}
	return fmt.Sprintf("go_release(%s, sizeof *%s);", address, address)
}

func (f *fn) condition(e ast.Expr) string {
	if !f.g.callbacks {
		return f.expr(e)
	}
	f.temps = []heldTemp{}
	v := f.expr(e)
	if len(f.temps) != 0 {
		v = f.tmp(types.Typ[types.Bool], v)
		f.releaseTemps(0)
	}
	f.temps = nil
	return v
}

// The last outer statement mentioning a local is a safe boundary even when
// that statement contains loops and closures. A goto may cross the boundary
// backwards. Never change results, captured cells or address-taken storage.
func (f *fn) statements(body *ast.BlockStmt) {
	if !f.g.callbacks || f.again {
		f.block(body.List)
		return
	}
	last := map[*types.Var]int{}
	for i, s := range body.List {
		ast.Inspect(s, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if v, ok := f.info.Uses[id].(*types.Var); ok && !v.IsField() {
					last[v] = i
				}
			}
			return true
		})
	}
	dead := make([][]*types.Var, len(body.List))
	for v, i := range last {
		if v.Kind() == types.ResultVar || v.Parent() == nil || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
			continue
		}
		// Only parameters and locals declared in this outer block are in
		// scope here. Captures from another function have a different scope.
		if v.Parent().Pos() > body.Pos() || v.Parent().End() != body.End() {
			continue
		}
		if f.boxed[v] || !pointerless(subst(v.Type(), f.with)) {
			dead[i] = append(dead[i], v)
			// A copied local has no call result slot to adopt. Reserve an overlay
			// only for variables that will actually be cleared after their last use.
			if _, ret := body.List[i].(*ast.ReturnStmt); !ret && !f.boxed[v] && v.Pos() > body.Pos() && paddedRecord(subst(v.Type(), f.with)) {
				if f.byteLocals == nil {
					f.byteLocals = make(map[types.Object]string)
				}
				f.byteLocals[v] = ""
			}
		}
	}
	for i, s := range body.List {
		if expr, ok := s.(*ast.ExprStmt); ok {
			f.lastCall, _ = ast.Unparen(expr.X).(*ast.CallExpr)
			f.lastVars = dead[i]
		}
		f.stmt(s)
		f.lastCall, f.lastVars = nil, nil
		if _, ret := s.(*ast.ReturnStmt); ret {
			continue
		}
		sort.Slice(dead[i], func(a, b int) bool { return dead[i][a].Pos() < dead[i][b].Pos() })
		for _, v := range dead[i] {
			if slot := f.byteLocals[v]; slot != "" {
				f.clearBytes(slot)
			} else if name := f.localSlot(v); name != "" {
				t := subst(v.Type(), f.with)
				if f.boxed[v] {
					t = types.NewPointer(t)
				}
				f.releaseSlot(name, t)
			}
		}
	}
}

// For a shared heap cell only the local reference can be dropped. Pending
// defers, slices and escaping closures can still refer to the cell itself.
func (f *fn) localSlot(v *types.Var) string {
	name := f.names[v]
	if f.boxed[v] {
		name = strings.TrimSuffix(strings.TrimPrefix(name, "(*"), ")")
	}
	if !simple(name) && f.byteLocals[v] == "" {
		return ""
	}
	return name
}

// Hand the callee a slot it can consume. This avoids leaving a stale copy
// in the C argument area or a helper's return slot across a collection.
// No later argument can observe the transfer or take another reference.
func (f *fn) transfer(e *ast.CallExpr, obj *types.Func, name string, sig *types.Signature, args []string) string {
	if len(args) == 0 || len(args) != len(e.Args) || sig.Variadic() || sig.Recv() != nil {
		return name
	}
	for i, a := range e.Args[1:] {
		if f.info.Types[a].Value != nil {
			continue
		}
		// Plain variables passed by value are read before the callee clears
		// the slot. Exclude conversions, address-taking and computed operands.
		id, ok := ast.Unparen(a).(*ast.Ident)
		if !ok || !simple(args[i+1]) || !types.Identical(f.t(a), sig.Params().At(i+1).Type()) {
			return name
		}
		if _, ok := f.info.Uses[id].(*types.Var); !ok {
			return name
		}
	}
	t := sig.Params().At(0).Type()
	if !types.Identical(t, f.t(e.Args[0])) || pointerless(t) {
		return name
	}
	var slot string
	if e == f.lastCall {
		arg := ast.Unparen(e.Args[0])
		a, ok := arg.(*ast.UnaryExpr)
		address := ok && a.Op == token.AND
		if address {
			arg = ast.Unparen(a.X)
		}
		if id, ok := arg.(*ast.Ident); ok {
			for _, v := range f.lastVars {
				if f.info.Uses[id] == v && f.boxed[v] == address {
					slot = f.localSlot(v)
				}
			}
		}
	}
	// A fresh slice header is also private, even in a multi-result call.
	if _, ok := under(t).(*types.Slice); ok && slices.ContainsFunc(f.temps, func(v heldTemp) bool { return v.name == args[0] }) {
		slot = args[0]
	}
	if slot == "" {
		return name
	}
	// Only a generated Go body can consume a slot. Intrinsics, linked bodies
	// and wrappers have a different calling convention.
	for _, made := range f.g.instances[obj.Origin()] {
		if made.name != name || f.g.declared[made.fn].Body == nil || builtIn[qualified(made.fn)] {
			continue
		}
		if f.g.moves == nil {
			f.g.moves = map[string]*types.Signature{}
		}
		if f.g.moves[name] == nil {
			f.g.moves[name] = sig
			fmt.Fprintf(&f.g.prototypes, "%s;\n", f.g.moveHead(name, sig))
		}
		args[0] = "&" + slot
		return "move_" + name
	}
	return name
}

type functionBody struct{ name, head, body string }

func (g *gen) moveHead(name string, sig *types.Signature) string {
	params, _ := g.params(sig)
	params[0] = g.c(sig.Params().At(0).Type()) + " *slot"
	return fmt.Sprintf("static %s move_%s(%s)", g.result(sig), name, strings.Join(params, ", "))
}

// Both entry points share one body. Ordinary calls pass a private copy.
func (g *gen) writeBody(out *strings.Builder, b functionBody) {
	if sig := g.moves[b.name]; sig != nil {
		_, args := g.params(sig)
		args[0] = "&p0"
		ret := ""
		if sig.Results().Len() != 0 {
			ret = "return "
		}
		fmt.Fprintf(out, "%s {\n  %smove_%s(%s);\n}\n\n", b.head, ret, b.name, strings.Join(args, ", "))
		t := sig.Params().At(0).Type()
		fmt.Fprintf(out, "%s {\n  %s p0 = *slot;\n  %s\n%s}\n\n", g.moveHead(b.name, sig), g.c(t), g.clearSlot("slot", t), b.body)
		return
	}
	fmt.Fprintf(out, "%s {\n%s}\n\n", b.head, b.body)
}
