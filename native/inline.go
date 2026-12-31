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

// inlineScalar expands short integer and boolean expressions that cannot
// panic, allocate, call another function or observe any other stack frame.
// A running CPU profiler still gets the original function and source line.
func (f *fn) inlineScalar(obj *types.Func, name string, args []string) string {
	sig := obj.Signature()
	decl := f.g.declared[obj]
	if decl == nil || decl.Body == nil || builtIn[qualified(obj)] {
		return ""
	}
	if sig.Recv() != nil || sig.TypeParams().Len() != 0 || sig.Results().Len() != 1 ||
		len(args) == 0 || len(args) > 3 || len(args) != sig.Params().Len() {
		return ""
	}
	if decl.Doc != nil {
		for _, c := range decl.Doc.List {
			if strings.TrimSpace(c.Text) == "//go:noinline" {
				return ""
			}
		}
	}
	if width := rotateWidth(obj); width != 0 && len(args) == 2 {
		for i, arg := range args {
			args[i] = f.tmp(sig.Params().At(i).Type(), arg)
		}
		return f.profiledScalar(name, "", args, rotate(width, args[0], args[1]))
	}
	return f.inlineReturn(f.g.home[obj.Pkg()].info, sig, decl.Body, name, "", args)
}

type fixedLiteral struct {
	code string
	lit  *ast.FuncLit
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
