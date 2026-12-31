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
		if guard, ok := stmt.(*ast.IfStmt); ok && i+1 < len(block.List) && f.mutable != nil {
			f.afterLengthGuard(guard, block.List[i+1], body)
			if i > 0 {
				f.afterIndexGuards(block.List[i-1], guard, block.List[i+1], body)
			}
		}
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

func (f *fn) stableLocal(base *ast.Ident, body *ast.BlockStmt) *types.Var {
	v, ok := f.info.Uses[base].(*types.Var)
	if !ok || f.mutable[v] || f.boxed[v] || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	// A captured value can be reassigned by its enclosing function.
	if v.Pos() < body.Pos() && (v.Parent() == nil || v.Parent().End() != body.End()) {
		return nil
	}
	return v
}

func (f *fn) stableHeader(base *ast.Ident, body *ast.BlockStmt) *types.Var {
	v := f.stableLocal(base, body)
	if v == nil {
		return nil
	}
	if _, slice := under(f.t(base)).(*types.Slice); !slice && !isString(f.t(base)) {
		return nil
	}
	return v
}

// A decoder often rejects negative offsets and past-end offsets separately.
// Signed narrowing of len is conservative here: a nonnegative converted
// length cannot exceed the real length. Floating-point rounding can.
func (f *fn) afterIndexGuards(prev ast.Stmt, guard *ast.IfStmt, next ast.Stmt, body *ast.BlockStmt) {
	first, ok := prev.(*ast.IfStmt)
	if !ok {
		return
	}
	rejects := func(g *ast.IfStmt, op token.Token) (*ast.Ident, ast.Expr) {
		if g.Init != nil || g.Else != nil || len(g.Body.List) == 0 {
			return nil, nil
		}
		if _, ok := g.Body.List[len(g.Body.List)-1].(*ast.ReturnStmt); !ok {
			return nil, nil
		}
		test, ok := ast.Unparen(g.Cond).(*ast.BinaryExpr)
		if !ok || test.Op != op {
			return nil, nil
		}
		id, _ := ast.Unparen(test.X).(*ast.Ident)
		return id, test.Y
	}
	lower, zero := rejects(first, token.LSS)
	upper, limit := rejects(guard, token.GEQ)
	if lower == nil || upper == nil || f.info.Uses[lower] != f.info.Uses[upper] {
		return
	}
	index := f.stableLocal(lower, body)
	if index == nil || basicInfo(f.t(lower))&types.IsInteger == 0 {
		return
	}
	if v := f.info.Types[zero].Value; v == nil || constant.Sign(v) != 0 {
		return
	}
	for {
		call, ok := ast.Unparen(limit).(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return
		}
		if f.info.Types[call.Fun].IsType() && basicInfo(f.t(call))&(types.IsInteger|types.IsUnsigned) == types.IsInteger {
			limit = call.Args[0]
			continue
		}
		name, ok := ast.Unparen(call.Fun).(*ast.Ident)
		if !ok || f.info.Uses[name] != types.Universe.Lookup("len") {
			return
		}
		limit = call.Args[0]
		break
	}
	base, ok := ast.Unparen(limit).(*ast.Ident)
	if !ok {
		return
	}
	header := f.stableHeader(base, body)
	if header == nil {
		return
	}
	ast.Inspect(next, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.FuncLit, *ast.BlockStmt:
			return false
		case *ast.IndexExpr:
			id, a := ast.Unparen(x.X).(*ast.Ident)
			at, b := ast.Unparen(x.Index).(*ast.Ident)
			if a && b && f.info.Uses[id] == header && f.info.Uses[at] == index {
				if f.loopSafe == nil {
					f.loopSafe = make(map[ast.Expr]bool)
				}
				f.loopSafe[x] = true
			}
		}
		return true
	})
}

// After a short input returns, the next statement can read the proven
// prefix. Only follow disjunctions, whose operands must all have been false.
func (f *fn) afterLengthGuard(guard *ast.IfStmt, next ast.Stmt, body *ast.BlockStmt) {
	if guard.Else != nil || len(guard.Body.List) != 1 {
		return
	}
	if _, ok := guard.Body.List[0].(*ast.ReturnStmt); !ok {
		return
	}
	test, ok := ast.Unparen(guard.Cond).(*ast.BinaryExpr)
	for ok && test.Op == token.LOR {
		test, ok = ast.Unparen(test.X).(*ast.BinaryExpr)
	}
	if !ok || (test.Op != token.LSS && test.Op != token.NEQ) {
		return
	}
	call, ok := ast.Unparen(test.X).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return
	}
	name, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok || f.info.Uses[name] != types.Universe.Lookup("len") {
		return
	}
	base, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
	if !ok {
		return
	}
	v := f.stableHeader(base, body)
	limit := f.info.Types[test.Y].Value
	if v == nil || limit == nil {
		return
	}
	n, exact := constant.Int64Val(constant.ToInt(limit))
	if !exact || n <= 0 {
		return
	}
	ast.Inspect(next, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.FuncLit, *ast.BlockStmt:
			return false
		case *ast.IndexExpr:
			id, ok := ast.Unparen(x.X).(*ast.Ident)
			if ok && f.info.Uses[id] == v && f.info.Types[x.Index].Value != nil && f.fitsRange(x.Index, n) {
				if f.loopSafe == nil {
					f.loopSafe = make(map[ast.Expr]bool)
				}
				f.loopSafe[x] = true
			}
		}
		return true
	})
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
	v := f.stableHeader(base, body)
	if v == nil {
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
