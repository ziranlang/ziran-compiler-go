package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

func TestReceiverLifetimeWithFinalizers(t *testing.T) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "receiver.go", `package p
type record struct { ptr *int }
var retained *record
func (r *record) reset() { r.ptr = nil }
func (r *record) self() *record { return r }
func (r *record) keep() { retained = r }
func (r record) cleared() record { r.reset(); return r }
func use(direct, alias, saved, later, async, bound, mixed record) {
 direct.reset()
 p := alias.self(); _ = p.ptr
 saved.keep()
 defer later.reset()
 go async.reset()
 f := bound.reset; f()
 mixed.reset(); q := &mixed; _ = q.ptr
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	p, err := new(types.Config).Check("p", files, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	g := &gen{callbacks: true, home: map[*types.Package]*pkg{p: {info: info}}, declared: map[*types.Func]*ast.FuncDecl{}, trees: map[ast.Node]map[ast.Node]ast.Node{}, leaking: map[paramKey]level{}}
	for _, decl := range file.Decls {
		if d, ok := decl.(*ast.FuncDecl); ok {
			g.declared[info.Defs[d.Name].(*types.Func)] = d
		}
	}
	for obj, d := range g.declared {
		f := &fn{g: g, info: info, boxed: map[types.Object]bool{}}
		f.findBoxed(d.Body)
		sig := obj.Signature()
		if obj.Name() == "cleared" && f.boxed[sig.Recv()] {
			t.Error("boxed a copied receiver after a non-retaining call")
		}
		for i := range sig.Params().Len() {
			v := sig.Params().At(i)
			if f.boxed[v] != (v.Name() != "direct") {
				t.Errorf("unexpected receiver lifetime for %s", v.Name())
			}
		}
	}
}
