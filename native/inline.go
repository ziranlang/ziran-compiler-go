package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

// A rotate has no exceptional count, even at MinInt. Mask both shifts
// before shifting and widen small unsigned words to avoid signed promotion.
func rotateWidth(obj *types.Func) int {
	if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "math/bits" {
		return 0
	}
	switch obj.Name() {
	case "RotateLeft8":
		return 8
	case "RotateLeft16":
		return 16
	case "RotateLeft32":
		return 32
	case "RotateLeft64", "RotateLeft":
		return 64
	}
	return 0
}

func rotate(width int, x, k string) string {
	return fmt.Sprintf("((uint%[1]d_t)(((uint64_t)%[2]s << ((uint64_t)%[3]s & %[4]du)) | ((uint64_t)%[2]s >> ((0ull - (uint64_t)%[3]s) & %[4]du))))", width, x, k, width-1)
}

// Recognize a fixed-distance wrapper only when it forwards its sole
// argument unchanged and names the standard library function directly.
func (f *fn) fixedRotate(expr ast.Expr, param *types.Var) (int, string) {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return 0, ""
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || f.info.Selections[sel] != nil {
		return 0, ""
	}
	target, _ := f.info.Uses[sel.Sel].(*types.Func)
	width := rotateWidth(target)
	id, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
	count := f.info.Types[call.Args[1]].Value
	if width == 0 || !ok || f.info.Uses[id] != param || count == nil {
		return 0, ""
	}
	k, ok := constant.Int64Val(constant.ToInt(count))
	if !ok {
		return 0, ""
	}
	return width, fmt.Sprint(k & int64(width-1))
}

// Compare a short constant prefix or suffix in place. Keep the call when
// profiling, and guard suffix subtraction with the source length check.
func (f *fn) inlineAffix(e *ast.CallExpr, obj *types.Func, name string, args []string) string {
	if len(e.Args) != 2 || len(args) != 2 || obj.Pkg() == nil || obj.Pkg().Path() != "strings" ||
		(obj.Name() != "HasPrefix" && obj.Name() != "HasSuffix") || obj.Signature().Recv() != nil {
		return ""
	}
	v := f.info.Types[e.Args[1]].Value
	if v == nil || v.Kind() != constant.String {
		return ""
	}
	s := constant.StringVal(v)
	if len(s) == 0 || len(s) > literalCompareLimit {
		return ""
	}
	x := args[0]
	if !directHeader(x) {
		x = f.tmp(types.Typ[types.String], x)
	}
	ptr := x + ".p"
	if obj.Name() == "HasSuffix" {
		ptr += fmt.Sprintf(" + (%s.n - %d)", x, len(s))
	}
	test := fmt.Sprintf("(%s.n >= %d && !memcmp(%s, %s, %d))", x, len(s), ptr, quote(s), len(s))
	if f.g.sources != nil {
		test = fmt.Sprintf("(GO_CPU_ACTIVE ? %s(%s, %s) : %s)", name, x, args[1], test)
	}
	return test
}

// inlineScalar expands short integer and boolean expressions that cannot
// panic, allocate, call another function or observe any other stack frame.
// A running CPU profiler still gets the original function and source line.
func (f *fn) inlineScalar(first stringFields, obj *types.Func, name string, args []string) string {
	sig := obj.Signature()
	decl := f.g.declared[obj]
	if decl == nil || decl.Body == nil || builtIn[qualified(obj)] {
		return ""
	}
	if sig.Recv() != nil || sig.TypeParams().Len() != 0 || sig.Results().Len() != 1 ||
		len(args) == 0 || len(args) > 3 || len(args) != sig.Params().Len() {
		return ""
	}
	if noInline(decl) {
		return ""
	}
	if width := rotateWidth(obj); width != 0 && len(args) == 2 {
		for i, arg := range args {
			args[i] = f.tmp(sig.Params().At(i).Type(), arg)
		}
		return f.profiledScalar(name, "", args, rotate(width, args[0], args[1]))
	}
	info := f.g.home[obj.Pkg()].info
	if len(decl.Body.List) > 1 {
		return f.inlineByteGuard(first, info, sig, decl.Body, name, args)
	}
	return f.inlineReturn(info, sig, decl.Body, name, "", args)
}

