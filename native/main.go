// Command gonative compiles a Go program to one C99 file for Ziran's C path.
//
// Go's own parser and type checker decide what the program means. This command
// only lowers the checked syntax, so types, constants and overload-free name
// resolution follow the Go specification. Functions are emitted on demand,
// starting from main, and a construct without a lowering is an error only when
// the program can reach it.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Source files are chosen for a 64-bit little-endian target whose math and
// crypto packages are written in Go. No machine code of that target is used.
var listEnv = []string{"GOOS=linux", "GOARCH=mips64le", "CGO_ENABLED=0", "GOWORK=off"}

var sizes = &types.StdSizes{WordSize: 8, MaxAlign: 8}

// ZX has no system zoneinfo directory. Use the selected Go toolchain's IANA database.
const listTags = "purego,math_big_pure_go,timetzdata"

type listed struct {
	ImportPath, Dir, Name string
	GoFiles, EmbedFiles   []string
	ImportMap             map[string]string
	Standard              bool
	Error                 *struct{ Err string }
}

type pkg struct {
	listed
	files  []*ast.File
	types  *types.Package
	info   *types.Info
	wrong  []types.Error
	embeds map[*types.Var][]embedEntry
}

type program struct {
	fset     *token.FileSet
	packages map[string]*pkg
	order    []*pkg
	overlay  string
}

// A failure is a source construct that this command cannot lower.
type failure struct {
	pos token.Pos
	why string
}

func list(dir string, args []string) ([]listed, error) {
	command := exec.Command("go", append([]string{"list", "-deps", "-json=ImportPath,Dir,Name,GoFiles,EmbedFiles,ImportMap,Standard,Error", "-tags", listTags}, args...)...)
	command.Dir = dir
	command.Env = append(os.Environ(), listEnv...)
	var problems bytes.Buffer
	command.Stderr = &problems
	data, err := command.Output()
	if err != nil {
		return nil, errors.New(strings.TrimSpace(problems.String()))
	}
	var result []listed
	for decoder := json.NewDecoder(bytes.NewReader(data)); ; {
		var item listed
		if err := decoder.Decode(&item); err == io.EOF {
			return result, nil
		} else if err != nil {
			return nil, err
		}
		if item.Error != nil {
			return nil, errors.New(item.Error.Err)
		}
		result = append(result, item)
	}
}

// replaced reports whether PATH has a version written for this runtime.
func (p *program) replaced(path string) []string {
	files, _ := filepath.Glob(filepath.Join(p.overlay, path, "*.go"))
	return files
}

func (p *program) load(dir string, args []string) error {
	items, err := list(dir, args)
	if err != nil {
		return err
	}
	// A replacement may import packages that the original did not.
	known := map[string]bool{}
	for _, item := range items {
		known[item.ImportPath] = true
	}
	extra := []string{}
	if known["runtime/cgo"] && !known["internal/runtime/sys"] {
		known["internal/runtime/sys"] = true
		extra = append(extra, "internal/runtime/sys")
	}
	for _, path := range []string{"runtime", "strconv", "iter"} {
		if !known[path] {
			known[path] = true
			extra = append(extra, path)
		}
	}
	for _, item := range items {
		for _, file := range p.replaced(item.ImportPath) {
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range parsed.Imports {
				if path := strings.Trim(spec.Path.Value, `"`); !known[path] && path != "unsafe" {
					known[path] = true
					extra = append(extra, path)
				}
			}
		}
	}
	if len(extra) > 0 {
		more, err := list(dir, extra)
		if err != nil {
			return err
		}
		items = append(items, more...)
	}
	for _, item := range items {
		if p.packages[item.ImportPath] == nil && item.ImportPath != "unsafe" {
			p.packages[item.ImportPath] = &pkg{listed: item}
		}
	}
	for _, item := range items {
		if item.ImportPath != "unsafe" {
			if _, err := p.check(item.ImportPath); err != nil {
				return err
			}
		}
	}
	return nil
}

type importer struct {
	p    *program
	from *pkg
}

func (i importer) Import(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	if mapped, ok := i.from.ImportMap[path]; ok {
		path = mapped
	}
	return i.p.check(path)
}

