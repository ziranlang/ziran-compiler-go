package main

import (
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbed(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"some data.bin": "\x00\xff?\x00", "empty.bin": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ src, want string }{
		{"//go:embed empty.bin\nvar s string", "requires import"},
		{"//go:embed empty.bin\nvar s int", "cannot apply"},
		{"//go:embed empty.bin\nvar s, t string", "one typed variable"},
		{"//go:embed empty.bin\nvar s = 1", "one typed variable"},
		{"//go:embed *.bin\nvar s []byte", "multiple files"},
		{"var n int //go:embed empty.bin\nvar s string", "misplaced"},
		{"//go:embed empty.bin\nvar (s string)", "misplaced"},
		{"func f(){\n//go:embed empty.bin\nvar s string; _=s}", "misplaced"},
		{"//go:embed \"some data.bin\"\n\nvar s []byte\n//go:embed empty.bin\nvar e []byte", ""},
	} {
		src := "package main\n"
		if tc.want != "requires import" {
			src += "import _ \"embed\"\n"
		}
		src += tc.src + "\nfunc main(){}\n"
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		p := &program{fset: token.NewFileSet(), packages: map[string]*pkg{}, overlay: "std"}
		err := p.load(dir, []string{"main.go"})
		if tc.want != "" {
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s: got %v, want %q", tc.src, err, tc.want)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		vars := p.packages["command-line-arguments"].embeds
		if len(vars) != 2 {
			t.Fatalf("got %d embed variables", len(vars))
		}
		for v, entries := range vars {
			if len(entries) != 1 || entries[0].data != map[string]string{"s": "\x00\xff?\x00", "e": ""}[v.Name()] {
				t.Errorf("%s: %q", v.Name(), entries)
			}
		}
	}
}