// Inline a byte classifier's first branch when it can return using only the
// byte it just read. Keep the real frame for bounds failures and slow paths.
func (f *fn) inlineByteGuard(first stringFields, info *types.Info, sig *types.Signature, body *ast.BlockStmt, name string, args []string) string {
	if len(args) != 2 || len(body.List) < 3 || !isString(sig.Params().At(0).Type()) ||
		basicInfo(sig.Params().At(1).Type())&types.IsInteger == 0 || basicInfo(sig.Results().At(0).Type())&(types.IsInteger|types.IsBoolean) == 0 {
		return ""
	}
	a, ok := body.List[0].(*ast.AssignStmt)
	if !ok || a.Tok != token.DEFINE || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return ""
	}
	id, ok := a.Lhs[0].(*ast.Ident)
	if !ok || info.Defs[id] == nil {
		return ""
	}
	read, ok := ast.Unparen(a.Rhs[0]).(*ast.IndexExpr)
	param := func(e ast.Expr, i int) bool {
		x, ok := ast.Unparen(e).(*ast.Ident)
		return ok && info.Uses[x] == sig.Params().At(i)
	}
	if !ok || !param(read.X, 0) || !param(read.Index, 1) {
		return ""
	}
	leaf := &fn{g: f.g, info: info, names: map[types.Object]string{info.Defs[id]: "octet"}}
	budget := 24
	guard, ok := body.List[1].(*ast.IfStmt)
	if !ok || guard.Init != nil || !leaf.scalarExpr(guard.Cond, &budget) {
		return ""
	}
	list := guard.Body.List
	var cond, yes ast.Expr
	if len(list) == 2 {
		branch, ok := list[0].(*ast.IfStmt)
		if !ok || branch.Init != nil || branch.Else != nil || !leaf.scalarExpr(branch.Cond, &budget) {
			return ""
		}
		cond, yes = branch.Cond, leaf.scalarReturn(branch.Body.List, &budget)
		if yes == nil {
			return ""
		}
		list = list[1:]
	}
	last := leaf.scalarReturn(list, &budget)
	if last == nil {
		return ""
	}
	// A later argument can force a snapshot of the first operand. Only
	// use the original fields while the checked header is still passed directly.
	direct := first.header != "" && args[0] == first.header
	for i, arg := range args {
		if !simple(arg) && !(i == 0 && direct) {
			args[i] = f.tmp(sig.Params().At(i).Type(), arg)
		}
	}
	s, i := args[0], args[1]
	data, length := s+".p", s+".n"
	if direct {
		data, length = first.data, first.length
	}
	octet := f.next("octet")
	leaf.names[info.Defs[id]] = octet
	test, result := leaf.expr(guard.Cond), leaf.expr(last)
	if cond != nil {
		predicate := leaf.expr(cond)
		// Comparisons and logical operators already yield zero or one. Keep
		// the declared width when the classifier returns that value as an integer.
		one, zero := info.Types[yes].Value, info.Types[last].Value
		if one != nil && zero != nil && one.Kind() == constant.Int && zero.Kind() == constant.Int &&
			constant.Compare(one, token.EQL, constant.MakeInt64(1)) && constant.Sign(zero) == 0 {
			result = fmt.Sprintf("((%s)(%s))", f.g.c(sig.Results().At(0).Type()), predicate)
		} else {
			result = fmt.Sprintf("(%s ? %s : %s)", predicate, leaf.expr(yes), result)
		}
	}
	if len(leaf.out) != 0 {
		return ""
	}
	// Sequence the load after the bounds check and before the whole guard.
	// Its first use may be inside a short-circuited operand.
	f.line("uint8_t %s;", octet)
	load := fmt.Sprintf("%s = %s[%s]", octet, data, i)
	return fmt.Sprintf("(%s(uint64_t)%s < (uint64_t)%s && (%s, %s) ? %s : %s(%s, %s))", f.unprofiled(), i, length, load, test, result, name, s, i)
}

