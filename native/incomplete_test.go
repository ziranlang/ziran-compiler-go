package main

import (
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncomplete(t *testing.T) {
	for _, tc := range []struct{ code, want string }{
		{`var g C; var p = &g; var v Box[*C]; var s []C; type F func(x C) C`, ""},
		{`var m map[C]int`, "map key"},
		{`var m map[string][0]C`, "map value"},
		{`var ch chan C`, "chan of incomplete"},
		{`func f(){var x C; _ = x}`, "stack allocation"},
		{`var p = new([2]struct{A Alias})`, "can't be allocated"},
		{`var p = &C{}`, "can't be allocated"},
		{`var s = make([]C, 1)`, "can't be allocated"},
		{`var s []C; var x C; var t=append(s,x)`, "can't be allocated"},
		{`var v Box[C]`, "type argument"},
		{`func f[T any](*T){}; func g(v *C){ f(v) }`, "type argument"},
	} {
		dir := t.TempDir()
		src := `package main
import "runtime/cgo"
type C struct{ _ cgo.Incomplete; i int }
type Alias = C
type Box[T any] struct{ V T }
` + tc.code + "\nfunc main(){}\n"
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		p := &program{fset: token.NewFileSet(), packages: map[string]*pkg{}, overlay: "std"}
		err := p.load(dir, []string{"main.go"})
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.code, err, tc.want)
		}
	}
}
