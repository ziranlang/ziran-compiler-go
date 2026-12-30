package main

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type embedEntry struct{ name, data string }

func embedPatterns(args string) ([]string, error) {
	var patterns []string
	for args = strings.TrimSpace(args); args != ""; args = strings.TrimSpace(args) {
		var pattern string
		if args[0] == '"' || args[0] == '`' {
			quoted, err := strconv.QuotedPrefix(args)
			if err != nil {
				return nil, fmt.Errorf("invalid quoted embed pattern: %s", args)
			}
			pattern, _ = strconv.Unquote(quoted)
			args = args[len(quoted):]
			if r, _ := utf8.DecodeRuneInString(args); args != "" && !unicode.IsSpace(r) {
				return nil, fmt.Errorf("missing space after %s", quoted)
			}
		} else {
			n := strings.IndexFunc(args, unicode.IsSpace)
			if n < 0 {
				n = len(args)
			}
			pattern, args = args[:n], args[n:]
		}
		patterns = append(patterns, pattern)
	}
	if len(patterns) == 0 {
		return nil, fmt.Errorf("usage: //go:embed pattern...")
	}
	return patterns, nil
}

// go list resolves the package's union of files, including module boundaries
// and filename restrictions. Partition only that set among the declarations.
// A glob can match a hidden entry directly, but recursion skips it without all:.
func embedMatch(pattern, name string) bool {
	glob, all := strings.CutPrefix(pattern, "all:")
	for part := name; part != "."; part = path.Dir(part) {
		if ok, _ := path.Match(glob, part); ok {
			return true
		}
		if c := path.Base(part)[0]; !all && (c == '.' || c == '_') {
			break
		}
	}
	return false
}

// Directives can be separated from a declaration by blank lines, so the
// declaration's Doc field alone is insufficient. Reject trailing comments.
func (p *program) embedSpec(file *ast.File, pos token.Pos) *ast.ValueSpec {
	line := p.fset.PositionFor(pos, false).Line
	sameLine := func(at token.Pos) bool { return at.IsValid() && p.fset.PositionFor(at, false).Line == line }
	if pos < file.Name.End() || sameLine(file.Name.End()) {
		return nil
	}
	for _, decl := range file.Decls {
		if sameLine(decl.End()) {
			return nil
		}
		if decl.End() <= pos {
			continue
		}
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Tok != token.VAR {
			return nil
		}
		if pos < d.Pos() && !d.Lparen.IsValid() {
			return d.Specs[0].(*ast.ValueSpec)
		}
		if pos <= d.Lparen || sameLine(d.Lparen) || sameLine(d.Pos()) {
			return nil
		}
		for _, spec := range d.Specs {
			if pos < spec.Pos() {
				return spec.(*ast.ValueSpec)
			}
			if pos < spec.End() || sameLine(spec.End()) {
				return nil
			}
		}
		return nil
	}
	return nil
}

func (p *program) checkEmbeds(item *pkg) error {
	patterns := map[*types.Var][]string{}
	var vars []*types.Var
	for _, file := range item.files {
		for _, group := range file.Comments {
			for _, c := range group.List {
				args, ok := strings.CutPrefix(c.Text, "//go:embed")
				if !ok || args != "" && args[0] != ' ' {
					continue
				}
				pos := p.fset.Position(c.Pos())
				if !slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool {
					s, _ := strconv.Unquote(i.Path.Value)
					return s == "embed"
				}) {
					return fmt.Errorf("%s: go:embed requires import \"embed\"", pos)
				}
				spec := p.embedSpec(file, c.Pos())
				if spec == nil {
					return fmt.Errorf("%s: misplaced go:embed directive", pos)
				}
				if len(spec.Names) != 1 || spec.Type == nil || len(spec.Values) != 0 {
					return fmt.Errorf("%s: go:embed requires one typed variable without an initializer", pos)
				}
				list, err := embedPatterns(args)
				if err != nil {
					return fmt.Errorf("%s: %w", pos, err)
				}
				v, ok := item.info.Defs[spec.Names[0]].(*types.Var)
				if !ok {
					return fmt.Errorf("%s: unresolved go:embed variable", pos)
				}
				if patterns[v] == nil {
					vars = append(vars, v)
				}
				patterns[v] = append(patterns[v], list...)
			}
		}
	}
	if len(vars) == 0 {
		return nil
	}
	return p.readEmbeds(item, vars, patterns)
}

