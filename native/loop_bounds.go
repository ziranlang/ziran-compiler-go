package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

// Record exact accesses, not names. A shadowed index or a different slice
// must keep its check even inside the same loop.
func (f *fn) loopBounds(block, body *ast.BlockStmt) {
	for i, stmt := range block.List {
		loop, ok := stmt.(*ast.ForStmt)
		if !ok || loop.Cond == nil || f.mutable == nil {
			continue
		}
		init := loop.Init
		if init == nil && i > 0 {
			init = block.List[i-1]
		}
		f.checkInduction(init, loop, body)
	}
}

func (f *fn) checkInduction(init ast.Stmt, loop *ast.ForStmt, body *ast.BlockStmt) {
	cond, ok := ast.Unparen(loop.Cond).(*ast.BinaryExpr)
	if !ok || cond.Op != token.LSS {
		return
	}
	id, ok := ast.Unparen(cond.X).(*ast.Ident)
	if !ok || !(types.Identical(f.t(id), types.Typ[types.Int]) || types.Identical(f.t(id), types.Typ[types.Int64])) {
		return
	}
	index, ok := f.info.Uses[id].(*types.Var)
	if !ok || f.boxed[index] {
		return
	}
	variable := func(e ast.Expr) types.Object {
		if name, ok := ast.Unparen(e).(*ast.Ident); ok {
			return f.info.Uses[name]
		}
		return nil
	}
	var start ast.Expr
	switch a := init.(type) {
	case *ast.AssignStmt:
		if a.Tok != token.DEFINE || len(a.Lhs) != 1 || f.info.Defs[a.Lhs[0].(*ast.Ident)] != index {
			return
		}
		start = a.Rhs[0]
	case *ast.DeclStmt:
		d := a.Decl.(*ast.GenDecl)
		if d.Tok != token.VAR || len(d.Specs) != 1 {
			return
		}
		v := d.Specs[0].(*ast.ValueSpec)
		if len(v.Names) != 1 || f.info.Defs[v.Names[0]] != index {
			return
		}
		if len(v.Values) != 0 {
			start = v.Values[0]
		}
	default:
		return
	}
	if start != nil {
		if v := f.info.Types[start].Value; v == nil || constant.Sign(v) < 0 {
			return
		}
	}
	n, ok := ast.Unparen(cond.Y).(*ast.CallExpr)
	if ok && f.info.Types[n.Fun].IsType() && len(n.Args) == 1 {
		n, ok = ast.Unparen(n.Args[0]).(*ast.CallExpr)
	}
	if !ok || len(n.Args) != 1 {
		return
	}
	builtin, ok := ast.Unparen(n.Fun).(*ast.Ident)
	if !ok || f.info.Uses[builtin] != types.Universe.Lookup("len") {
		return
	}
	base, ok := ast.Unparen(n.Args[0]).(*ast.Ident)
	if !ok {
		return
	}
	v, ok := f.info.Uses[base].(*types.Var)
	if !ok || f.mutable[v] || f.boxed[v] || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
		return
	}
	// A captured header can be reassigned by its enclosing function.
	if v.Pos() < body.Pos() && (v.Parent() == nil || v.Parent().End() != body.End()) {
		return
	}
	if _, slice := under(f.t(base)).(*types.Slice); !slice && !isString(f.t(base)) {
		return
	}
	// The induction variable is freshly declared. Its only writes may be
	// increments that immediately return to the length test. At most one
	// per iteration means even a maximum-length string cannot wrap it.
	step := loop.Post
	if step == nil && len(loop.Body.List) > 0 {
		step = loop.Body.List[len(loop.Body.List)-1]
	}
	inc, ok := step.(*ast.IncDecStmt)
	if !ok || inc.Tok != token.INC || variable(inc.X) != index {
		return
	}
	// In the loop body 0 <= i < len(base), so i+1 cannot overflow and
	// is also a legal slice endpoint. Rank the endpoints in increasing
	// order to reject inverted ranges even when both fit separately.
	endpoint := func(e ast.Expr, omitted int) int {
		if e == nil {
			return omitted
		}
		if variable(e) == index {
			return 1
		}
		if add, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && add.Op == token.ADD && variable(add.X) == index {
			if n := f.info.Types[add.Y].Value; n != nil && constant.Compare(n, token.EQL, constant.MakeInt64(1)) {
				return 2
			}
		}
		return -1
	}
	var reads []ast.Expr
	var early map[*ast.IncDecStmt]bool
	valid := true
	ast.Inspect(loop.Body, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.BlockStmt:
			// An increment immediately followed by continue also ends the
			// iteration, provided the loop has no independent post step.
			if loop.Post == nil {
				for i, stmt := range x.List {
					jump, ok := stmt.(*ast.BranchStmt)
					if i > 0 && ok && jump.Tok == token.CONTINUE && jump.Label == nil {
						if step, ok := x.List[i-1].(*ast.IncDecStmt); ok && step.Tok == token.INC {
							if early == nil {
								early = make(map[*ast.IncDecStmt]bool)
							}
							early[step] = true
						}
					}
				}
			}
		case *ast.FuncLit, *ast.RangeStmt, *ast.ForStmt:
			valid = false
		case *ast.UnaryExpr:
			if x.Op == token.AND && variable(x.X) == index {
				valid = false
			}
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if variable(lhs) == index {
					valid = false
				}
			}
		case *ast.IncDecStmt:
			if x != inc && !early[x] && variable(x.X) == index {
				valid = false
			}
		case *ast.SliceExpr:
			if !x.Slice3 && variable(x.X) == v {
				low, high := endpoint(x.Low, 0), endpoint(x.High, 3)
				if low >= 0 && low <= high {
					reads = append(reads, x)
				}
			}
		case *ast.IndexExpr:
			if variable(x.X) == v && variable(x.Index) == index {
				reads = append(reads, x)
			}
		}
		return valid
	})
	if valid && len(reads) > 0 {
		if f.loopSafe == nil {
			f.loopSafe = make(map[ast.Expr]bool)
		}
		f.loopSafe[loop.Cond] = true
		for _, read := range reads {
			f.loopSafe[read] = true
		}
	}
}
