package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// inlineScalar expands short integer and boolean expressions that cannot
// panic, allocate, call another function or observe any other stack frame.
// A running CPU profiler still gets the original function and source line.
func (f *fn) inlineScalar(obj *types.Func, name string, args []string) string {
	sig := obj.Signature()
	decl := f.g.declared[obj]
	if decl == nil || decl.Body == nil || len(decl.Body.List) != 1 || builtIn[qualified(obj)] {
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
	ret, ok := decl.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	leaf := &fn{g: f.g, info: f.g.home[obj.Pkg()].info, names: map[types.Object]string{}}
	for i := range args {
		param := sig.Params().At(i)
		if basicInfo(param.Type())&(types.IsInteger|types.IsBoolean) == 0 {
			return ""
		}
		leaf.names[param] = param.Name()
	}
	expr := ret.Results[0]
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
	if f.g.sources == nil {
		return result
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
	case *ast.UnaryExpr:
		return x.Op != token.ARROW && f.scalarExpr(x.X, budget)
	case *ast.BinaryExpr:
		switch x.Op {
		case token.QUO, token.REM, token.SHL, token.SHR:
			if f.info.Types[x.Y].Value == nil {
				return false
			}
		}
		return f.scalarExpr(x.X, budget) && f.scalarExpr(x.Y, budget)
	}
	return false
}
