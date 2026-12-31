package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"strconv"
	"strings"
)

// capture runs EMIT, which returns an operand, and gives back the lines that
// the operand needs first.
func (f *fn) capture(emit func() string) (lines []string, value string) {
	lines = f.apart(func() { value = emit() })
	return
}

func (f *fn) constant(pos token.Pos, v constant.Value, t types.Type) string {
	if isInterface(t) {
		t = types.Default(t)
	}
	b, ok := under(t).(*types.Basic)
	if !ok {
		unsupported(pos, "constant of type %s", t)
	}
	info := b.Info()
	switch {
	case info&types.IsBoolean != 0:
		if constant.BoolVal(v) {
			return "1"
		}
		return "0"
	case info&types.IsString != 0:
		return literal(constant.StringVal(v))
	case info&types.IsInteger != 0:
		v = constant.ToInt(v)
		if info&types.IsUnsigned != 0 {
			n, _ := constant.Uint64Val(v)
			return fmt.Sprintf("%dull", n)
		}
		n, _ := constant.Int64Val(v)
		if n == math.MinInt64 {
			return "(-9223372036854775807ll - 1)"
		}
		if n < 0 {
			return fmt.Sprintf("(%dll)", n)
		}
		if n <= math.MaxInt32 && b.Kind() != types.Int && b.Kind() != types.Int64 && b.Kind() != types.UntypedInt {
			return strconv.FormatInt(n, 10)
		}
		return fmt.Sprintf("%dll", n)
	case info&types.IsFloat != 0:
		if b.Kind() == types.Float32 {
			n, _ := constant.Float32Val(v)
			return "(float)" + float(float64(n))
		}
		n, _ := constant.Float64Val(v)
		return float(n)
	case info&types.IsComplex != 0:
		re, _ := constant.Float64Val(constant.Real(v))
		im, _ := constant.Float64Val(constant.Imag(v))
		return fmt.Sprintf("(%s){%s, %s}", f.g.c(t), float(re), float(im))
	}
	unsupported(pos, "constant of type %s is not supported yet", t)
	return ""
}

func float(n float64) string {
	s := strconv.FormatFloat(n, 'g', 17, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	if n < 0 {
		return "(" + s + ")"
	}
	return s
}

func literal(s string) string {
	if s == "" {
		return "(GoString){0}"
	}
	return fmt.Sprintf("GO_TEXT(%s, %d)", quote(s), len(s))
}

// discard evaluates a statement expression, whose value nobody reads.
func (f *fn) discard(e ast.Expr) string {
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		return f.call(call, true)
	}
	return "(void)" + f.expr(e)
}

// expr returns a C operand for E after emitting the statements it needs.
func (f *fn) expr(e ast.Expr) string {
	tv := f.info.Types[e]
	if tv.Value != nil {
		return f.constant(e.Pos(), tv.Value, f.t(e))
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return f.expr(e.X)
	case *ast.Ident:
		return f.ident(e)
	case *ast.BasicLit:
	case *ast.FuncLit:
		value, _ := f.literalFunction(e)
		return value
	case *ast.CompositeLit:
		return f.composite(e, f.t(e))
	case *ast.SelectorExpr:
		return f.selector(e)
	case *ast.IndexExpr:
		return f.index(e)
	case *ast.IndexListExpr:
		return f.function(e)
	case *ast.SliceExpr:
		return f.tmp(f.t(e), f.slice(e))
	case *ast.StarExpr:
		return f.place(e)
	case *ast.TypeAssertExpr:
		to := f.t(e)
		if tuple, ok := to.(*types.Tuple); ok {
			to = tuple.At(0).Type()
		}
		value := f.tmp(f.t(e.X), f.expr(e.X))
		f.line("if (!%s) go_assert_failed(%s, %s, %s);", f.holds(value, to), value, f.g.descriptor(f.t(e.X)), f.g.descriptor(to))
		if isInterface(to) {
			return value
		}
		return f.unbox(value, to)
	case *ast.CallExpr:
		return f.call(e, false)
	case *ast.UnaryExpr:
		return f.unary(e)
	case *ast.BinaryExpr:
		return f.binaryExpr(e)
	}
	unsupported(e.Pos(), "%T is not supported yet", e)
	return ""
}

func (f *fn) ident(e *ast.Ident) string {
	object := f.info.Uses[e]
	if object == nil {
		object = f.info.Defs[e]
	}
	switch o := object.(type) {
	case *types.Nil:
		return "0"
	case *types.Const:
		return f.constant(e.Pos(), o.Val(), f.t(e))
	case *types.Func:
		return f.function(e)
	case *types.Var:
		if name := f.names[o]; name != "" {
			return name
		}
		if o.Pkg() != nil && o.Parent() == o.Pkg().Scope() {
			return f.g.global(o)
		}
		unsupported(e.Pos(), "variable %s has no storage", e.Name)
	}
	unsupported(e.Pos(), "%s is not a value", e.Name)
	return ""
}

// instanceOf finds the function E names, with its type arguments.
func (f *fn) instanceOf(e ast.Expr) (*types.Func, string) {
	switch x := ast.Unparen(e).(type) {
	case *ast.IndexExpr:
		return f.instanceOf(x.X)
	case *ast.IndexListExpr:
		return f.instanceOf(x.X)
	case *ast.SelectorExpr:
		if f.info.Selections[x] == nil {
			return f.instanceOf(x.Sel)
		}
	case *ast.Ident:
		if object, ok := f.info.Uses[x].(*types.Func); ok {
			with := map[*types.TypeParam]types.Type{}
			params, args := object.Origin().Signature().TypeParams(), f.info.Instances[x].TypeArgs
			for i := range params.Len() {
				with[params.At(i)] = subst(args.At(i), f.with)
			}
			return object, f.g.functionAt(object, with, x.Pos())
		}
	}
	return nil, ""
}

func (f *fn) sigOf(e ast.Expr) *types.Signature { return under(f.t(e)).(*types.Signature) }

func (g *gen) params(sig *types.Signature) (params, args []string) {
	for i := range sig.Params().Len() {
		params = append(params, fmt.Sprintf("%s p%d", g.c(sig.Params().At(i).Type()), i))
		args = append(args, fmt.Sprintf("p%d", i))
	}
	return
}