func (f *fn) scalarReturn(list []ast.Stmt, budget *int) ast.Expr {
	if len(list) == 1 {
		if ret, ok := list[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 && f.scalarExpr(ret.Results[0], budget) {
			return ret.Results[0]
		}
	}
	return nil
}

func noInline(decl *ast.FuncDecl) bool {
	if decl.Doc != nil {
		for _, c := range decl.Doc.List {
			if strings.TrimSpace(c.Text) == "//go:noinline" {
				return true
			}
		}
	}
	return false
}

type fixedLiteral struct {
	code string
	lit  *ast.FuncLit
}

// literalPredicate accepts only short comparisons against the same parameter.
// Reject captured values and calls so the argument can be read repeatedly.
func literalPredicate(info *types.Info, e ast.Expr, param *types.Var, budget *int) bool {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || *budget == 0 {
		return false
	}
	*budget--
	switch b.Op {
	case token.LAND, token.LOR:
		return literalPredicate(info, b.X, param, budget) && literalPredicate(info, b.Y, param, budget)
	case token.EQL, token.NEQ:
		value, literal := b.X, b.Y
		if info.Types[value].Value != nil {
			value, literal = literal, value
		}
		id, ok := ast.Unparen(value).(*ast.Ident)
		v := info.Types[literal].Value
		return ok && info.Uses[id] == param && v != nil && v.Kind() == constant.String && len(constant.StringVal(v)) <= literalCompareLimit
	}
	return false
}

// Only parameters and constants may appear in the expansion. Keep the
// original environment argument for calls made while profiling.
func (f *fn) inlineReturn(info *types.Info, sig *types.Signature, body *ast.BlockStmt, name, env string, args []string) string {
	if len(body.List) != 1 || sig.Results().Len() != 1 || len(args) == 0 || len(args) > 3 || len(args) != sig.Params().Len() {
		return ""
	}
	ret, ok := body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	leaf := &fn{g: f.g, info: info, names: map[types.Object]string{}}
	if len(args) == 1 && isString(sig.Params().At(0).Type()) && basicInfo(sig.Results().At(0).Type())&types.IsBoolean != 0 {
		param := sig.Params().At(0)
		budget := 7 // Four comparisons and three logical operators.
		if !literalPredicate(info, ret.Results[0], param, &budget) {
			return ""
		}
		if !directHeader(args[0]) {
			args[0] = f.tmp(param.Type(), args[0])
		}
		leaf.names[param] = args[0]
		result := leaf.expr(ret.Results[0])
		if len(leaf.out) != 0 {
			return ""
		}
		return f.profiledScalar(name, env, args, result)
	}
	for i := range args {
		param := sig.Params().At(i)
		if basicInfo(param.Type())&(types.IsInteger|types.IsBoolean) == 0 {
			return ""
		}
		leaf.names[param] = param.Name()
	}
	expr := ret.Results[0]
	if len(args) == 1 && types.Identical(sig.Results().At(0).Type(), sig.Params().At(0).Type()) {
		param := sig.Params().At(0)
		if width, k := leaf.fixedRotate(expr, param); width != 0 {
			args[0] = f.tmp(param.Type(), args[0])
			return f.profiledScalar(name, env, args, rotate(width, args[0], k))
		}
	}
	budget := 12
	if !leaf.scalarExpr(expr, &budget) || basicInfo(sig.Results().At(0).Type())&(types.IsInteger|types.IsBoolean) == 0 {
		return ""
	}
	// Materialize every argument once, including unused arguments, and
	// apply the parameter's width before substituting into the expression.
	for i, arg := range args {
		param := sig.Params().At(i)
		args[i] = f.tmp(param.Type(), arg)
		leaf.names[param] = args[i]
	}
	result := leaf.expr(expr)
	if len(leaf.out) != 0 {
		return ""
	}
	return f.profiledScalar(name, env, args, result)
}

func (f *fn) profiledScalar(name, env string, args []string, result string) string {
	if f.g.sources == nil {
		return result
	}
	if env != "" {
		args = append([]string{env}, args...)
	}
	return "(GO_CPU_ACTIVE ? " + name + "(" + strings.Join(args, ", ") + ") : " + result + ")"
}

func (f *fn) scalarExpr(e ast.Expr, budget *int) bool {
	*budget--
	if *budget < 0 || basicInfo(f.t(e))&(types.IsInteger|types.IsBoolean) == 0 {
		return false
	}
	if f.info.Types[e].Value != nil {
		return true
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return f.names[f.info.Uses[x]] != ""
	case *ast.IndexExpr:
		return !f.again && f.loopSafe[x]
	case *ast.SelectorExpr:
		// A direct field of a value parameter needs no pointer check.
		id, ok := ast.Unparen(x.X).(*ast.Ident)
		sel := f.info.Selections[x]
		return ok && f.names[f.info.Uses[id]] != "" && sel != nil && sel.Kind() == types.FieldVal && len(sel.Index()) == 1 && pointee(sel.Recv()) == nil
	case *ast.CallExpr:
		if len(x.Args) != 1 || !f.info.Types[ast.Unparen(x.Fun)].IsType() {
			return false
		}
		return basicInfo(f.t(x))&types.IsInteger != 0 && basicInfo(f.t(x.Args[0]))&types.IsInteger != 0 &&
			f.scalarExpr(x.Args[0], budget)
	case *ast.UnaryExpr:
		return x.Op != token.ARROW && f.scalarExpr(x.X, budget)
	case *ast.BinaryExpr:
		switch x.Op {
		case token.SHL, token.SHR:
			if f.info.Types[x.Y].Value == nil && !f.fitsRange(x.Y, sizes.Sizeof(f.t(x))*8) {
				return false
			}
		case token.QUO, token.REM:
			if f.info.Types[x.Y].Value == nil {
				return false
			}
		}
		return f.scalarExpr(x.X, budget) && f.scalarExpr(x.Y, budget)
	}
	return false
}

// inlineStruct expands small arithmetic leaves operating on value structs.
// Arithmetic updates private copies. A checked store can precede them.
// Keep the call when sampling so the callee stays visible to the CPU profiler.
func (f *fn) inlineStruct(pos token.Pos, obj *types.Func, name string, args []string) string {
	sig := obj.Signature()
	decl := f.g.declared[obj]
	if decl == nil || decl.Body == nil || len(decl.Body.List) == 0 || len(decl.Body.List) > 6 || len(args) == 0 || len(args) > 4 || sig.TypeParams().Len() != 0 || sig.RecvTypeParams().Len() != 0 || sig.Results().Len() < 1 || sig.Results().Len() > 2 {
		return ""
	}
	list := decl.Body.List
	ret, ok := list[len(list)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != sig.Results().Len() {
		return ""
	}
	var params []*types.Var
	if sig.Recv() != nil {
		params = append(params, sig.Recv())
	}
	for p := range sig.Params().Variables() {
		params = append(params, p)
	}
	if len(params) != len(args) {
		return ""
	}
	hasStruct := false
	storeWidth := 0
	for i, param := range params {
		t := param.Type()
		if _, ok := under(t).(*types.Struct); ok {
			if !pointerless(t) || sizes.Sizeof(t) > 32 {
				return ""
			}
			hasStruct = true
		} else if i == 1 && sig.Recv() != nil && len(params) == 2 && isBytes(t, types.Uint8) && len(list) > 1 {
			storeWidth = f.receiverStore(f.g.home[obj.Pkg()].info, sig, list[0])
			if storeWidth == 0 {
				return ""
			}
			list = list[1:]
		} else if basicInfo(t)&(types.IsInteger|types.IsBoolean) == 0 {
			return ""
		}
	}
	if !hasStruct || noInline(decl) || builtIn[qualified(obj)] {
		return ""
	}
	leaf := &fn{g: f.g, info: f.g.home[obj.Pkg()].info, names: map[types.Object]string{}}
	for _, p := range params {
		leaf.names[p] = p.Name()
	}
	readOnly := true
	budget := 56
	for _, stmt := range list[:len(list)-1] {
		a, ok := stmt.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 || !leaf.scalarExpr(a.Rhs[0], &budget) {
			return ""
		}
		if a.Tok == token.DEFINE {
			id, ok := a.Lhs[0].(*ast.Ident)
			if !ok || id.Name == "_" || leaf.info.Defs[id] == nil {
				return ""
			}
			leaf.names[leaf.info.Defs[id]] = id.Name
		} else {
			readOnly = false
			op := assignOps[a.Tok]
			bounded := (op == token.SHL || op == token.SHR) && leaf.fitsRange(a.Rhs[0], sizes.Sizeof(leaf.t(a.Lhs[0]))*8)
			if op == token.ILLEGAL || (fails[op] && !bounded) || !leaf.scalarExpr(a.Lhs[0], &budget) {
				return ""
			}
		}
	}
	for i, e := range ret.Results {
		t := sig.Results().At(i).Type()
		if id, ok := ast.Unparen(e).(*ast.Ident); ok && leaf.names[leaf.info.Uses[id]] != "" && types.Identical(t, leaf.t(e)) {
			continue
		}
		if basicInfo(t)&(types.IsInteger|types.IsBoolean) == 0 || !leaf.scalarExpr(e, &budget) {
			return ""
		}
	}
	if storeWidth != 0 || f.g.sources != nil {
		f.traceAt(pos)
	}
	for i, p := range params {
		if storeWidth != 0 {
			// The receiver is mutated privately. A simple buffer header
			// is only read and no call separates the guard and store.
			if i == 0 || !simple(args[i]) {
				args[i] = f.tmp(p.Type(), args[i])
			}
			leaf.names[p] = args[i]
		} else if readOnly && strings.HasPrefix(args[i], "t_") && simple(args[i]) {
			leaf.names[p] = args[i]
		} else {
			leaf.names[p] = leaf.tmp(p.Type(), args[i])
		}
	}
	var offset, data string
	if storeWidth != 0 {
		call := decl.Body.List[0].(*ast.ExprStmt).X.(*ast.CallExpr)
		offset, data = leaf.expr(call.Args[1]), leaf.expr(call.Args[2])
	}
	for _, stmt := range list[:len(list)-1] {
		leaf.assign(stmt.(*ast.AssignStmt))
	}
	var values []string
	for i, e := range ret.Results {
		values = append(values, leaf.convert(leaf.expr(e), leaf.t(e), sig.Results().At(i).Type()))
	}
	value := values[0]
	if len(values) > 1 {
		value = "(" + f.g.result(sig) + "){" + strings.Join(values, ", ") + "}"
	}
	if f.g.sources == nil && storeWidth == 0 {
		f.out = append(f.out, leaf.out...)
		return value
	}
	result := f.next("t")
	f.line("%s %s;", f.g.result(sig), result)
	if storeWidth != 0 {
		f.wordGuard(args[1], offset, storeWidth)
		f.line("memcpy(%s.p + %s, &%s, %d);", args[1], offset, data, storeWidth)
		f.out = append(f.out, leaf.out...)
		f.line("%s = %s;", result, value)
		f.line("} else")
		f.line("#endif")
		f.line("%s = %s(%s);", result, name, strings.Join(args, ", "))
		return result
	}
	f.line("if (GO_CPU_ACTIVE) {")
	f.line("%s = %s(%s);", result, name, strings.Join(args, ", "))
	f.line("} else {")
	f.out = append(f.out, leaf.out...)
	f.line("%s = %s;", result, value)
	f.line("}")
	return result
}

// wordWidth recognizes a single LittleEndian operation on b[offset:].
// A failed combined check takes the original path so slicing and indexing
// still produce distinct panics, with their original frames and arguments.
func (f *fn) wordWidth(obj *types.Func, sig *types.Signature, nargs int) int {
	if nargs < 2 || nargs > 3 || sig.Variadic() || sig.Params().Len() != nargs || !isBytes(sig.Params().At(0).Type(), types.Uint8) || basicInfo(sig.Params().At(1).Type())&types.IsInteger == 0 {
		return 0
	}
	decl := f.g.declared[obj]
	if decl == nil || decl.Body == nil || len(decl.Body.List) != 1 || noInline(decl) {
		return 0
	}
	var expr ast.Expr
	var word types.Type
	put := nargs == 3
	if put {
		stmt, ok := decl.Body.List[0].(*ast.ExprStmt)
		if !ok || sig.Results().Len() != 0 {
			return 0
		}
		expr, word = stmt.X, sig.Params().At(2).Type()
	} else {
		stmt, ok := decl.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(stmt.Results) != 1 || sig.Results().Len() != 1 {
			return 0
		}
		expr, word = stmt.Results[0], sig.Results().At(0).Type()
	}
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || len(call.Args) != nargs-1 {
		return 0
	}
	method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return 0
	}
	info := f.g.home[obj.Pkg()].info
	recv, ok := ast.Unparen(method.X).(*ast.SelectorExpr)
	if !ok || info.Selections[recv] != nil {
		return 0
	}
	order, ok := info.Uses[recv.Sel].(*types.Var)
	if !ok || order.Pkg() == nil || order.Pkg().Path() != "encoding/binary" || order.Name() != "LittleEndian" {
		return 0
	}
	var width int
	switch types.Unalias(word) {
	case types.Typ[types.Uint16]:
		width = 2
	case types.Typ[types.Uint32]:
		width = 4
	case types.Typ[types.Uint64]:
		width = 8
	default:
		return 0
	}
	want := fmt.Sprintf("Uint%d", width*8)
	if put {
		want = "Put" + want
	}
	if method.Sel.Name != want {
		return 0
	}
	param := func(e ast.Expr, i int) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && info.Uses[id] == obj.Signature().Params().At(i)
	}
	view, ok := ast.Unparen(call.Args[0]).(*ast.SliceExpr)
	if !ok || view.High != nil || view.Low == nil || !param(view.X, 0) || !param(view.Low, 1) || put && !param(call.Args[1], 2) {
		return 0
	}
	return width
}