// These source files also contain platform-specific definitions supplied by
// std/os. Keep the toolchain's portable operations and the entire dirFS type.
var osFunctions = map[string][]string{
	"file.go":       {"NewFile", "UserCacheDir", "UserConfigDir", "UserHomeDir", "DirFS"},
	"file_unix.go":  {"newFileFromNewFile", "newFile", "net_newUnixFile", "Truncate", "fixLongPath"},
	"file_posix.go": {"Chown", "Lchown", "Chtimes", "chtimesUtimes"},
	"proc.go":       {"Getuid", "Geteuid", "Getgid", "Getegid", "Getgroups"},
	"env.go":        {"Expand", "ExpandEnv", "isShellSpecialVar", "isAlphaNum", "getShellName"},
}

// Keep the toolchain's file lifetime, descriptor locking and deadline logic.
// The C99 runtime implements the poll hooks used by internal/poll.FD.
var osFileMethods = []string{
	"Fd", "fd", "Close", "close", "Read", "read", "write", "checkValid",
	"ReadAt", "pread", "WriteAt", "pwrite", "Seek", "seek",
	"Chmod", "chmod", "Chown", "Chdir", "Truncate", "Sync", "SyscallConn",
	"SetDeadline", "setDeadline", "SetReadDeadline", "setReadDeadline", "SetWriteDeadline", "setWriteDeadline",
}

func selectOS(file *ast.File, names []string) {
	file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
		switch decl := d.(type) {
		case *ast.GenDecl:
			if decl.Tok == token.IMPORT {
				return false
			}
			if decl.Tok == token.TYPE && len(decl.Specs) == 1 {
				name := decl.Specs[0].(*ast.TypeSpec).Name.Name
				return name != "dirFS" && name != "file" && name != "newFileKind"
			}
			if decl.Tok == token.VAR && len(decl.Specs) == 1 {
				return decl.Specs[0].(*ast.ValueSpec).Names[0].Name != "errWriteAtInAppendMode"
			}
			if decl.Tok == token.CONST && len(decl.Specs) > 0 {
				return decl.Specs[0].(*ast.ValueSpec).Names[0].Name != "kindNewFile"
			}
		case *ast.FuncDecl:
			if decl.Recv == nil {
				return !slices.Contains(names, decl.Name.Name)
			}
			if ptr, ok := decl.Recv.List[0].Type.(*ast.StarExpr); ok {
				recv, ok := ptr.X.(*ast.Ident)
				return !ok || (recv.Name != "File" && recv.Name != "file") || !slices.Contains(osFileMethods, decl.Name.Name)
			}
			recv, ok := decl.Recv.List[0].Type.(*ast.Ident)
			return !ok || recv.Name != "dirFS"
		}
		return true
	})
}

