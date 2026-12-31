package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func TestSamplingKeepsStatementLocations(t *testing.T) {
	files := token.NewFileSet()
	src := files.AddFile("loop.go", -1, 16)
	src.SetLines([]int{0, 4, 8, 12})
	f := &fn{g: &gen{p: &program{fset: files}, sources: newSourceMap()}}
	f.traceStart("work", "main.work", src.Pos(0))
	f.traceAt(src.Pos(4))
	f.traceAt(src.Pos(8))
	f.loop(&ast.ForStmt{For: src.Pos(12), Body: &ast.BlockStmt{}}, "")
	code := f.text()
	// Even an empty loop must sample. Straight-line statements only update the PC.
	before, loop, ok := strings.Cut(code, "for (")
	if !ok || strings.Count(before, "go_cpu_poll();") != 1 || strings.Count(before, "trace.pc = ") != 2 || !strings.Contains(loop, "go_cpu_poll();") {
		t.Fatalf("unexpected trace and sample sites:\n%s", code)
	}
}

func TestScalarTraceSites(t *testing.T) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "scalar.go", `package p
func work(i, n int, a []int, call func() int) {
	i++
	i = i + n
	i = i / n
	i = i << n
	i = a[i]
	i = call()
	a[i]++
	var x any
	x = i
	_ = x
	for i < n { i++ }
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := new(types.Config).Check("p", files, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	f := &fn{g: &gen{p: &program{fset: files}, sources: newSourceMap()}, info: info, names: map[types.Object]string{}}
	for _, v := range info.Defs {
		if v != nil {
			f.names[v] = v.Name()
		}
	}
	body := file.Decls[0].(*ast.FuncDecl).Body.List
	for i, want := range []bool{false, false, true, true, true, true, true, true, true} {
		if f.traceStatement(body[i]) != want {
			t.Errorf("wrong trace decision for statement %d", i)
		}
	}
	f.traceStart("work", "p.work", body[0].Pos())
	f.loop(body[len(body)-1].(*ast.ForStmt), "")
	if !strings.Contains(f.text(), "if (GO_CPU_ACTIVE) {\n  trace.pc = ") || strings.Count(f.text(), "go_cpu_poll();") != 2 {
		t.Fatalf("loop PC and sample must stay together:\n%s", f.text())
	}
	f.g.faults = true
	if !f.traceStatement(body[0]) || !f.traceStatement(body[1]) {
		t.Fatal("lost fault locations")
	}
}
