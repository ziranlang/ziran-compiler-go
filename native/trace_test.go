package main

import (
	"go/ast"
	"go/token"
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