// check type-checks one package after the packages it imports.
func (p *program) check(path string) (*types.Package, error) {
	item := p.packages[path]
	if item == nil {
		return nil, fmt.Errorf("package %s was not listed", path)
	}
	if item.types != nil {
		return item.types, nil
	}
	// The toolchain defines Incomplete in cgo.go alongside the import C
	// preamble. Its declaration and the underlying sys marker are pure Go.
	if item.Standard && path == "runtime/cgo" && !slices.Contains(item.GoFiles, "cgo.go") {
		item.GoFiles = append(item.GoFiles, "cgo.go")
	}
	files := p.replaced(path)
	// Keep the toolchain's panic replay and closure lifetime rules. Only
	// the Once primitive itself depends on the cooperative scheduler.
	if item.Standard && path == "sync" {
		files = append(files, filepath.Join(item.Dir, "oncefunc.go"))
	}
	edwards := item.Standard && path == "crypto/internal/fips140/edwards25519"
	if item.Standard && path == "internal/reflectlite" {
		files = append(files, filepath.Join(item.Dir, "..", "..", "reflect", "iter.go"))
	}
	if files == nil || edwards || item.Standard && (path == "iter" || path == "regexp/syntax" || path == "runtime/pprof" || path == "os" || path == "internal/syscall/unix" || path == "net") {
		for _, name := range item.GoFiles {
			// Keep the installed toolchain's directory traversal, symlink
			// resolution and inode comparisons. Only the descriptor operations
			// underneath them depend on the C99 file space.
			if item.Standard && path == "os" {
				switch name {
				case "types.go", "types_unix.go", "stat.go", "stat_linux.go",
					"error.go", "error_errno.go", "dir.go", "dir_unix.go", "dirent_linux.go", "removeall_at.go", "pipe2_unix.go", "rawconn.go",
					"path.go", "path_unix.go", "root.go", "root_unix.go", "root_openat.go",
					"root_nonwindows.go", "eloop_other.go", "tempfile.go", "exec.go", "exec_posix.go", "exec_linux.go", "exec_unix.go":
				default:
					if osFunctions[name] == nil {
						continue
					}
				}
			}
			if item.Standard && path == "internal/syscall/unix" && (name == "at.go" || name == "fchmodat_linux.go" || name == "utimes.go") {
				continue
			}
			// Match syscall's Linux descriptor, errno and mapping constants.
			// Keep the selected source architecture's syscall numbers for lookup.
			if path == unixPackage && name == "zerrors_linux_mips64le.go" {
				name = "zerrors_linux_amd64.go"
			}
			if !filepath.IsAbs(name) {
				name = filepath.Join(item.Dir, name)
			}
			files = append(files, name)
		}
	}
	for _, name := range files {
		file, err := parser.ParseFile(p.fset, name, nil, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if item.Standard && path == "os" && filepath.Dir(name) == item.Dir {
			if names := osFunctions[filepath.Base(name)]; names != nil {
				selectOS(file, names)
			}
		}
		if item.Standard && path == "os" && filepath.Base(name) == "removeall_at.go" {
			for _, d := range file.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "removeAll" {
					fn.Name.Name = "removeImageTree"
				}
			}
		}
		if item.Standard && path == "internal/reflectlite" {
			file.Name.Name = "reflectlite"
		}
		if item.Standard && path == "iter" && filepath.Base(name) == "iter.go" {
			adaptIterator(file)
		}
		// Keep the toolchain's node compiler. Recursive calls pass through
		// the overlay so long optional chains can be compiled iteratively.
		if item.Standard && path == "regexp/syntax" && filepath.Base(name) == "compile.go" {
			for _, d := range file.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.Name == "compile" {
					fn.Name.Name = "compileNode"
				}
			}
		}
		// Keep Go's implementation for single-use public keys. The overlay
		// shares its point operations and fixed-base tables for repeated keys.
		if edwards && filepath.Base(name) == "scalarmult.go" {
			for _, d := range file.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.Name == "VarTimeDoubleScalarBaseMult" {
					fn.Name.Name = "singleUseDoubleScalarBaseMult"
				}
			}
		}
		// C99 process descriptors use PIDs. Keep the toolchain's PID signal
		// checks and substitute only the entry points that require pidfds.
		if item.Standard && path == "os" && filepath.Base(name) == "exec_unix.go" {
			file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
				fn, ok := d.(*ast.FuncDecl)
				return ok && (fn.Name.Name == "findProcess" || fn.Name.Name == "signal" || fn.Name.Name == "wait")
			})
		}
		if item.Standard && path == "os" && filepath.Base(name) == "exec_posix.go" {
			file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
				fn, ok := d.(*ast.FuncDecl)
				return ok && fn.Name.Name == "startProcess"
			})
		}
		// The C99 host exposes getifaddrs, not Linux netlink messages.
		if item.Standard && path == "net" && filepath.Base(name) == "interface_linux.go" {
			file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
				fn, ok := d.(*ast.FuncDecl)
				return ok && fn.Recv == nil && (fn.Name.Name == "interfaceAddrTable" || fn.Name.Name == "interfaceTable")
			})
		}
		// The installed pprof package owns profile formatting. Replace the
		// hooks tied to Go's scheduler, allocator and executable addresses.
		if item.Standard && path == "runtime/pprof" && filepath.Base(name) != "portable.go" {
			file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
				if fn, ok := d.(*ast.FuncDecl); ok {
					switch fn.Name.Name {
					case "readProfile", "pprof_threadCreateInternal", "lockProfiles", "runtime_expandFinalInlineFrame", "runtime_FrameSymbolName", "runtime_FrameStartLine", "readMapping", "pprof_goroutineProfileWithLabels", "writeHeapInternal",
						"pprof_blockProfileInternal", "pprof_mutexProfileInternal", "pprof_cyclesPerSecond", "pprof_makeProfStack":
						return true
					}
				}
				return false
			})
		}
		item.files = append(item.files, file)
	}
	item.info = &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{},
	}
	var first error
	conf := types.Config{
		Importer: importer{p, item}, Sizes: sizes,
		IgnoreFuncBodies: false, FakeImportC: true,
		Error: func(err error) {
			// A standard function that uses something the replaced
			// packages lack fails only when the program reaches it.
			if wrong, ok := err.(types.Error); ok && item.Standard {
				item.wrong = append(item.wrong, wrong)
			} else if first == nil {
				first = err
			}
		},
	}
	name := path
	if item.Name == "main" {
		name = "main"
	}
	sources := item.files
	if item.Standard && path == "syscall" {
		var err error
		sources, err = p.syscallSignatures(item)
		if err != nil {
			return nil, err
		}
	}
	checked, _ := conf.Check(name, p.fset, sources, item.info)
	if first != nil {
		return nil, first
	}
	if !item.Standard && p.packages["runtime/cgo"] != nil {
		if err := checkIncomplete(p.fset, item); err != nil {
			return nil, err
		}
	}
	if err := p.checkEmbeds(item); err != nil {
		return nil, err
	}
	item.types = checked
	p.order = append(p.order, item)
	return checked, nil
}