// function makes a function value for a declared function.
func (f *fn) function(e ast.Expr) string {
	object, name := f.instanceOf(e)
	if object == nil {
		at := ast.Unparen(e)
		if x, ok := at.(*ast.IndexExpr); ok {
			at = ast.Unparen(x.X)
		} else if x, ok := at.(*ast.IndexListExpr); ok {
			at = ast.Unparen(x.X)
		}
		if s, ok := at.(*ast.SelectorExpr); ok && f.info.Selections[s] != nil {
			return f.method(s, f.sigOf(e))
		}
		unsupported(e.Pos(), "function value %s is not supported yet", types.ExprString(e))
	}
	if value := f.g.values[name]; value != "" {
		return value
	}
	sig := f.sigOf(e)
	params, args := f.g.params(sig)
	enter, body := f.next("enter"), name+"("+strings.Join(args, ", ")+")"
	if sig.Results().Len() > 0 {
		body = "return " + body
	}
	if !f.g.canRecover(object) {
		body = "go_called = 0;\n  " + body
	}
	head := fmt.Sprintf("static %s %s(%s)", f.g.result(sig), enter, strings.Join(append([]string{"void *env"}, params...), ", "))
	fmt.Fprintf(&f.g.prototypes, "%s;\n", head)
	fmt.Fprintf(&f.g.code, "%s {\n  (void)env;\n  %s;\n}\n\n", head, body)
	value := "(&" + enter + "_value)"
	fmt.Fprintf(&f.g.data, "static GoFunc %s_value = {K_%s};\n", enter, enter)
	f.g.add(f.g.shapeOf(sig), enter)
	if s := f.g.sources; s != nil {
		s.wrappers[enter] = name
		if strings.HasPrefix(name, "gort_") {
			s.entries[name] = f.g.site(functionName(object), object.Pos(), 0)
		}
	}
	f.g.values[name] = value
	return value
}

func (f *fn) literalFunction(e *ast.FuncLit) (string, string) {
	sig := f.sigOf(e)
	name, env := f.next("func"), f.next("env")
	inner := &fn{g: f.g, info: f.info, with: f.with, sig: f.info.TypeOf(e).(*types.Signature), names: map[types.Object]string{}, boxed: f.boxed}
	if f.g.sources != nil {
		f.literalCount++
		prefix := f.sourceName + ".func"
		if strings.Contains(f.sourceName, ".func") {
			prefix = f.sourceName + "."
		}
		inner.traceStart(name, fmt.Sprint(prefix, f.literalCount), e.Pos())
	}
	fields, stores := f.captured(inner, e.Body, env)
	if !recovering(f.info, e.Body) {
		inner.line("go_called = 0;")
	}
	inner.body(e.Type, e.Body)
	params, _ := f.g.params(sig)
	f.closure(name, env, fields, stores, f.g.result(sig), params, inner.text())
	return "(&" + env + "->head)", name
}

func uses(info *types.Info, root ast.Node, object types.Object) bool {
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		if name, ok := n.(*ast.Ident); ok && info.Uses[name] == object {
			found = true
		}
		return !found
	})
	return found
}

// Initialize addressed aggregates directly in their zeroed heap block. A
// temporary copy of a compressor's tables can exhaust the ZX shadow stack.
func (f *fn) literalAddress(e *ast.CompositeLit, t types.Type) string {
	switch under(t).(type) {
	case *types.Struct, *types.Array:
		p := f.next("p")
		f.temporary(p, types.NewPointer(t))
		f.line("%s *%s = %s;", f.g.c(t), p, f.g.allocate(t, ""))
		f.compositeInto(e, t, "(*"+p+")")
		return p
	}
	return f.addressOf(f.composite(e, t), t)
}

func (f *fn) composite(e *ast.CompositeLit, t types.Type) string {
	return f.compositeInto(e, t, "")
}

func (f *fn) compositeInto(e *ast.CompositeLit, t types.Type, dest string) string {
	if elem := pointee(t); elem != nil {
		return f.literalAddress(e, elem)
	}
	inner := func(x ast.Expr, to types.Type) string {
		if literal, ok := x.(*ast.CompositeLit); ok && literal.Type == nil {
			return f.composite(literal, to)
		}
		return f.convert(f.expr(x), f.t(x), to)
	}
	// Nested literals share the enclosing aggregate's fresh zeroed storage.
	assign := func(at string, x ast.Expr, to types.Type) {
		if lit, ok := ast.Unparen(x).(*ast.CompositeLit); ok && (lit.Type == nil || types.Identical(f.t(lit), to)) {
			switch under(to).(type) {
			case *types.Struct, *types.Array:
				f.compositeInto(lit, to, at)
				return
			}
		}
		f.line("%s = %s;", at, inner(x, to))
	}
	switch u := under(t).(type) {
	case *types.Struct:
		value := dest
		if dest == "" {
			if len(e.Elts) == 0 {
				return f.g.zero(t)
			}
			value = f.tmp(t, f.g.zero(t))
		}
		for i, item := range e.Elts {
			if pair, ok := item.(*ast.KeyValueExpr); ok {
				// A key can name a field of an embedded struct.
				name := pair.Key.(*ast.Ident)
				_, path, _ := types.LookupFieldOrMethod(t, true, f.info.Uses[name].Pkg(), name.Name)
				at, of := value, t
				for _, step := range path {
					if elem := pointee(of); elem != nil {
						f.line("if (!%s) %s = %s;", at, at, f.g.allocate(elem, ""))
						at, of = at+"->", elem
					} else {
						at += "."
					}
					s := under(of).(*types.Struct)
					at, of = at+fieldName(s, step), s.Field(step).Type()
				}
				assign(at, pair.Value, of)
				continue
			}
			field := u.Field(i)
			if field.Name() == "_" {
				f.line("(void)%s;", inner(item, field.Type()))
			} else {
				assign(value+"."+fieldName(u, i), item, field.Type())
			}
		}
		return value
	case *types.Map:
		value := f.tmp(t, f.makeMap(u, fmt.Sprint(len(e.Elts))))
		for _, item := range e.Elts {
			pair := item.(*ast.KeyValueExpr)
			key := f.tmp(u.Key(), inner(pair.Key, u.Key()))
			f.storeMap(&mapTarget{value, key, u}, inner(pair.Value, u.Elem()))
		}
		return value
	case *types.Array, *types.Slice:
		var elem types.Type
		at, size := int64(0), int64(0)
		type entry struct {
			at int64
			e  ast.Expr
		}
		var entries []entry
		for _, item := range e.Elts {
			if pair, ok := item.(*ast.KeyValueExpr); ok {
				at, _ = constant.Int64Val(constant.ToInt(f.info.Types[pair.Key].Value))
				item = pair.Value
			}
			entries = append(entries, entry{at, item})
			at++
			size = max(size, at)
		}
		target := ""
		value := dest
		if dest == "" {
			value = f.next("t")
			f.temporary(value, t)
		}
		if s, ok := u.(*types.Slice); ok {
			elem = s.Elem()
			// Constant tables of plain numbers and text need no code.
			f.line("%s %s = {%s, %d, %d};", f.g.c(t), value, f.g.allocate(elem, fmt.Sprint(size)), size, size)
			target = value + ".p"
		} else {
			elem = u.(*types.Array).Elem()
			if dest == "" {
				f.line("%s %s = %s;", f.g.c(t), value, f.g.zero(t))
			}
			target = value + ".v"
		}
		if zeroSize(elem) {
			for _, item := range entries {
				f.line("(void)%s;", inner(item.e, elem))
			}
			return value
		}
		if static := f.table(entries2(len(entries), func(i int) (int64, ast.Expr) { return entries[i].at, entries[i].e }), elem, size); static != "" {
			f.line("go_copy(%s, %s, %d * (int64_t)sizeof(%s));", target, static, size, f.g.c(elem))
			return value
		}
		for _, item := range entries {
			assign(fmt.Sprintf("%s[%d]", target, item.at), item.e, elem)
		}
		return value
	}
	unsupported(e.Pos(), "literal of type %s is not supported yet", t)
	return ""
}