func (f *fn) inlineWord(pos token.Pos, obj *types.Func, sig *types.Signature, name string, args []string) string {
	width := f.wordWidth(obj, sig, len(args))
	if width == 0 {
		return ""
	}
	put := len(args) == 3
	f.traceAt(pos)
	for i, x := range args {
		if !simple(x) || i == 2 {
			args[i] = f.tmp(sig.Params().At(i).Type(), x)
		}
	}
	buf, offset := args[0], args[1]
	result, assign := "(void)0", ""
	if !put {
		result = f.next("t")
		f.line("%s %s;", f.g.c(sig.Results().At(0).Type()), result)
		assign = result + " = "
	}
	f.wordGuard(buf, offset, width)
	if put {
		f.line("memcpy(%s.p + %s, &%s, %d);", buf, offset, args[2], width)
	} else {
		f.line("memcpy(&%s, %s.p + %s, %d);", result, buf, offset, width)
	}
	f.line("} else")
	f.line("#endif")
	f.line("%s%s(%s);", assign, name, strings.Join(args, ", "))
	return result
}

// Keep source-level calls and loop samples while profiling. Programs
// without source maps omit the profiling runtime altogether.
func (f *fn) unprofiled() string {
	if f.g.sources != nil {
		return "!GO_CPU_ACTIVE && "
	}
	return ""
}

