package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// A conservative collector can see a spilled intermediate long after its last
// use. For programs with finalizers, release private copies once the enclosing
// expression is evaluated. A nested call or branch owns its own suffix.
func (f *fn) temporary(name string, t types.Type) {
	if f.temps != nil && !pointerless(t) {
		f.temps = append(f.temps, name)
	}
}

func (f *fn) releaseTemps(start int) {
	for _, name := range f.temps[start:] {
		f.line("go_zero(&%s, sizeof %s);", name, name)
	}
	f.temps = f.temps[:start]
}

func (f *fn) condition(e ast.Expr) string {
	if !f.g.callbacks {
		return f.expr(e)
	}
	f.temps = []string{}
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
			if name := f.localSlot(v); name != "" {
				f.line("go_zero(&%s, sizeof %s);", name, name)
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
	if !simple(name) {
		return ""
	}
	return name
}

// A last pointer argument may transfer its root directly to the callee.
// Restrict this to a direct call with a single operand so no other argument
// can observe the caller's slot during evaluation.
func (f *fn) lastPointer(e *ast.CallExpr, sig *types.Signature) string {
	if e != f.lastCall || len(e.Args) != 1 || sig.Params().Len() != 1 || pointee(sig.Params().At(0).Type()) == nil {
		return ""
	}
	arg := ast.Unparen(e.Args[0])
	a, address := arg.(*ast.UnaryExpr)
	if address && a.Op == token.AND {
		arg = ast.Unparen(a.X)
	}
	if id, ok := arg.(*ast.Ident); ok {
		for _, v := range f.lastVars {
			if f.info.Uses[id] == v && f.boxed[v] == address {
				return f.localSlot(v)
			}
		}
	}
	return ""
}