type placed struct {
	at int64
	e  ast.Expr
}

func entries2(n int, get func(int) (int64, ast.Expr)) []placed {
	list := make([]placed, n)
	for i := range list {
		list[i].at, list[i].e = get(i)
	}
	return list
}

// table writes constant numeric elements as static data.
func (f *fn) table(entries []placed, elem types.Type, size int64) string {
	if len(entries) < 4 || basicInfo(elem)&types.IsNumeric == 0 {
		return ""
	}
	values := make([]string, size)
	for i := range values {
		values[i] = "0"
	}
	for _, item := range entries {
		tv := f.info.Types[item.e]
		if tv.Value == nil {
			return ""
		}
		values[item.at] = f.constant(item.e.Pos(), tv.Value, elem)
	}
	name := f.next("table")
	fmt.Fprintf(&f.g.data, "static const %s %s[] = {%s};\n", f.g.c(elem), name, strings.Join(values, ", "))
	return name
}

func (f *fn) makeMap(u *types.Map, size string) string {
	return fmt.Sprintf("go_map_new(%s, %s, %s)", f.g.descriptor(u.Key()), f.g.descriptor(u.Elem()), size)
}

func (f *fn) addressOf(value string, t types.Type) string {
	p := f.next("p")
	f.temporary(p, types.NewPointer(t))
	f.line("%s *%s = %s;", f.g.c(t), p, f.g.allocate(t, ""))
	f.line("*%s = %s;", p, value)
	return p
}

// field follows a selection path from VALUE of type T.
func (f *fn) field(value string, t types.Type, path []int) (string, types.Type) {
	for _, i := range path {
		if elem := pointee(t); elem != nil {
			if !strings.HasPrefix(value, "t_") && !strings.HasPrefix(value, "p") || strings.ContainsAny(value, ".-*(") {
				value = f.tmp(t, value)
			}
			f.line("GO_CHECK(%s);", value)
			value, t = value+"->", elem
		} else {
			value += "."
		}
		s := under(t).(*types.Struct)
		value, t = value+fieldName(s, i), s.Field(i).Type()
	}
	return value, t
}

func (f *fn) selector(e *ast.SelectorExpr) string {
	s := f.info.Selections[e]
	if s == nil {
		switch o := f.info.Uses[e.Sel].(type) {
		case *types.Var:
			return f.g.global(o)
		case *types.Func:
			// The whole selector carries the signature inferred by its caller.
			return f.function(e)
		}
		unsupported(e.Pos(), "%s is not a value", e.Sel.Name)
	}
	if s.Kind() == types.FieldVal {
		value, _ := f.field(f.operand(e.X), f.t(e.X), f.path(s, e))
		return value
	}
	return f.method(e, f.sigOf(e))
}

// method makes a function value of signature SIG for the method that E names.
func (f *fn) method(e *ast.SelectorExpr, sig *types.Signature) string {
	s := f.info.Selections[e]
	params, args := f.g.params(sig)
	name := f.next("method")
	if f.g.sources != nil {
		method := s.Obj().(*types.Func)
		display := functionName(method)
		if s.Kind() == types.MethodVal {
			display += "-fm"
		}
		f.g.sources.entries[name] = f.g.site(display, method.Pos(), 0)
	}
	inner := &fn{g: f.g, info: f.info, with: f.with, sig: sig, names: map[types.Object]string{}}
	body := ""
	var fields, stores []string
	env := f.next("env")
	if s.Kind() == types.MethodExpr {
		recv := subst(s.Recv(), f.with)
		chosen := f.lookup(recv, s.Obj().(*types.Func), e.Pos())
		if !f.g.canRecover(chosen.Obj().(*types.Func)) {
			inner.line("go_called = 0;")
		}
		body = inner.callMethod(e.Pos(), args[0], recv, chosen, f.chosenTypes(e.Sel, chosen), args[1:])
	} else {
		// The receiver is evaluated now, not when the value is called.
		recv := f.t(e.X)
		chosen := f.lookupOn(recv, s.Obj().(*types.Func), e.Pos())
		with := f.chosenTypes(e.Sel, chosen)
		path, method := chosen.Index(), chosen.Obj().(*types.Func)
		base := ""
		if !isInterface(recv) && pointee(recv) == nil {
			base = f.place(e.X)
		} else {
			base = f.operand(e.X)
		}
		value, at := f.field(base, recv, path[:len(path)-1])
		switch wants := !isInterface(at) && pointee(method.Signature().Recv().Type()) != nil; {
		case isInterface(at):
			value = f.tmp(at, value)
			f.line("GO_CHECK(%s.t);", value)
		case wants && pointee(at) == nil:
			value, at = "&"+value, types.NewPointer(at)
		case !wants && pointee(at) != nil:
			value = f.tmp(at, value)
			f.line("GO_CHECK(%s);", value)
			value, at = "*"+value, pointee(at)
		}
		fields, stores = []string{f.g.c(at) + " a0;"}, []string{fmt.Sprintf("%s->a0 = %s;", env, value)}
		if !f.g.canRecover(method) {
			inner.line("go_called = 0;")
		}
		body = inner.callMethod(e.Pos(), "env->a0", at, f.lookupOn(at, method, e.Pos()), with, args)
	}
	if sig.Results().Len() > 0 {
		body = "return " + body
	}
	inner.line("%s;", body)
	f.closure(name, env, fields, stores, f.g.result(sig), params, inner.text())
	return "(&" + env + "->head)"
}