func (p *program) readEmbeds(item *pkg, vars []*types.Var, patterns map[*types.Var][]string) error {
	item.embeds = make(map[*types.Var][]embedEntry)
	contents := map[string]string{}
	for _, v := range vars {
		pos := p.fset.Position(v.Pos())
		names := map[string]bool{}
		for _, pattern := range patterns[v] {
			found := false
			for _, name := range item.EmbedFiles {
				if embedMatch(pattern, name) {
					names[name] = true
					found = true
				}
			}
			if !found {
				return fmt.Errorf("%s: no matching files for go:embed %q", pos, pattern)
			}
		}
		named, ok := types.Unalias(v.Type()).(*types.Named)
		fs := ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "embed" && named.Obj().Name() == "FS"
		if !fs {
			slice, ok := under(v.Type()).(*types.Slice)
			if under(v.Type()) != types.Typ[types.String] && !(ok && types.Identical(under(slice.Elem()), types.Typ[types.Uint8])) {
				return fmt.Errorf("%s: go:embed cannot apply to var of type %s", pos, v.Type())
			}
			if len(names) != 1 {
				return fmt.Errorf("%s: multiple files for type %s", pos, v.Type())
			}
		}
		var entries []embedEntry
		for _, name := range item.EmbedFiles {
			if !names[name] {
				continue
			}
			data, ok := contents[name]
			if !ok {
				b, err := os.ReadFile(filepath.Join(item.Dir, filepath.FromSlash(name)))
				if err != nil {
					return fmt.Errorf("%s: %w", pos, err)
				}
				data = string(b)
				contents[name] = data
			}
			entries = append(entries, embedEntry{name, data})
			if fs {
				for dir := path.Dir(name); dir != "." && !names[dir]; dir = path.Dir(dir) {
					names[dir] = true
					entries = append(entries, embedEntry{name: dir + "/"})
				}
			}
		}
		// embed.FS binary-searches by parent directory, then by base name.
		slices.SortFunc(entries, func(a, b embedEntry) int {
			x, y := strings.TrimSuffix(a.name, "/"), strings.TrimSuffix(b.name, "/")
			if c := cmp.Compare(path.Dir(x), path.Dir(y)); c != 0 {
				return c
			}
			return cmp.Compare(path.Base(x), path.Base(y))
		})
		item.embeds[v] = entries
	}
	return nil
}

func (g *gen) embedGlobal(v *types.Var, name string, entries []embedEntry) {
	t := g.c(v.Type())
	data := entries[0].data
	switch u := under(v.Type()).(type) {
	case *types.Basic:
		fmt.Fprintf(&g.data, "static %s %s = %s;\n", t, name, text(data))
	case *types.Slice:
		// Every byte-slice variable owns its writable backing storage.
		fmt.Fprintf(&g.data, "static uint8_t %s_bytes[] = %s;\n", name, quote(data))
		fmt.Fprintf(&g.data, "static %s %s = {%s_bytes,%d,%d};\n", t, name, name, len(data), len(data))
	case *types.Struct:
		slice := pointee(u.Field(0).Type())
		file := under(slice).(*types.Slice).Elem()
		fmt.Fprintf(&g.data, "static %s %s_files[] = {\n", g.c(file), name)
		for _, entry := range entries {
			fmt.Fprintf(&g.data, "{%s,", text(entry.name))
			if strings.HasSuffix(entry.name, "/") {
				fmt.Fprintln(&g.data, "{0},{{0}}},")
				continue
			}
			fmt.Fprintf(&g.data, "%s,{{", text(entry.data))
			hash := sha256.Sum256([]byte(entry.data))
			for _, b := range hash[:16] {
				fmt.Fprintf(&g.data, "%d,", b)
			}
			fmt.Fprintln(&g.data, "}}},")
		}
		fmt.Fprintf(&g.data, "};\nstatic %s %s_slice = {%s_files,%d,%d};\n", g.c(slice), name, name, len(entries), len(entries))
		fmt.Fprintf(&g.data, "static %s %s = {&%s_slice};\n", t, name, name)
	}
}