func (f *fn) wordGuard(buf, offset string, width int) {
	f.line("#if defined(GO_ON_ZX) || (defined(__BYTE_ORDER__) && __BYTE_ORDER__ == __ORDER_LITTLE_ENDIAN__)")
	f.line("if (%s%s.n >= %d && (uint64_t)%s <= (uint64_t)(%s.n - %d)) {", f.unprofiled(), buf, width, offset, buf, width)
}

// Match a leading store of two direct receiver fields through a fixed-width
// wrapper. The original method handles failed bounds with both frames intact.
func (f *fn) receiverStore(info *types.Info, sig *types.Signature, stmt ast.Stmt) int {
	x, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return 0
	}
	c, ok := x.X.(*ast.CallExpr)
	if !ok || len(c.Args) != 3 {
		return 0
	}
	target, _ := c.Fun.(*ast.Ident)
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok && info.Selections[sel] == nil {
		target = sel.Sel
	}
	fn, ok := info.Uses[target].(*types.Func)
	if !ok {
		return 0
	}
	buf, ok := c.Args[0].(*ast.Ident)
	if !ok || info.Uses[buf] != sig.Params().At(0) {
		return 0
	}
	for _, arg := range c.Args[1:] {
		field, ok := arg.(*ast.SelectorExpr)
		if !ok {
			return 0
		}
		recv, ok := field.X.(*ast.Ident)
		sel := info.Selections[field]
		if !ok || info.Uses[recv] != sig.Recv() || sel == nil || sel.Kind() != types.FieldVal || len(sel.Index()) != 1 {
			return 0
		}
	}
	return f.wordWidth(fn, info.TypeOf(c.Fun).(*types.Signature), 3)
}