// path is the field path of S, looked up again when type parameters differ.
func (f *fn) path(s *types.Selection, e *ast.SelectorExpr) []int {
	if len(f.with.args) == 0 {
		return s.Index()
	}
	_, index, _ := types.LookupFieldOrMethod(f.t(e.X), true, s.Obj().Pkg(), s.Obj().Name())
	if index == nil {
		return s.Index()
	}
	return index
}

// lookup finds METHOD in the method set of T.
func (f *fn) lookup(t types.Type, method *types.Func, pos token.Pos) *types.Selection {
	chosen := types.NewMethodSet(t).Lookup(method.Pkg(), method.Name())
	if chosen == nil {
		unsupported(pos, "%s has no method %s", t, method.Name())
	}
	return chosen
}

func (f *fn) lookupOn(t types.Type, method *types.Func, pos token.Pos) *types.Selection {
	if pointee(t) == nil && !isInterface(t) {
		if chosen := types.NewMethodSet(t).Lookup(method.Pkg(), method.Name()); chosen != nil {
			return chosen
		}
		return f.lookup(types.NewPointer(t), method, pos)
	}
	return f.lookup(t, method, pos)
}

// operand is like expr but keeps an addressable operand in place.
func (f *fn) operand(e ast.Expr) string {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return f.ident(x)
	case *ast.CallExpr, *ast.TypeAssertExpr, *ast.CompositeLit:
		return f.tmp(f.t(e), f.expr(e))
	}
	return f.expr(e)
}

func (f *fn) deref(t types.Type, p string) string {
	if f.g.c(t) == "void *" {
		return "(*((" + f.g.c(pointee(t)) + " *)" + p + "))"
	}
	return "(*" + p + ")"
}

// place returns an assignable C expression for E.
func (f *fn) place(e ast.Expr) string {
	switch x := ast.Unparen(e).(type) {
	case *ast.StarExpr:
		p := f.expr(x.X)
		if !fixed(p) {
			p = f.tmp(f.t(x.X), p)
		}
		f.line("GO_CHECK(%s);", p)
		return f.deref(f.t(x.X), p)
	case *ast.CompositeLit:
		return f.tmp(f.t(x), f.expr(x))
	}
	return f.expr(e)
}

