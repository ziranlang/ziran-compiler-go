package main

import (
	"bytes"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

func TestUnusedRegistration(t *testing.T) {
	dir := t.TempDir()
	source := `package main
import _ "log"
func main() { println(1) }
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	p := &program{fset: token.NewFileSet(), packages: map[string]*pkg{}, overlay: "std"}
	if err := p.load(dir, []string{"main.go"}); err != nil {
		t.Fatal(err)
	}
	code := compile(p, p.packages["command-line-arguments"], "")
	if bytes.Contains(code, []byte("gort_runtime_tracePCs(")) || bytes.Contains(code, []byte("GoTrace trace =")) {
		t.Fatal("unused log callback pulled in runtime.Caller and stack tracking")
	}
}
