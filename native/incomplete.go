package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Only containment by value propagates sys.NotInHeap. Pointers to an
// incomplete type may themselves be allocated, boxed and instantiated.
func incomplete(t types.Type) bool {
	if t == nil {
		return false
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		obj := n.Obj()
		if obj.Name() == "nih" && obj.Pkg() != nil && obj.Pkg().Path() == "internal/runtime/sys" {
			return true
		}
	}
	switch u := t.Underlying().(type) {
	case *types.Array:
		return incomplete(u.Elem())
	case *types.Struct:
		for i := range u.NumFields() {
			if incomplete(u.Field(i).Type()) {
				return true
			}
		}
	}
	return false
}

// go/types checks assignability. The compiler additionally enforces
// allocation restrictions, including in code unreachable from main.
func checkIncomplete(fset *token.FileSet, item *pkg) error {
	info := item.info
	for _, file := range item.files {
		for node := range ast.Preorder(file) {
			var alloc types.Type
			reject := func(reason string) error { return fmt.Errorf("%s: %s", fset.Position(node.Pos()), reason) }
			switch n := node.(type) {
			case *ast.Ident:
				if ins, ok := info.Instances[n]; ok {
					for i := range ins.TypeArgs.Len() {
						if incomplete(ins.TypeArgs.At(i)) {
							return reject("cannot use incomplete (or unallocatable) type as a type argument")
						}
					}
				}
				if v, ok := info.Defs[n].(*types.Var); ok && v.Kind() == types.LocalVar && v.Name() != "_" && incomplete(v.Type()) {
					return reject("incomplete (or unallocatable) type: stack allocation disallowed")
				}
			case *ast.MapType:
				if incomplete(info.TypeOf(n.Key)) {
					return reject("incomplete (or unallocatable) map key not allowed")
				}
				if incomplete(info.TypeOf(n.Value)) {
					return reject("incomplete (or unallocatable) map value not allowed")
				}
			case *ast.ChanType:
				if incomplete(info.TypeOf(n.Value)) {
					return reject("chan of incomplete (or unallocatable) type not allowed")
				}
			case *ast.CompositeLit:
				if s, ok := info.TypeOf(n).Underlying().(*types.Slice); ok {
					alloc = s.Elem()
				}
				if p, ok := info.TypeOf(n).Underlying().(*types.Pointer); ok {
					alloc = p.Elem()
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					if lit, ok := ast.Unparen(n.X).(*ast.CompositeLit); ok {
						alloc = info.TypeOf(lit)
					}
				}
			case *ast.CallExpr:
				if info.Types[n.Fun].IsType() {
					if to := pointee(info.TypeOf(n)); incomplete(to) {
						if from := pointee(info.TypeOf(n.Args[0])); from != nil && !incomplete(from) {
							return reject("cannot convert Go pointer to pointer to incomplete type")
						}
					}
					continue
				}
				id, _ := ast.Unparen(n.Fun).(*ast.Ident)
				if b, ok := info.Uses[id].(*types.Builtin); ok {
					switch b.Name() {
					case "new":
						alloc = pointee(info.TypeOf(n))
					case "append", "make":
						if s, ok := info.TypeOf(n).Underlying().(*types.Slice); ok {
							alloc = s.Elem()
						}
					}
				}
			}
			if incomplete(alloc) {
				return reject(fmt.Sprintf("%s can't be allocated in Go", alloc))
			}
		}
	}
	return nil
}