func simple(value string) bool {
	for _, c := range value {
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// element reads what a map holds for a key, or zero.
func (f *fn) element(m *mapTarget, t types.Type) string {
	found, value := f.next("found"), f.tmp(t, f.g.zero(t))
	f.line("%s *%s = %s;", f.g.c(t), found, m.find())
	f.line("if (%s) %s = *%s;", found, value, found)
	return value
}

func (f *fn) index(e *ast.IndexExpr) string {
	if tv := f.info.Types[e.X]; tv.IsType() || !tv.IsValue() {
		return f.function(e)
	}
	t := f.t(e.X)
	if _, ok := under(t).(*types.Signature); ok {
		return f.function(e)
	}
	if u, ok := under(t).(*types.Map); ok {
		m := f.mapIndex(e, true)
		return f.element(m, u.Elem())
	}
	base := f.operand(e.X)
	if _, isSlice := under(t).(*types.Slice); (isSlice || isString(t)) && !simple(base) {
		base = f.tmp(t, base)
	}
	mark := len(f.out)
	i := f.expr(e.Index)
	if len(f.out) > mark && simple(base) && !strings.HasPrefix(base, "t_") && f.localLength(e.X) == 0 {
		if _, isArray := under(t).(*types.Array); !isArray {
			f.hold2(mark, &base, t)
		}
	}
	if !simple(i) && f.info.Types[e.Index].Value == nil {
		i = f.tmp(types.Default(f.t(e.Index)), i)
	}
	// Only fault handlers need a site for an access proven in bounds.
	if f.safeIndex(e) {
		if f.g.faults {
			f.traceAt(e.Lbrack)
		}
		return elementAt(base+".p", i, f.t(e))
	}
	f.traceAt(e.Lbrack)
	count, items := "", ""
	switch u := under(t).(type) {
	case *types.Basic:
		count, items = base+".n", base+".p"
	case *types.Slice:
		count, items = base+".n", base+".p"
	case *types.Array:
		count, items = fmt.Sprint(u.Len()), base+".v"
	case *types.Pointer:
		if !simple(base) {
			base = f.tmp(t, base)
		}
		count, items = fmt.Sprint(under(u.Elem()).(*types.Array).Len()), base+"->v"
		f.line("GO_CHECK(%s);", base)
	}
	f.bound(e, i, count)
	return elementAt(items, i, f.t(e))
}

// ZX pointer arithmetic has a minimum stride of one. Check bounds with
// the Go index before mapping all zero-sized elements to the same address.
func elementAt(items, i string, elem types.Type) string {
	if zeroSize(elem) {
		i = "0"
	}
	return items + "[" + i + "]"
}

// A successful slice with constant bounds or matching i:i+n bounds has
// a fixed length. The slice expression itself still checks both bounds.
func (f *fn) sliceLength(e *ast.SliceExpr) int64 {
	integer := func(x ast.Expr) int64 {
		if v := f.info.Types[x].Value; v != nil {
			if n, ok := constant.Int64Val(constant.ToInt(v)); ok {
				return n
			}
		}
		return -1
	}
	if e.Low == nil {
		return integer(e.High)
	}
	if lo := integer(e.Low); lo >= 0 {
		if hi := integer(e.High); hi >= lo {
			return hi - lo
		}
		return 0
	}
	lo, ok := ast.Unparen(e.Low).(*ast.Ident)
	if !ok || !types.Identical(f.t(lo), types.Typ[types.Int]) {
		return 0
	}
	v, ok := f.info.Uses[lo].(*types.Var)
	if !ok || v.Parent() == nil || v.Parent() == v.Pkg().Scope() || f.boxed[v] {
		return 0
	}
	if add, ok := ast.Unparen(e.High).(*ast.BinaryExpr); ok && add.Op == token.ADD {
		if id, ok := ast.Unparen(add.X).(*ast.Ident); ok && f.info.Uses[lo] == f.info.Uses[id] {
			return integer(add.Y)
		}
	}
	return 0
}

func (f *fn) localLength(x ast.Expr) int64 {
	if id, ok := ast.Unparen(x).(*ast.Ident); ok {
		return f.lengths[f.info.Uses[id]]
	}
	return 0
}

// fitsRange proves that every possible integer value lies in [0, length).
func (f *fn) fitsRange(index ast.Expr, length int64) bool {
	if v := f.info.Types[index].Value; v != nil {
		i, exact := constant.Int64Val(constant.ToInt(v))
		return exact && i >= 0 && i < length
	}
	if t := f.t(index); basicInfo(t)&types.IsUnsigned != 0 {
		if bits := sizes.Sizeof(t) * 8; bits < 63 && length >= 1<<bits {
			return true
		}
	}
	if x, ok := ast.Unparen(index).(*ast.BinaryExpr); ok && x.Op == token.AND {
		for _, side := range []ast.Expr{x.X, x.Y} {
			if v := f.info.Types[side].Value; v != nil {
				if mask, exact := constant.Int64Val(v); exact && mask >= 0 && mask < length {
					return true
				}
			}
		}
	}
	return false
}

func (f *fn) safeIndex(e *ast.IndexExpr) bool {
	if !f.again && f.loopSafe[e] {
		return true
	}
	length := f.localLength(e.X)
	return length > 0 && f.fitsRange(e.Index, length)
}

func (f *fn) bound(e *ast.IndexExpr, i, n string) {
	if f.safeIndex(e) {
		return
	}
	t := f.t(e.X)
	if p := pointee(t); p != nil {
		t = p
	}
	if a, ok := under(t).(*types.Array); ok && f.fitsRange(e.Index, a.Len()) {
		return
	}
	f.line("GO_BOUND(%s, %s, %t);", i, n, basicInfo(f.t(e.Index))&types.IsUnsigned != 0)
}

// Preserve the signedness of each bound until we know which one failed.
func (f *fn) sliceFlags(e *ast.SliceExpr, byLength bool) int {
	flags := 0
	for i, b := range []ast.Expr{e.Low, e.High, e.Max} {
		if b != nil && basicInfo(f.t(b))&types.IsUnsigned != 0 {
			flags |= 1 << i
		}
	}
	if e.Slice3 {
		flags |= 8
	}
	if byLength {
		flags |= 16
	}
	return flags
}

func (f *fn) hold2(at int, value *string, t types.Type) {
	list := []string{*value}
	f.hold(at, list, func(int) types.Type { return t })
	*value = list[0]
}

// A valid size is nonnegative. Comparing the bounds as unsigned integers
// therefore rejects negative indices as well as indices past the end.
// The operands are already evaluated, including any side effects.
func (f *fn) sliceBounds(low, high, limit, size string, flags int) {
	var checks []string
	for _, pair := range [][2]string{{limit, size}, {high, limit}, {low, high}} {
		if pair[0] != pair[1] && pair[0] != "0" {
			checks = append(checks, fmt.Sprintf("(uint64_t)%s > (uint64_t)%s", pair[0], pair[1]))
		}
	}
	if len(checks) > 0 {
		f.line("if (%s) go_slice_failed(%s, %s, %s, %s, %d);", strings.Join(checks, " || "), low, high, limit, size, flags)
	}
}

type stringFields struct {
	header, data, length string
}

// slice checks the bounds and returns a header for immediate consumption.
// The caller decides whether the result needs private storage.
func (f *fn) slice(e *ast.SliceExpr) string {
	return f.sliceWithFields(e, nil)
}

// A signed machine-width local already has the representation used by
// the checks and header. Preserve casts for narrower or unsigned operands.
func (f *fn) directSliceBound(x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := f.info.Uses[id].(*types.Var)
	if !ok || v.Parent() == nil || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() || f.boxed[v] {
		return false
	}
	t := under(f.t(x))
	return t == types.Typ[types.Int] || t == types.Typ[types.Int64]
}

func (f *fn) sliceWithFields(e *ast.SliceExpr, fields *stringFields) string {
	t := f.t(e.X)
	low, high, limit := "0", "-1", "-1"
	base := ""
	// A later bound may overwrite an earlier index or the source header.
	effects := func(bound ast.Expr) bool {
		return bound != nil && runsWithInfo(bound, f.info)
	}
	maxRuns := effects(e.Max)
	highOrMaxRuns := maxRuns || effects(e.High)
	array, isArray := under(t).(*types.Array)
	if p := pointee(t); p != nil {
		array, isArray = under(p).(*types.Array)
		base = f.tmp(t, f.expr(e.X))
		f.line("GO_CHECK(%s);", base)
	} else if isArray {
		base = f.tmp(types.NewPointer(t), "&"+f.place(e.X))
	} else {
		// Reuse a local header only when no bound can change it. A call
		// may replace the source through an alias before we check the bounds.
		base = f.expr(e.X)
		if !simple(base) || highOrMaxRuns || effects(e.Low) {
			base = f.snapshot(t, base)
		}
	}
	bound := func(x ast.Expr, to *string, laterRuns bool) {
		if x == nil {
			return
		}
		value := f.expr(x)
		if !laterRuns && simple(value) && f.directSliceBound(x) {
			*to = value
			return
		}
		*to = f.tmp(types.Typ[types.Int], "(int64_t)"+paren(value))
	}
	bound(e.Low, &low, highOrMaxRuns)
	bound(e.High, &high, maxRuns)
	bound(e.Max, &limit, false)
	proven := !f.again && f.loopSafe[e]
	if !proven || f.g.faults {
		f.traceAt(e.Lbrack)
	}
	if isString(t) {
		size := base + ".n"
		high = orLength(e.High, high, size)
		if !proven {
			f.sliceBounds(low, high, size, size, f.sliceFlags(e, true))
		}
		data := base + ".p"
		if e.Low != nil {
			data = fmt.Sprintf("(%s == %s ? %s : %s + %s)", low, high, data, data, low)
		}
		length := high
		if e.Low != nil {
			length = "(" + high + " - " + low + ")"
		}
		header := fmt.Sprintf("(GoString){%s, %s}", data, length)
		if fields != nil {
			*fields = stringFields{"(" + header + ")", data, length}
		}
		return header
	}
	result := f.t(e)
	c := f.g.c(result)
	length, size, items := base+".n", base+".c", base+".p"
	if isArray {
		length = fmt.Sprint(array.Len())
		size, items = length, base+"->v"
	}
	high, limit = orLength(e.High, high, length), orLength(e.Max, limit, size)
	if !proven {
		f.sliceBounds(low, high, limit, size, f.sliceFlags(e, isArray))
	}
	if !zeroSize(under(result).(*types.Slice).Elem()) {
		items += fmt.Sprintf(" + (%s == %s ? 0 : %s)", limit, low, low)
	}
	return fmt.Sprintf("(%s){%s, %s - %s, %s - %s}", c, items, high, low, limit, low)
}

func orLength(e ast.Expr, value, length string) string {
	if e == nil {
		return length
	}
	return value
}

func paren(s string) string {
	if simple(s) {
		return s
	}
	return "(" + s + ")"
}

func (f *fn) unary(e *ast.UnaryExpr) string {
	t := f.t(e)
	switch e.Op {
	case token.AND:
		if literal, ok := ast.Unparen(e.X).(*ast.CompositeLit); ok {
			return f.literalAddress(literal, f.t(literal))
		}
		return "(&" + f.place(e.X) + ")"
	case token.ARROW:
		c := f.t(e.X)
		elem := under(c).(*types.Chan).Elem()
		from := f.tmp(c, f.expr(e.X))
		value := f.tmp(elem, f.g.zero(elem))
		f.line("go_receive(%s, &%s);", from, value)
		return value
	case token.NOT:
		return "(!" + f.expr(e.X) + ")"
	case token.ADD:
		return f.expr(e.X)
	case token.SUB:
		if basicInfo(t)&types.IsComplex != 0 {
			v := f.tmp(t, f.expr(e.X))
			return fmt.Sprintf("(%s){-%s.re, -%s.im}", f.g.c(t), v, v)
		}
		return fmt.Sprintf("((%s)-%s)", f.g.c(t), paren(f.expr(e.X)))
	case token.XOR:
		return fmt.Sprintf("((%s)~%s)", f.g.c(t), paren(f.expr(e.X)))
	}
	unsupported(e.Pos(), "operator %s is not supported yet", e.Op)
	return ""
}

// A lookup or comparison can read the bytes directly. A map insertion
// or a string stored for later use must retain its own copy.
func (f *fn) textOperand(e ast.Expr, borrow bool) string {
	if borrow {
		c, ok := ast.Unparen(e).(*ast.CallExpr)
		if ok && len(c.Args) == 1 && f.info.Types[c.Fun].IsType() && isString(f.t(c)) && isBytes(f.t(c.Args[0]), types.Uint8) {
			b := f.tmp(f.t(c.Args[0]), f.expr(c.Args[0]))
			return fmt.Sprintf("GO_TEXT(%s.p, %s.n)", b, b)
		}
	}
	return f.expr(e)
}

// Concatenate a chain in one allocation. Evaluate each operand in order,
// keeping constant subexpressions folded and conversion results alive.
func (f *fn) concat(e *ast.BinaryExpr) string {
	var parts []ast.Expr
	var collect func(ast.Expr)
	collect = func(x ast.Expr) {
		if b, ok := ast.Unparen(x).(*ast.BinaryExpr); ok && b.Op == token.ADD && f.info.Types[b].Value == nil {
			collect(b.X)
			collect(b.Y)
			return
		}
		parts = append(parts, x)
	}
	collect(e)
	if len(parts) == 2 {
		return ""
	}
	if len(parts) == 3 {
		var args []string
		for _, x := range parts {
			mark := len(f.out)
			v := f.expr(x)
			if len(f.out) > mark {
				f.hold(mark, args, func(int) types.Type { return types.Typ[types.String] })
			}
			args = append(args, v)
		}
		return f.tmp(f.t(e), "go_concat3("+strings.Join(args, ", ")+")")
	}
	name := f.next("parts")
	f.line("GoString %s[%d];", name, len(parts))
	for i, x := range parts {
		f.line("%s[%d] = %s;", name, i, f.expr(x))
	}
	result := f.tmp(f.t(e), fmt.Sprintf("go_concat_many(%s, %d)", name, len(parts)))
	if f.g.callbacks {
		f.line("go_release(%s, sizeof %s);", name, name)
	}
	return result
}

// A direct field path can supply both halves of a string header without
// a temporary when no code runs between the length and data reads.
func directHeader(value string) bool {
	for field := range strings.SplitSeq(value, ".") {
		if field == "" || !simple(field) {
			return false
		}
	}
	return true
}

// Bound constant comparison expansion to one cache line of literal data.
// This includes common timestamp layouts and protocol header names.
const literalCompareLimit = 64

// Compare short string constants without constructing a second header or
// dispatching on the width at run time. Evaluate the other operand once,
// and check its length before touching any of its bytes.
func (f *fn) literalEqual(value string, literal ast.Expr) string {
	v := f.info.Types[literal].Value
	if v == nil || v.Kind() != constant.String {
		return ""
	}
	s := constant.StringVal(v)
	if len(s) > literalCompareLimit {
		return ""
	}
	if len(s) == 0 {
		return fmt.Sprintf("((%s).n == 0)", value)
	}
	if !directHeader(value) {
		value = f.tmp(types.Typ[types.String], value)
	}
	if len(s) == 1 {
		return fmt.Sprintf("(%s.n == 1 && %s.p[0] == %d)", value, value, s[0])
	}
	return fmt.Sprintf("(%s.n == %d && !memcmp(%s.p, %s, %d))", value, len(s), value, quote(s), len(s))
}

// Combine adjacent tests of the same integer value. Keep the first checked load
// after any preceding && or || operands so an out-of-range index still panics
// exactly when the original expression would evaluate it.
func (f *fn) integerPair(e *ast.BinaryExpr) (ast.Expr, func() string) {
	lowOp, highOp, test := token.GEQ, token.LEQ, "<="
	if e.Op == token.LOR {
		lowOp, highOp, test = token.LSS, token.GTR, ">"
	}
	upper, ok := ast.Unparen(e.Y).(*ast.BinaryExpr)
	if !ok {
		return nil, nil
	}
	pair := e.Op == token.LOR && upper.Op == token.EQL || e.Op == token.LAND && upper.Op == token.NEQ
	if pair {
		lowOp, highOp = upper.Op, upper.Op
	}
	if upper.Op != highOp {
		return nil, nil
	}
	var prefix ast.Expr
	lower, ok := ast.Unparen(e.X).(*ast.BinaryExpr)
	if ok && lower.Op == e.Op {
		prefix = lower.X
		lower, ok = ast.Unparen(lower.Y).(*ast.BinaryExpr)
	}
	if !ok || lower.Op != lowOp {
		return nil, nil
	}
	same := func(x, y ast.Expr) bool {
		i, ok := ast.Unparen(x).(*ast.Ident)
		j, match := ast.Unparen(y).(*ast.Ident)
		return ok && match && f.info.Uses[i] != nil && f.info.Uses[i] == f.info.Uses[j]
	}
	// Subtraction modulo 2^32 preserves an inclusive interval for any
	// operand up to 32 bits, including signed ranges crossing zero.
	basic, ok := under(f.t(lower.X)).(*types.Basic)
	if !ok {
		return nil, nil
	}
	switch basic.Kind() {
	case types.Int8, types.Int16, types.Int32, types.Uint8, types.Uint16, types.Uint32:
	default:
		return nil, nil
	}
	if !same(lower.X, upper.X) {
		a, ok := ast.Unparen(lower.X).(*ast.IndexExpr)
		b, match := ast.Unparen(upper.X).(*ast.IndexExpr)
		if !ok || !match || !same(a.X, b.X) {
			return nil, nil
		}
		if !same(a.Index, b.Index) {
			i, j := f.info.Types[a.Index].Value, f.info.Types[b.Index].Value
			if i == nil || j == nil || !constant.Compare(i, token.EQL, j) {
				return nil, nil
			}
		}
		if _, slice := under(f.t(a.X)).(*types.Slice); !slice && !isString(f.t(a.X)) {
			return nil, nil
		}
	}
	x, y := f.info.Types[lower.Y].Value, f.info.Types[upper.Y].Value
	if x == nil || y == nil {
		return nil, nil
	}
	lo, exact := constant.Int64Val(constant.ToInt(x))
	hi, valid := constant.Int64Val(constant.ToInt(y))
	if !exact || !valid || lo < -1<<31 || lo > 1<<32-1 || hi < -1<<31 || hi > 1<<32-1 {
		return nil, nil
	}
	// Two constants that differ in a single bit describe exactly the two
	// values obtained by ignoring that bit, for example 'e' and 'E'.
	if pair {
		bit := uint32(lo) ^ uint32(hi)
		if bit == 0 || bit&(bit-1) != 0 {
			return nil, nil
		}
		return prefix, func() string {
			return fmt.Sprintf("(((uint32_t)(%s) | %du) %s %du)", f.expr(lower.X), bit, upper.Op, uint32(lo)|bit)
		}
	}
	if lo > hi {
		return nil, nil
	}
	return prefix, func() string {
		value := f.expr(lower.X)
		if lo == 0 {
			return fmt.Sprintf("((uint32_t)(%s) %s %du)", value, test, hi)
		}
		return fmt.Sprintf("((uint32_t)(%s - %du) %s %du)", value, uint32(lo), test, hi-lo)
	}
}

func (f *fn) binaryExpr(e *ast.BinaryExpr) string {
	if e.Op == token.LAND || e.Op == token.LOR {
		first, emit := e.X, func() string { return f.expr(e.Y) }
		if prefix, interval := f.integerPair(e); interval != nil {
			if prefix == nil {
				return interval()
			}
			first, emit = prefix, interval
		}
		left := f.expr(first)
		start := len(f.temps)
		lines, right := f.capture(emit)
		if len(lines) == 0 {
			return fmt.Sprintf("(%s %s %s)", left, e.Op, right)
		}
		value := f.next("t")
		f.line("bool %s = %s;", value, left)
		if e.Op == token.LAND {
			f.line("if (%s) {", value)
		} else {
			f.line("if (!%s) {", value)
		}
		f.out = append(f.out, lines...)
		f.line("%s = %s;", value, right)
		f.releaseTemps(start)
		f.line("}")
		return value
	}
	x, y := f.t(e.X), f.t(e.Y)
	if e.Op == token.ADD && isString(x) {
		if result := f.concat(e); result != "" {
			return result
		}
	}
	compareText := e.Op != token.ADD && isString(x) && isString(y)
	// Like Go, compare the contents after evaluating both operands, even
	// when the second operand calls code that changes the backing array.
	left := f.textOperand(e.X, compareText)
	mark := len(f.out)
	right := f.textOperand(e.Y, compareText)
	if len(f.out) > mark && f.info.Types[e.X].Value == nil {
		f.hold2(mark, &left, x)
	}
	// Every nonempty string sorts after the empty string, including NUL.
	// Compare lengths after evaluating the nonconstant operand exactly once.
	if compareText {
		if e.Op == token.EQL || e.Op == token.NEQ {
			test := f.literalEqual(left, e.Y)
			if test == "" {
				test = f.literalEqual(right, e.X)
			}
			if test != "" {
				if e.Op == token.NEQ {
					return "(!" + test + ")"
				}
				return test
			}
		}
		if v := f.info.Types[e.Y].Value; v != nil && constant.StringVal(v) == "" {
			return fmt.Sprintf("((%s).n %s 0)", left, e.Op)
		}
		if v := f.info.Types[e.X].Value; v != nil && constant.StringVal(v) == "" {
			return fmt.Sprintf("(0 %s (%s).n)", e.Op, right)
		}
	}
	switch e.Op {
	case token.EQL:
		return f.equal(e.Pos(), left, right, x, y)
	case token.NEQ:
		return "(!" + f.equal(e.Pos(), left, right, x, y) + ")"
	}
	kind := f.t(e)
	if e.Op == token.LSS || e.Op == token.LEQ || e.Op == token.GTR || e.Op == token.GEQ {
		if isString(x) {
			return fmt.Sprintf("(go_compare(%s, %s) %s 0)", left, right, e.Op)
		}
		return fmt.Sprintf("(%s %s %s)", left, e.Op, right)
	}
	return f.binary(e.Pos(), e.Op, left, right, kind, y, e.Y)
}

func (f *fn) binary(pos token.Pos, op token.Token, left, right string, t, rightType types.Type, rightExpr ast.Expr) string {
	c := f.g.c(t)
	info := basicInfo(t)
	switch {
	case info&types.IsComplex != 0:
		a, b := f.tmp(t, left), f.tmp(t, right)
		if op == token.ADD || op == token.SUB {
			return f.tmp(t, fmt.Sprintf("(%s){%s.re %s %s.re, %s.im %s %s.im}", c, a, op, b, a, op, b))
		}
		name := map[token.Token]string{token.MUL: "go_complex_mul", token.QUO: "go_complex_div"}[op]
		value := f.held("GoComplex", fmt.Sprintf("%s((GoComplex){%s.re, %s.im}, (GoComplex){%s.re, %s.im})", name, a, a, b, b))
		return f.tmp(t, fmt.Sprintf("(%s){%s.re, %s.im}", c, value, value))
	case op == token.ADD && info&types.IsString != 0:
		return f.tmp(t, fmt.Sprintf("go_concat(%s, %s)", left, right))
	case op == token.SHL || op == token.SHR:
		bits := sizes.Sizeof(t) * 8
		if v := f.info.Types[rightExpr].Value; v != nil {
			n, _ := constant.Uint64Val(constant.ToInt(v))
			if n >= uint64(bits) {
				if op == token.SHR && info&types.IsUnsigned == 0 {
					return fmt.Sprintf("((%s)(%s >> %d))", c, left, bits-1)
				}
				return "((" + c + ")0)"
			}
			return fmt.Sprintf("((%s)(%s %s %d))", c, left, op, n)
		}
		// A mask below the word width excludes negative and oversized shifts.
		if f.fitsRange(rightExpr, bits) {
			return fmt.Sprintf("((%s)(%s %s (int)(%s)))", c, left, op, right)
		}
		if !simple(right) {
			right = f.tmp(types.Default(rightType), right)
		}
		if basicInfo(rightType)&types.IsUnsigned == 0 {
			f.line("if (%s < 0) go_panic_text(\"runtime error: negative shift amount\");", right)
		}
		over := "0"
		if op == token.SHR && info&types.IsUnsigned == 0 {
			over = fmt.Sprintf("%s >> %d", left, bits-1)
		}
		return fmt.Sprintf("((%s)((uint64_t)%s < %d ? %s %s (int)%s : %s))", c, right, bits, left, op, right, over)
	case (op == token.QUO || op == token.REM) && info&types.IsInteger != 0:
		if v := f.info.Types[rightExpr].Value; v != nil {
			if constant.Sign(v) < 0 && constant.Compare(v, token.EQL, constant.MakeInt64(-1)) {
				if op == token.REM {
					return "((" + c + ")0)"
				}
				return fmt.Sprintf("((%s)(0 - %s))", c, left)
			}
			return fmt.Sprintf("((%s)(%s %s %s))", c, left, op, right)
		}
		if !simple(right) {
			right = f.tmp(t, right)
		}
		f.line("if (%s == 0) go_panic_text(\"runtime error: integer divide by zero\");", right)
		if info&types.IsUnsigned == 0 {
			if op == token.REM {
				return fmt.Sprintf("((%s)(%s == -1 ? 0 : %s %% %s))", c, right, left, right)
			}
			return fmt.Sprintf("((%s)(%s == -1 ? 0 - %s : %s / %s))", c, right, left, left, right)
		}
		return fmt.Sprintf("((%s)(%s %s %s))", c, left, op, right)
	case op == token.AND_NOT:
		return fmt.Sprintf("((%s)(%s & ~%s))", c, left, paren(right))
	}
	return fmt.Sprintf("((%s)(%s %s %s))", c, left, op, right)
}

func isNil(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && b.Kind() == types.UntypedNil
}

func (f *fn) equal(pos token.Pos, left, right string, x, y types.Type) string {
	if isNil(x) {
		left, right, x, y = right, left, y, x
	}
	if isNil(y) {
		switch under(x).(type) {
		case *types.Slice:
			return "(" + paren(left) + ".p == 0)"
		case *types.Interface:
			return "(" + paren(left) + ".t == 0)"
		}
		return "(" + left + " == 0)"
	}
	if isInterface(x) != isInterface(y) {
		if isInterface(x) {
			right, y = f.convert(right, y, x), x
		} else {
			left, x = f.convert(left, x, y), y
		}
	}
	switch under(x).(type) {
	case *types.Interface:
		return fmt.Sprintf("go_same_any(%s, %s)", left, right)
	case *types.Struct, *types.Array:
		a, b := f.tmp(x, left), f.tmp(y, right)
		return fmt.Sprintf("go_equal(%s, &%s, &%s)", f.g.descriptor(x), a, b)
	}
	if basicInfo(x)&types.IsComplex != 0 {
		a, b := f.tmp(x, left), f.tmp(y, right)
		return fmt.Sprintf("(%s.re == %s.re && %s.im == %s.im)", a, b, a, b)
	}
	if isString(x) {
		return fmt.Sprintf("go_same_text(%s, %s)", left, right)
	}
	return fmt.Sprintf("(%s == %s)", left, right)
}

// holds tests the dynamic type of an interface VALUE.
func (f *fn) holds(value string, to types.Type) string {
	if isNil(to) {
		return "(" + value + ".t == 0)"
	}
	if u, ok := under(to).(*types.Interface); ok {
		if u.NumMethods() == 0 {
			return "(" + value + ".t != 0)"
		}
		return fmt.Sprintf("go_implements(%s.t, %s)", value, f.g.descriptor(to))
	}
	return fmt.Sprintf("(%s.t == %s)", value, f.g.descriptor(to))
}

func (f *fn) unbox(value string, t types.Type) string {
	if pointee(t) != nil {
		return fmt.Sprintf("((%s)%s.data)", f.g.c(t), value)
	}
	return fmt.Sprintf("(*(%s *)%s.data)", f.g.c(t), value)
}

// convert makes VALUE assignable from type FROM to type TO.
func (f *fn) convert(value string, from, to types.Type) string {
	if isNil(from) {
		return f.g.zero(to)
	}
	if isInterface(to) && !isInterface(from) {
		from = types.Default(from)
		d := f.g.box(from)
		if pointee(from) != nil {
			return fmt.Sprintf("((GoAny){%s, (void *)%s})", d, paren(value))
		}
		box := f.next("p")
		f.temporary(box, types.NewPointer(from))
		f.line("%s *%s = %s;", f.g.c(from), box, f.g.allocate(from, ""))
		f.line("*%s = %s;", box, value)
		return fmt.Sprintf("((GoAny){%s, %s})", d, box)
	}
	return f.recast(value, from, to)
}

// recast changes between distinct C names of identically laid out types.
func (f *fn) recast(value string, from, to types.Type) string {
	a, b := f.g.c(from), f.g.c(to)
	if a == b {
		return value
	}
	if scalar(to) {
		return "((" + b + ")" + paren(value) + ")"
	}
	held := f.tmp(from, value)
	if _, ok := under(to).(*types.Slice); ok {
		return slice(b, held)
	}
	return fmt.Sprintf("(*(%s *)&%s)", b, held)
}