func run() (err error) {
	output := flag.String("o", "", "C file to write")
	root := flag.String("root", "", "directory with runtime.h and std")
	flag.Parse()
	if flag.NArg() == 0 || *output == "" || *root == "" {
		return errors.New("usage: gonative -root DIR -o FILE.c PACKAGE-OR-FILES")
	}
	args, dir := flag.Args(), "."
	if strings.HasSuffix(args[0], ".go") {
		dir = filepath.Dir(args[0])
		for i := range args {
			if args[i], err = filepath.Abs(args[i]); err != nil {
				return err
			}
		}
	} else if info, e := os.Stat(args[0]); e == nil && info.IsDir() {
		dir, args = args[0], []string{"."}
	}
	p := &program{fset: token.NewFileSet(), packages: map[string]*pkg{}, overlay: filepath.Join(*root, "std")}
	if err := p.load(dir, args); err != nil {
		return err
	}
	var main *pkg
	for _, item := range p.order {
		if item.Name == "main" {
			main = item
		}
	}
	if main == nil {
		return errors.New("no main package")
	}
	defer func() {
		switch caught := recover().(type) {
		case nil:
		case failure:
			err = fmt.Errorf("%s: Go: %s", p.fset.Position(caught.pos), caught.why)
		default:
			panic(caught)
		}
	}()
	header, err := os.ReadFile(filepath.Join(*root, "runtime.h"))
	if err != nil {
		return err
	}
	text := string(header)
	for _, name := range []string{"heap.h", "netpoll.h", "json.h", "profile.h", "events.h", "contention.h", "cpu.h"} {
		part, err := os.ReadFile(filepath.Join(*root, name))
		if err != nil {
			return err
		}
		text = strings.Replace(text, "#include \""+name+"\"\n", string(part), 1)
	}
	// Only compiler-owned overlays can supply C99 definitions for their
	// bodyless declarations. Never search the application's package directory.
	for _, item := range p.order {
		if !filepath.IsLocal(item.ImportPath) || len(p.replaced(item.ImportPath)) == 0 {
			continue
		}
		part, err := os.ReadFile(filepath.Join(p.overlay, item.ImportPath, "native.h"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		text += "\n" + string(part) + "\n"
	}
	return os.WriteFile(*output, compile(p, main, text), 0o644)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Retain iter.Pull and Pull2 from the installed toolchain. The scheduler
// supplies their coroutine primitives. Goexit is reached directly because
// runtime itself imports reflectlite, which uses iter.Seq.
func adaptIterator(file *ast.File) {
	file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
		switch d := d.(type) {
		case *ast.FuncDecl:
			return d.Name.Name == "newcoro" || d.Name.Name == "coroswitch"
		case *ast.GenDecl:
			d.Specs = slices.DeleteFunc(d.Specs, func(s ast.Spec) bool {
				switch s := s.(type) {
				case *ast.TypeSpec:
					return s.Name.Name == "coro"
				case *ast.ImportSpec:
					return s.Path.Value == `"runtime"`
				}
				return false
			})
			return len(d.Specs) == 0
		}
		return false
	})
	file.Imports = slices.DeleteFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == `"runtime"` })
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Goexit" {
				c.Fun = &ast.Ident{NamePos: s.Pos(), Name: "goexit"}
			}
		}
		return true
	})
}
