package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

type wrapperKey struct {
	of     *ctype
	method string
}

// An instance is one function to emit, with its type arguments chosen.
type instance struct {
	fn   *types.Func
	with map[*types.TypeParam]types.Type
	name string
}

type gen struct {
	callbacks       bool
	faults          bool
	moves           map[string]*types.Signature
	bodies          []functionBody
	sources         *sourceMap
	p               *program
	serial          int
	records         map[string][]*ctype
	recordOrder     []*ctype
	descriptors     map[string][]*ctype
	descriptorOrder []*ctype
	wrappers        map[wrapperKey]string
	reflected       map[wrapperKey]string
	reflectCalls    bool
	makeCallback    string
	jsonCalls       map[string]string
	jsonUnmarshal   string
	jsonCases       strings.Builder
	called          map[string]bool // Method names called through interfaces.
	localDefs       map[*types.Func][]localDef
	declared        map[*types.Func]*ast.FuncDecl
	home            map[*types.Package]*pkg
	linked          map[string]*types.Func // Bodies given to other packages by go:linkname.
	instances       map[*types.Func][]*instance
	queue           []*instance
	globals         map[*types.Var]string
	values          map[string]string // Function name to its closure object.
	shapes          map[string]*shape
	shapeOrder      []*shape
	codes           int
	trees           map[ast.Node]map[ast.Node]ast.Node
	readOnly        map[paramKey]bool
	leaking         map[paramKey]level
	guess           map[paramKey]level // While functions that call each other are followed.
	followed        map[paramKey]bool
	prototypes      strings.Builder
	data            strings.Builder
	code            strings.Builder
}

// A fn emits one C function.
type fn struct {
	loopSafe            map[ast.Expr]bool // Proven loop guards and element accesses.
	temps               []heldTemp
	byteLocals          map[types.Object]string // Padded locals. Empty until their slot is declared.
	quoteEscape         *types.Var              // ASCII escape table for jsonwire.AppendQuote.
	lastCall            *ast.CallExpr
	lastVars            []*types.Var
	entry, literalCount int
	sourceName          string

	g        *gen
	info     *types.Info
	with     bindings
	sig      *types.Signature
	names    map[types.Object]string
	mutable  map[*types.Var]bool
	lengths  map[types.Object]int64        // Immutable slice headers with a known length.
	fixed    map[types.Object]fixedLiteral // Immutable locals initialized with a function literal.
	boxed    map[types.Object]bool         // See findBoxed.
	results  []string
	named    bool
	deferred bool
	catches  bool     // A deferred call may recover from a panic.
	again    bool     // A goto may repeat any statement.
	hoisted  []string // Declarations for the start of the function.
	onStack  bool     // The next closure lives as long as the function.
	launch   bool     // Allocate the next closure with its goroutine.
	out      []string
	scopes   []*scope
	label    string
	frame    string  // The frame that owns deferred calls.
	called   string  // The frame that called this function, if it can recover.
	over     *yields // Set in the body of a loop over a function.
}

// A yields is the body of a loop over a function, emitted as a closure. Code
// that leaves the loop records how, returns false and lets the loop finish it.
type yields struct {
	exits []*ast.BranchStmt
	ret   bool
	bare  bool
}

// A scope is a statement that break or continue can leave.
type scope struct {
	label               string
	loop                bool
	breakTo, continueTo string
	breakUsed, nextUsed bool
	natural, body       bool
}

// A function literal assigned directly to a package variable has no side
// effects until the variable is used. Reject fields, indirect stores and
// calls, which can have effects even when the value is never read.
func registrationTarget(info *types.Info, body *ast.BlockStmt) *types.Var {
	if body == nil || len(body.List) != 1 {
		return nil
	}
	a, ok := body.List[0].(*ast.AssignStmt)
	if !ok || a.Tok != token.ASSIGN || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return nil
	}
	if _, ok := ast.Unparen(a.Rhs[0]).(*ast.FuncLit); !ok {
		return nil
	}
	var id *ast.Ident
	switch lhs := ast.Unparen(a.Lhs[0]).(type) {
	case *ast.Ident:
		id = lhs
	case *ast.SelectorExpr:
		if info.Selections[lhs] != nil {
			return nil
		}
		id = lhs.Sel
	default:
		return nil
	}
	v, _ := info.Uses[id].(*types.Var)
	if v == nil || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() {
		return nil
	}
	if _, ok := under(v.Type()).(*types.Signature); !ok {
		return nil
	}
	return v
}

func compile(p *program, main *pkg, header string) []byte {
	return generate(p, main, header, nil, false, false)
}

func generate(p *program, main *pkg, header string, sources *sourceMap, callbacks, faults bool) []byte {
	g := &gen{faults: faults, callbacks: callbacks, p: p, localDefs: map[*types.Func][]localDef{}, sources: sources, records: map[string][]*ctype{}, descriptors: map[string][]*ctype{},
		wrappers: map[wrapperKey]string{}, shapes: map[string]*shape{}, called: map[string]bool{}, declared: map[*types.Func]*ast.FuncDecl{},
		home: map[*types.Package]*pkg{}, linked: map[string]*types.Func{}, instances: map[*types.Func][]*instance{},
		globals: map[*types.Var]string{}, values: map[string]string{},
		trees: map[ast.Node]map[ast.Node]ast.Node{}, leaking: map[paramKey]level{}, readOnly: map[paramKey]bool{}}
	var links [][3]string // Package, its name, the name elsewhere.
	for _, item := range p.order {
		g.home[item.types] = item
		g.indexLocalTypes(item)
		for _, file := range item.files {
			for _, decl := range file.Decls {
				if f, ok := decl.(*ast.FuncDecl); ok {
					if object, ok := item.info.Defs[f.Name].(*types.Func); ok {
						g.declared[object] = f
					}
				}
			}
			for _, group := range file.Comments {
				for _, comment := range group.List {
					words := strings.Fields(comment.Text)
					if len(words) != 3 || words[0] != "//go:linkname" {
						continue
					}
					links = append(links, [3]string{item.types.Path(), words[1], words[2]})
				}
			}
		}
	}
	lookup := func(path, name string) *types.Func {
		if item := p.packages[path]; item != nil && item.types != nil {
			if object, ok := item.types.Scope().Lookup(name).(*types.Func); ok && g.declared[object] != nil && g.declared[object].Body != nil {
				return object
			}
		}
		return nil
	}
	// On the selected Go target, chacha8_stub.s contains a single jump
	// to the toolchain's Go implementation. Resolve it before lowering.
	if body := lookup("internal/chacha8rand", "block_generic"); body != nil {
		entry, _ := body.Pkg().Scope().Lookup("block").(*types.Func)
		if entry != nil && types.Identical(entry.Type(), body.Type()) {
			g.linked[qualified(entry)] = body
		}
	}
	// The portable target has no per-thread DIT state. Resolve the two
	// runtime hooks to the selected toolchain's internal/runtime/sys bodies.
	// crypto/subtle still tests sys.DITSupported before calling either.
	links = append(links,
		[3]string{"internal/runtime/sys", "EnableDIT", "crypto/subtle.setDITEnabled"},
		[3]string{"internal/runtime/sys", "DisableDIT", "crypto/subtle.setDITDisabled"},
	)
	for _, link := range links {
		dot := strings.LastIndexByte(link[2], '.')
		if dot < 0 {
			continue
		}
		if body := lookup(link[0], link[1]); body != nil {
			g.linked[link[2]] = body
		} else if body := lookup(link[2][:dot], link[2][dot+1:]); body != nil {
			g.linked[link[0]+"."+link[1]] = body
		}
	}
	runtimeScope := p.packages["runtime"].types.Scope()
	failure := g.box(runtimeScope.Lookup("errorString").Type())
	nilPanic := g.box(types.NewPointer(runtimeScope.Lookup("PanicNilError").Type()))
	assertion := g.box(types.NewPointer(runtimeScope.Lookup("TypeAssertionError").Type()))
	g.called["Error"], g.called["String"] = true, true

	// The runtime numbers its own two functions.
	enter, fire := g.shape("void", nil), g.shape("void", []string{"GoAny", "uint64_t", "int64_t"})
	enter.code, fire.code, g.codes = []string{"go_main"}, []string{"go_wake_sleeper"}, 2
	g.shape("GoString", nil)
	entry := g.function(main.types.Scope().Lookup("main").(*types.Func), nil)
	// Package initializers run in dependency order. An initializer without a
	// reachable use is dropped only from the standard library.
	var inits strings.Builder
	type pending struct {
		item *pkg
		init *types.Initializer
	}
	done := map[*types.Initializer]bool{}
	bodies := map[*types.Initializer]string{}
	// A registration can become reachable after another initializer or method
	// is emitted. Record each call's original position before resolving uses.
	type initCall struct {
		fn     *types.Func
		target *types.Var
		code   string
	}
	initFunctions := map[*pkg][]*initCall{}
	var registrations []*initCall
	for _, item := range p.order {
		for _, file := range item.files {
			for _, decl := range file.Decls {
				if f, ok := decl.(*ast.FuncDecl); ok && f.Recv == nil && f.Name.Name == "init" {
					object := item.info.Defs[f.Name].(*types.Func)
					call := &initCall{fn: object}
					initFunctions[item] = append(initFunctions[item], call)
					if item.Standard {
						call.target = registrationTarget(item.info, f.Body)
						if time := p.packages["time"]; item.ImportPath == "time/tzdata" && time != nil {
							call.target, _ = time.types.Scope().Lookup("loadFromEmbeddedTZData").(*types.Var)
						}
					}
					if call.target != nil {
						registrations = append(registrations, call)
					} else {
						call.code = g.function(object, nil)
					}
				}
			}
		}
	}
	for again := true; again; {
		again = false
		g.drain()
		for _, call := range registrations {
			if call.code == "" && g.globals[call.target] != "" {
				call.code = g.function(call.fn, nil)
				again = true
			}
		}
		for _, item := range p.order {
			for _, init := range item.info.InitOrder {
				if done[init] {
					continue
				}
				wanted := !item.Standard
				for _, v := range init.Lhs {
					if g.globals[v] != "" {
						wanted = true
					}
				}
				if wanted {
					done[init], again = true, true
					bodies[init] = g.initializer(item, init)
				}
			}
		}
		if g.methods() {
			again = true
		}
	}
	for _, item := range p.order {
		for _, init := range item.info.InitOrder {
			inits.WriteString(bodies[init])
		}
		for _, call := range initFunctions[item] {
			if call.code != "" {
				fmt.Fprintf(&inits, "  %s();\n", call.code)
			}
		}
	}

	g.jsonDispatch()
	var out, types_, described strings.Builder
	if g.makeCallback != "" {
		g.reflectMakers()
	}
	if g.reflectCalls {
		g.reflectDispatch()
	}
	g.describe(&described)
	runtime := p.packages["runtime"]
	reached := func(path, name string) bool {
		pkg := p.packages[path]
		if pkg == nil || pkg.types == nil {
			return false
		}
		fn, ok := pkg.types.Scope().Lookup(name).(*types.Func)
		return ok && len(g.instances[fn]) != 0
	}
	used := func(name string) bool { return reached("runtime", name) }
	// Stack inspection and allocation profiles need a frame chain and source map.
	events := used("startEvents") || used("readEvents") || used("StopTrace")
	for _, name := range []string{"userLog", "userTaskCreate", "userTaskEnd", "userRegion", "runtime_traceAdvance", "runtime_traceClockNow", "runtime_traceClockUnitsPerSecond"} {
		events = events || reached("runtime/trace", name)
	}
	contention := used("SetBlockProfileRate") || used("SetMutexProfileFraction") || used("readContention")
	traceback := reached("runtime/debug", "SetTraceback")
	cpu := used("SetCPUProfileRate") || reached("runtime/pprof", "readCPU")
	trace := cpu || events || contention || traceback || used("tracePCs") || used("traceInfo") || used("traceStack") || used("readProfile") ||
		used("traceGoroutines") || reached("runtime/pprof", "traceGoroutines") || reached("runtime/pprof", "pcLimit") ||
		reached("runtime/pprof", "runtime_setProfLabel") || reached("runtime/pprof", "runtime_getProfLabel")
	needsFaults := reached("runtime/debug", "SetPanicOnFault")
	if sources == nil && trace || !callbacks && used("watch") || !faults && needsFaults {
		if trace {
			sources = newSourceMap()
		}
		return generate(p, main, header, sources, used("watch"), needsFaults)
	}
	if faults {
		header = "#define GO_HAS_FAULTS 1\n" + header
	}
	if sources != nil {
		header = fmt.Sprintf("#define GO_SITE_COUNT %d\n", len(sources.sites)) + header
	}
	if traceback {
		header = "#define GO_HAS_TRACEBACK 1\n" + header
	}
	if cpu {
		header = "#define GO_HAS_CPU 1\n#define GO_CPU_ACTIVE (go_cpu.period != 0)\n" + header
	} else if sources != nil {
		header = "#define GO_CPU_ACTIVE 0\n" + header
	}
	if contention {
		header = "#define GO_HAS_CONTENTION 1\n" + header
	}
	if events {
		header = "#define GO_HAS_EVENTS 1\n" + header
	}
	if used("readProfile") {
		rate := runtime.types.Scope().Lookup("MemProfileRate").(*types.Var)
		header = "#define GO_HAS_PROFILE 1\n#define GO_PROFILE_RATE " + g.globals[rate] + "\n" + header
	}
	if used("watch") || used("unwatch") {
		header = "#define GO_HAS_CALLBACKS 1\n" + header
	}
	if used("Goexit") || reached("iter", "goexit") {
		header = "#define GO_HAS_EXIT 1\n" + header
	}
	if reached("syscall", "remapMemory") || reached("syscall", "mapMemory") ||
		reached("syscall", "protectMemory") || reached("syscall", "unmapMemory") {
		header = "#define GO_HAS_MMAP 1\n" + header
	}
	if used("GOROOT") {
		root := filepath.Dir(filepath.Dir(runtime.Dir))
		header = "#define GO_DEFAULT_ROOT " + literal(root) + "\n" + header
	}
	fmt.Fprintf(&out, "/* Generated from Go by gonative. */\n%s\n", header)
	for _, r := range g.recordOrder {
		fmt.Fprintf(&out, "typedef struct %s %s;\n", r.name, r.name)
	}
	for _, r := range g.recordOrder {
		g.define(&types_, r)
	}
	out.WriteString(types_.String())
	out.WriteString(g.prototypes.String())
	if sources != nil {
		g.writeSources(&out)
	}
	out.WriteString(described.String())
	out.WriteString(g.data.String())
	out.WriteString(g.code.String())
	for _, b := range g.bodies {
		g.writeBody(&out, b)
	}
	fmt.Fprintf(&out, "static const GoType *const go_error_type = %s;\n", failure)
	fmt.Fprintf(&out, "static const GoType *const go_nil_panic_type = %s;\n", nilPanic)
	fmt.Fprintf(&out, "static const GoType *const go_assertion_type = %s;\n", assertion)
	fmt.Fprintf(&out, "\nstatic void go_main(void *env) {\n  (void)env;\n%s  %s();\n}\n\n", inits.String(), entry)
	for _, s := range g.shapeOrder {
		s.define(&out)
	}
	g.marks(&out)
	out.WriteString("int main(int argc, char **argv) {\n  static GoFunc start = {K_go_main};\n  go_argc = argc;\n  go_argv = argv;\n  go_schedule(&start);\n  go_flush();\n  return 0;\n}\n")
	return []byte(out.String())
}

// marks emits the function that shows the collector the variables of packages.
// A pointer is passed by value, so that it can stay in a slot of its own.
func (g *gen) marks(out *strings.Builder) {
	var lines []string
	for v, name := range g.globals {
		if zeroSize(v.Type()) || pointerless(v.Type()) {
			continue
		}
		line := fmt.Sprintf("  go_mark_range((uintptr_t)&%s, sizeof %s);\n", name, name)
		switch under(v.Type()).(type) {
		case *types.Pointer, *types.Map, *types.Chan, *types.Signature, *types.Basic:
			if !isString(v.Type()) {
				line = fmt.Sprintf("  go_mark((uintptr_t)%s);\n", name)
			}
		}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	fmt.Fprintf(out, "static void go_mark_globals(void) {\n%s  go_mark_range((uintptr_t)go_parked, sizeof go_parked);\n  go_mark((uintptr_t)go_timers);\n  go_mark((uintptr_t)go_first);\n  go_mark((uintptr_t)go_current);\n#ifdef GO_HAS_CPU\n  go_mark_range((uintptr_t)go_cpu.tags, go_cpu.count * sizeof *go_cpu.tags);\n#endif\n#if defined(GO_SITE_COUNT) || !defined(GO_ON_ZX)\n  go_mark((uintptr_t)go_youngest);\n#endif\n}\n\n", strings.Join(lines, ""))
}

func (g *gen) drain() {
	for len(g.queue) > 0 {
		next := g.queue[0]
		g.queue = g.queue[1:]
		g.emit(next)
	}
}

// methods emits interface entry points for boxed types whose method names are
// called through some interface.
func (g *gen) methods() bool {
	added := false
	for i := 0; i < len(g.descriptorOrder); i++ {
		d := g.descriptorOrder[i]
		if known := len(g.descriptorOrder); d.state < 2 && (d.boxed || d.state == 0) {
			d.state = 1
			if d.boxed {
				d.state = 2
			}
			g.related(d)
			added = added || len(g.descriptorOrder) > known
		}
		if d.boxed && g.reflected != nil && isInterface(d.go_) {
			iface := under(d.go_).(*types.Interface)
			for j := range iface.NumMethods() {
				m := iface.Method(j)
				key := wrapperKey{d, methodName(m)}
				if g.reflected[key] == "" {
					g.reflected[key] = ", 0, 0, " + g.box(methodSignature(nil, m.Signature())) + ", 0"
					added = true
				}
			}
		}
		if !d.boxed || isInterface(d.go_) {
			continue
		}
		set := types.NewMethodSet(d.go_)
		for j := range set.Len() {
			chosen := set.At(j)
			name := methodName(chosen.Obj())
			key := wrapperKey{d, name}
			reflect := g.reflected != nil && chosen.Obj().Exported()
			if (g.called[name] || reflect) && g.wrappers[key] == "" {
				g.wrappers[key] = g.wrapper(d.go_, chosen)
				added = true
			}
			if reflect && g.reflected[key] == "" {
				g.reflected[key] = g.reflectMethod(d.go_, chosen.Type().(*types.Signature), g.wrappers[key])
				added = true
			}
		}
	}
	return added
}

func (g *gen) wrapper(t types.Type, chosen *types.Selection) string {
	g.serial++
	name := fmt.Sprintf("w_%s_%d", mangle(chosen.Obj().Name()), g.serial)
	sig := chosen.Type().(*types.Signature)
	f := &fn{g: g, names: map[types.Object]string{}, sig: sig}
	receiver := "(*(" + g.c(t) + " *)data)"
	if pointee(t) != nil {
		receiver = "((" + g.c(t) + ")data)"
	} else if scalar(t) {
		receiver = "(*(" + g.c(t) + " *)data)"
	}
	params, args := []string{"void *data"}, []string{}
	for i := range sig.Params().Len() {
		params = append(params, fmt.Sprintf("%s a%d", g.c(sig.Params().At(i).Type()), i))
		args = append(args, fmt.Sprintf("a%d", i))
	}
	if !g.canRecover(chosen.Obj().(*types.Func)) {
		f.line("go_called = 0;")
	}
	// A nil *T can satisfy an interface via T's value method. Report the
	// implicit wrapper dereference separately from a nil receiver in Go code.
	method := chosen.Obj().(*types.Func)
	if recv, ok := pointee(t).(*types.Named); ok && len(chosen.Index()) == 1 && pointee(method.Signature().Recv().Type()) == nil {
		msg := "value method " + functionName(method) + " called using nil *" + recv.Obj().Name() + " pointer"
		f.line("if (!data) go_panic_text(%s);", quote(msg))
	}
	call := f.callMethod(token.NoPos, receiver, t, chosen, nil, args)
	if sig.Results().Len() > 0 {
		call = "return " + call
	}
	f.line("%s;", call)
	head := fmt.Sprintf("static %s %s(%s)", g.result(sig), name, strings.Join(params, ", "))
	fmt.Fprintf(&g.prototypes, "%s;\n", head)
	fmt.Fprintf(&g.code, "%s {\n%s}\n\n", head, f.text())
	g.add(g.shapeOf(sig), name)
	return name
}

var builtIn = map[string]bool{
	"unicode/utf8.DecodeLastRuneInString":      true,
	"unicode/utf8.DecodeRuneInString":          true,
	"crypto/internal/constanttime.boolToUint8": true,
	"crypto/internal/fips140/sha256.block":     true,
}

// receiverArgs binds the type parameters of a method's receiver.
func receiverArgs(method *types.Func, receiver types.Type) map[*types.TypeParam]types.Type {
	params := method.Origin().Signature().RecvTypeParams()
	if params.Len() == 0 {
		return nil
	}
	if p := pointee(receiver); p != nil {
		receiver = p
	}
	args := types.Unalias(receiver).(*types.Named).TypeArgs()
	with := map[*types.TypeParam]types.Type{}
	for i := range params.Len() {
		with[params.At(i)] = args.At(i)
	}
	return with
}

// function names the C function of OBJECT with type arguments WITH.
func (g *gen) function(object *types.Func, with map[*types.TypeParam]types.Type) string {
	return g.functionAt(object, with, object.Pos())
}

// For declarations without an implementation, point at the use that made
// the function necessary, rather than the toolchain's declaration.
func (g *gen) functionAt(object *types.Func, with map[*types.TypeParam]types.Type, pos token.Pos) string {
	object = object.Origin()
	if object.Pkg() != nil && object.Pkg().Path() == unixPackage && linuxTraps[qualified(object)] != nil {
		unsupported(pos, "%s requires a supported constant trap", qualified(object))
	}
	for _, old := range g.instances[object] {
		same := len(old.with) == len(with)
		for p, t := range with {
			same = same && types.Identical(old.with[p], t)
		}
		if same {
			return old.name
		}
	}
	g.serial++
	sig := object.Signature()
	path := ""
	if object.Pkg() != nil {
		path = mangle(object.Pkg().Path()) + "_"
	}
	name := fmt.Sprintf("%s%s_%d", path, mangle(object.Name()), g.serial)
	if object.Pkg() != nil && object.Pkg().Path() == "internal/reflectlite" {
		switch object.Name() {
		case "methodInfo":
			if g.reflected == nil {
				g.reflected = map[wrapperKey]string{}
			}
		case "makerCode":
			g.makeCallback = g.function(object.Pkg().Scope().Lookup("runMade").(*types.Func), nil)
		case "invoke":
			g.reflectCalls = true
		}
	}
	if qualified(object) == "runtime.readProfile" {
		// Allocation sampling reads the Go variable even if the program never
		// names it. Retain its initializer along with the profiler.
		g.global(object.Pkg().Scope().Lookup("MemProfileRate").(*types.Var))
	}
	decl := g.declared[object]
	if decl == nil {
		unsupported(pos, "%s has no source", object.FullName())
	}
	// The runtime also has the functions that Go compilers build in.
	bodiless := decl.Body == nil || builtIn[qualified(object)]
	if body := g.linked[qualified(object)]; bodiless && body != nil {
		return g.functionAt(body, with, pos)
	}
	if bodiless {
		// The runtime provides functions that Go declares without a body.
		name = "gort_" + path + mangle(object.Name())
	}
	for _, wrong := range g.home[object.Pkg()].wrong {
		if decl.Pos() <= wrong.Pos && wrong.Pos < decl.End() {
			unsupported(wrong.Pos, "%s", wrong.Msg)
		}
	}
	made := &instance{object, with, name}
	g.instances[object] = append(g.instances[object], made)
	if bodiless {
		if n := sig.Results().Len(); n > 1 {
			// The runtime stores several results through pointers.
			given := name
			name = fmt.Sprintf("%s_%d", given, g.serial)
			made.name = name
			_, args := g.params(sig)
			for i := range n {
				args = append(args, fmt.Sprintf("&r.r%d", i))
			}
			head := g.head(made, sig)
			fmt.Fprintf(&g.prototypes, "%s;\n", head)
			fmt.Fprintf(&g.code, "%s {\n  %s r = {};\n  %s(%s);\n  return r;\n}\n\n", head, g.result(sig), given, strings.Join(args, ", "))
		}
		return name
	}
	fmt.Fprintf(&g.prototypes, "%s;\n", g.head(made, sig))
	g.queue = append(g.queue, made)
	return name
}

func qualified(object *types.Func) string {
	if object.Pkg() == nil {
		return object.Name()
	}
	return object.Pkg().Path() + "." + object.Name()
}

func (g *gen) head(made *instance, sig *types.Signature) string {
	plainSig := subst(types.NewSignatureType(nil, nil, nil, sig.Params(), sig.Results(), sig.Variadic()), bindings{args: made.with}).(*types.Signature)
	var params []string
	if r := sig.Recv(); r != nil {
		params = append(params, g.c(subst(r.Type(), bindings{args: made.with}))+" p_recv")
	}
	for i := range plainSig.Params().Len() {
		params = append(params, fmt.Sprintf("%s p%d", g.c(plainSig.Params().At(i).Type()), i))
	}
	if len(params) == 0 {
		params = []string{"void"}
	}
	return fmt.Sprintf("static %s %s(%s)", g.result(plainSig), made.name, strings.Join(params, ", "))
}

func (g *gen) emit(made *instance) {
	// A type synthesized during lowering may have no position of its own.
	// Retain the enclosing declaration when reporting such failures.
	defer func() {
		if problem := recover(); problem != nil {
			if fail, ok := problem.(failure); ok && !fail.pos.IsValid() {
				unsupported(made.fn.Pos(), "in %s: %s", made.fn.FullName(), fail.why)
			}
			panic(problem)
		}
	}()
	decl, sig := g.declared[made.fn], made.fn.Signature()
	f := &fn{g: g, info: g.home[made.fn.Pkg()].info, with: g.bind(made), sig: sig,
		names: map[types.Object]string{}, boxed: map[types.Object]bool{}}
	if g.sources != nil {
		f.traceStart(made.name, functionName(made.fn), decl.Pos())
	}
	if made.fn.Pkg().Path() == "unicode" && made.fn.Name() == "IsSpace" && sig.Recv() == nil {
		f.spaceRange(made.fn, decl)
	}
	// Avoid constructing a strings.Builder for length-preserving ASCII maps.
	if made.fn.Pkg().Path() == "strings" && sig.Recv() == nil {
		switch made.fn.Name() {
		case "ToUpper", "ToLower":
			first := 'a'
			if made.fn.Name() == "ToLower" {
				first = 'A'
			}
			f.line("GoString mapped;")
			f.line("if (go_ascii_case(p0, '%c', &mapped)) {", first)
			f.traceEnd()
			f.line("return mapped;")
			f.line("}")
		}
	}
	f.littleEndian(made.fn, decl)
	switch qualified(made.fn) {
	case "encoding/json/internal/jsonwire.AppendQuote":
		table, ok := made.fn.Pkg().Scope().Lookup("escapeASCII").(*types.Var)
		if ok && types.Identical(table.Type(), types.NewArray(types.Typ[types.Uint8], 128)) {
			f.quoteEscape = table
		}
	case "internal/stringslite.Clone":
		// Clone owns its result. Copy directly into fresh storage without
		// constructing a temporary slice and converting it through unsafe.
		if sig.Recv() == nil && sig.Params().Len() == 1 && sig.Results().Len() == 1 &&
			sig.Params().At(0).Type() == types.Typ[types.String] && sig.Results().At(0).Type() == types.Typ[types.String] {
			f.line("if (%sp0.n > 0) {", f.unprofiled())
			f.line("uint8_t *data = go_new_plain(p0.n);")
			f.line("go_copy(data, p0.p, p0.n);")
			f.traceEnd()
			f.line("return (GoString){data, p0.n};")
			f.line("}")
		}
	case "time.UTC":
		f.timeUTC(made.fn)
	case "time.Date":
		f.utcDate(made.fn)
	case "time.initLocal":
		f.localTimezone(made.fn)
	case "time.Format":
		f.formatTime(made.fn)
	case "time.appendFormat":
		f.appendTimePrefix(made.fn)
	case "time.nextStdChunk":
		f.timeChunk(made.fn)
	case "time.parse", "time.parseRFC3339":
		f.parseTimestamp(made.fn)
	case "time.getnum":
		f.readTimeDigits(sig)
	case "time.appendInt":
		f.appendTimeDigits(sig)
	case "hash/crc32.slicingUpdate":
		f.crcBlocks(sig, decl)
	}
	if !f.trimSpace(made.fn, decl) {
		f.findBoxed(decl.Body)
		if r := sig.Recv(); r != nil && len(decl.Recv.List[0].Names) > 0 {
			f.param(f.info.Defs[decl.Recv.List[0].Names[0]], "p_recv")
		}
		f.body(decl.Type, decl.Body)
	}
	head := g.head(made, sig)
	if g.callbacks {
		// Callers discovered later can still request an argument transfer.
		g.bodies = append(g.bodies, functionBody{made.name, head, f.text()})
	} else {
		fmt.Fprintf(&g.code, "%s {\n%s}\n\n", head, f.text())
	}
}

// Fuse the standard slicing-by-eight loop. The bytes and the masked word
// indices prove every table access in bounds. Leave the short tail and nil
// table handling to the original function.
func (f *fn) crcBlocks(sig *types.Signature, decl *ast.FuncDecl) {
	params := sig.Params()
	if sig.Recv() != nil || params.Len() != 3 || !types.Identical(params.At(0).Type(), types.Typ[types.Uint32]) || !types.Identical(params.At(2).Type(), types.NewSlice(types.Typ[types.Byte])) {
		return
	}
	ptr, ok := params.At(1).Type().(*types.Pointer)
	if !ok {
		return
	}
	rows, ok := ptr.Elem().Underlying().(*types.Array)
	if !ok || rows.Len() != 8 || !types.Identical(rows.Elem().Underlying(), types.NewArray(types.Typ[types.Uint32], 256)) {
		return
	}
	var loop *ast.ForStmt
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if loop == nil {
			loop, _ = n.(*ast.ForStmt)
		}
		return loop == nil
	})
	if loop == nil {
		return
	}
	f.line("#if defined(GO_ON_ZX) || (defined(__BYTE_ORDER__) && __BYTE_ORDER__ == __ORDER_LITTLE_ENDIAN__)")
	f.line("if (p1 && p2.n >= 16) {")
	f.line("p0 = ~p0;")
	// Keep the hot cursor in a scalar and advance the slice header once.
	// The standard loop leaves one through eight bytes for the tail.
	f.line("int64_t consumed = (p2.n - 1) & ~7ll;")
	f.line("uint8_t *end = p2.p + consumed;")
	f.line("for (uint8_t *cursor = p2.p; cursor != end; cursor += 8) {")
	f.sampleAt(loop.Pos())
	f.line("uint32_t word;")
	f.line("memcpy(&word, cursor, 4);")
	f.line("word ^= p0;")
	f.line("p0 = p1->v[0].v[cursor[7]] ^ p1->v[1].v[cursor[6]] ^")
	f.line("     p1->v[2].v[cursor[5]] ^ p1->v[3].v[cursor[4]] ^")
	f.line("     p1->v[4].v[word >> 24] ^ p1->v[5].v[(word >> 16) & 255] ^")
	f.line("     p1->v[6].v[(word >> 8) & 255] ^ p1->v[7].v[word & 255];")
	f.line("}")
	f.line("p2.p = end; p2.n -= consumed; p2.c -= consumed;")
	f.line("p0 = ~p0;")
	f.line("}")
	f.line("#endif")
}

// The standard library checks the final byte before reading or writing
// any part of a word. Preserve that panic and use memcpy for unaligned
// buffers without assuming that a byte slice aliases an integer object.
func (f *fn) littleEndian(obj *types.Func, decl *ast.FuncDecl) {
	name := obj.Name()
	switch obj.Pkg().Path() {
	case "encoding/binary":
		recv := obj.Signature().Recv()
		if recv == nil {
			return
		}
		t, ok := types.Unalias(recv.Type()).(*types.Named)
		if !ok || t.Obj().Name() != "littleEndian" {
			return
		}
	case "internal/byteorder":
		if !strings.HasPrefix(name, "LE") {
			return
		}
		name = strings.TrimPrefix(name, "LE")
	default:
		return
	}
	word, put := strings.CutPrefix(name, "Put")
	var size int
	switch word {
	case "Uint16":
		size = 2
	case "Uint32":
		size = 4
	case "Uint64":
		size = 8
	default:
		return
	}
	f.line("#if defined(GO_ON_ZX) || (defined(__BYTE_ORDER__) && __BYTE_ORDER__ == __ORDER_LITTLE_ENDIAN__)")
	f.traceAt(decl.Body.List[0].Pos())
	f.line("GO_BOUND(%dll, p0.n, false);", size-1)
	if put {
		f.line("memcpy(p0.p, &p1, %d);", size)
		f.traceEnd()
		f.line("return;")
	} else {
		f.line("uint%d_t word;", size*8)
		f.line("memcpy(&word, p0.p, %d);", size)
		f.traceEnd()
		f.line("return word;")
	}
	f.line("#endif")
}

// The R16 ranges cannot contain a supplementary rune. Read the live
// White_Space table because Go programs can replace it or add R32 ranges.
// Leave nil tables and invalid offsets to the original Go checks.
func (f *fn) spaceRange(obj *types.Func, decl *ast.FuncDecl) {
	table, ok := obj.Pkg().Scope().Lookup("White_Space").(*types.Var)
	if !ok || pointee(table.Type()) == nil || len(decl.Body.List) == 0 {
		return
	}
	layout, ok := under(pointee(table.Type())).(*types.Struct)
	if !ok || layout.NumFields() != 3 || layout.Field(1).Name() != "R32" || layout.Field(2).Name() != "LatinOffset" {
		return
	}
	name := f.g.global(table)
	f.line("if (p0 > 65535 && %s && !%s->%s.n && %s->%s >= 0) {", name, name, fieldName(layout, 1), name, fieldName(layout, 2))
	f.traceAt(decl.Body.List[0].Pos())
	f.traceEnd()
	f.line("return false;")
	f.line("}")
}

// Fuse TrimSpace's forward and reverse scans. The first retained rune
// cannot also be trailing whitespace. Use Go's own ASCII table and call
// unicode.IsSpace directly so changes to unicode.White_Space stay visible.
func (f *fn) trimSpace(obj *types.Func, decl *ast.FuncDecl) bool {
	if obj.Name() != "TrimSpace" || obj.Pkg().Path() != "strings" || obj.Signature().Recv() != nil {
		return false
	}
	// If the toolchain changes the internal table, compile its Go body.
	table, ok := obj.Pkg().Scope().Lookup("asciiSpace").(*types.Var)
	if !ok || !types.Identical(table.Type(), types.NewArray(types.Typ[types.Uint8], 256)) {
		return false
	}
	u := f.g.p.packages["unicode"]
	if u == nil || u.types == nil || len(decl.Body.List) == 0 {
		return false
	}
	isSpace, ok := u.types.Scope().Lookup("IsSpace").(*types.Func)
	if !ok {
		return false
	}
	ascii := f.g.global(table)
	space := f.g.function(isSpace, nil)
	f.line("int64_t width = 0;")
	f.line("while (p0.n) {")
	f.sampleAt(decl.Body.List[0].Pos())
	f.line("int32_t r = go_decode(p0, 0, &width);")
	f.line("if (!(r < 128 ? %s.v[r] : %s(r))) break;", ascii, space)
	f.line("p0.p += width;")
	f.line("p0.n -= width;")
	f.line("}")
	f.line("if (!p0.n) p0.p = 0;")
	f.line("int64_t first = width;")
	f.line("while (p0.n > first) {")
	f.sampleAt(decl.Body.List[0].Pos())
	f.line("int32_t r;")
	f.line("gort_unicode_utf8_DecodeLastRuneInString(p0, &r, &width);")
	f.line("if (!(r < 128 ? %s.v[r] : %s(r))) break;", ascii, space)
	f.line("p0.n -= width;")
	f.line("}")
	f.traceEnd()
	f.line("return p0;")
	return true
}

func (f *fn) body(kind *ast.FuncType, body *ast.BlockStmt) {
	index := 0
	for _, field := range kind.Params.List {
		if len(field.Names) == 0 {
			index++
		}
		for _, name := range field.Names {
			f.param(f.info.Defs[name], fmt.Sprintf("p%d", index))
			index++
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BlockStmt:
			f.loopBounds(n, body)
		case *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			f.again = f.again || n.Tok == token.GOTO
		case *ast.DeferStmt:
			f.deferred = true
			f.catches = f.catches || f.recovers(n.Call)
		}
		return true
	})
	if kind.Results != nil {
		for _, field := range kind.Results.List {
			for _, name := range field.Names {
				f.named = true
				object := f.info.Defs[name]
				if name.Name == "_" || object == nil {
					t := f.tmp(f.t(field.Type), f.g.zero(f.t(field.Type)))
					f.results = append(f.results, t)
					continue
				}
				if f.catches {
					f.boxed[object] = true
				}
				f.local(object, "")
				f.results = append(f.results, f.names[object])
			}
		}
	}
	if recovering(f.info, body) {
		f.called = "called"
		f.line("GoFrame *called = go_take_called();")
	}
	results := subst(f.sig.Results(), f.with).(*types.Tuple)
	if !f.deferred {
		f.statements(body)
		if results.Len() == 0 {
			f.traceEnd()
		}
		if results.Len() > 0 && !ends(body.List) {
			f.line("go_unreachable();")
			f.line("return %s;", f.zeroResult(results))
		}
		return
	}
	// Results must survive the jump that recovers from a panic.
	if !f.named {
		for i := range results.Len() {
			t := results.At(i).Type()
			if !f.catches {
				f.results = append(f.results, f.tmp(t, f.g.zero(t)))
				continue
			}
			box := f.next("r")
			f.line("%s *%s = %s;", f.g.c(t), box, f.g.allocate(t, ""))
			f.results = append(f.results, "(*"+box+")")
		}
	}
	// A fault may interrupt a callee without its own defer. Resume at the
	// nearest defer frame and run the panic on the normal goroutine stack.
	// Modified automatic objects are indeterminate after a signal jump.
	if f.g.faults {
		f.line("GoFrame *frame = go_new(sizeof(GoFrame));")
		f.frame = "frame"
	} else {
		f.line("GoFrame frame;")
		f.frame = "&frame"
	}
	if f.catches || f.g.faults {
		f.line("jmp_buf jump;")
	}
	start := len(f.out)
	inside := f.apart(func() {
		if f.g.faults {
			f.line("go_enter(frame, &jump);")
			f.line("switch (_setjmp(jump)) { case 2: go_fault_panic(); case 0:;")
		} else if f.catches {
			f.line("go_enter(&frame, &jump);")
			f.line("if (_setjmp(jump) == 0) {")
		} else {
			f.line("go_enter(&frame, 0);")
			f.line("{")
		}
		f.statements(body)
		f.traceAt(body.Rbrace)
		f.line("goto done;")
		f.line("}")
	})
	f.out = append(append(f.out[:start], f.hoisted...), inside...)
	f.line("done:;")
	f.line("go_run_deferred(%s);", f.frame)
	f.returnResults(f.results, results)
}

// recovers tells whether the deferred CALL may recover from a panic. Only the
// deferred function itself can, not one that it calls.
func (f *fn) recovers(call *ast.CallExpr) bool {
	var body *ast.BlockStmt
	info := f.info
	fun := ast.Unparen(call.Fun)
	if index, ok := fun.(*ast.IndexExpr); ok {
		fun = ast.Unparen(index.X)
	}
	switch fun := fun.(type) {
	case *ast.FuncLit:
		body = fun.Body
	case *ast.Ident, *ast.SelectorExpr:
		name, ok := fun.(*ast.Ident)
		if !ok {
			name = fun.(*ast.SelectorExpr).Sel
		}
		if _, ok := info.Uses[name].(*types.Builtin); ok {
			return false
		}
		callee, ok := info.Uses[name].(*types.Func)
		if !ok {
			return true
		}
		return f.g.canRecover(callee)
	default:
		return true
	}
	return recovering(info, body)
}

// An indirect deferred call offers its frame to the concrete callee. If
// that body has no recover, discard the frame before calling any helpers.
// Interface forwarding and synthetic wrappers must preserve it.
func (g *gen) canRecover(callee *types.Func) bool {
	callee = callee.Origin()
	if recv := callee.Signature().Recv(); recv != nil && isInterface(recv.Type()) {
		return true
	}
	decl := g.declared[callee]
	return decl == nil || decl.Body != nil && recovering(g.home[callee.Pkg()].info, decl.Body)
}

// recovering tells whether BODY itself calls recover.
func recovering(info *types.Info, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.Ident:
			if b, ok := info.Uses[n].(*types.Builtin); ok && b.Name() == "recover" {
				found = true
			}
		}
		return !found
	})
	return found
}

func (f *fn) zeroResult(results *types.Tuple) string {
	if results.Len() == 1 {
		return f.g.zero(results.At(0).Type())
	}
	return "(" + f.g.c(plain(results)) + "){}"
}

func (f *fn) returnResults(values []string, results *types.Tuple) {
	if f.entry != 0 {
		// Evaluate every return operand while its Go frame is still visible.
		values = append([]string(nil), values...)
		for i, v := range values {
			values[i] = f.snapshot(results.At(i).Type(), v)
		}
		f.traceEnd()
	}
	switch len(values) {
	case 0:
		f.line("return;")
	case 1:
		f.line("return %s;", values[0])
	default:
		f.line("return (%s){%s};", f.g.c(plain(results)), strings.Join(values, ", "))
	}
}

// pointerless tells whether the collector can skip values of type T.
func pointerless(t types.Type) bool {
	switch u := under(t).(type) {
	case *types.Basic:
		return u.Kind() != types.UnsafePointer && u.Info()&types.IsString == 0
	case *types.Array:
		return pointerless(u.Elem())
	case *types.Tuple:
		// Multiple results occupy one temporary. It only needs clearing
		// when at least one result can keep a heap object alive.
		for i := range u.Len() {
			if !pointerless(u.At(i).Type()) {
				return false
			}
		}
		return true
	case *types.Struct:
		for i := range u.NumFields() {
			if !pointerless(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

// allocate makes cleared memory for a T, or for COUNT of them.
func (g *gen) allocate(t types.Type, count string) string {
	if incomplete(t) {
		unsupported(token.NoPos, "%s can't be allocated in Go", t)
	}
	size := "sizeof(" + g.c(t) + ")"
	if count != "" {
		size = count + " * (int64_t)" + size
	}
	if pointerless(t) {
		return "go_new_plain(" + size + ")"
	}
	return "go_new(" + size + ")"
}

func ends(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	_, ok := list[len(list)-1].(*ast.ReturnStmt)
	return ok
}

func (f *fn) t(e ast.Expr) types.Type { return types.Unalias(subst(f.info.TypeOf(e), f.with)) }

func (f *fn) next(stem string) string {
	f.g.serial++
	return fmt.Sprintf("%s_%d", stem, f.g.serial)
}

func (f *fn) line(format string, args ...any) { f.out = append(f.out, fmt.Sprintf(format, args...)) }

func (f *fn) text() string {
	var out strings.Builder
	for _, l := range f.out {
		out.WriteString("  ")
		out.WriteString(l)
		out.WriteByte('\n')
	}
	return out.String()
}

func (f *fn) tmp(t types.Type, value string) string {
	name := f.next("t")
	f.temporary(name, t)
	f.line("%s %s = %s;", f.g.c(t), name, value)
	return name
}

// apart runs EMIT and returns the lines it wrote instead of keeping them.
func (f *fn) apart(emit func()) []string {
	kept := f.out
	f.out = nil
	emit()
	lines := f.out
	f.out = kept
	return lines
}

func (f *fn) param(object types.Object, name string) {
	if object == nil || object.Name() == "_" {
		return
	}
	if f.boxed[object] {
		f.local(object, name)
		if t := subst(object.Type(), f.with); f.g.callbacks && !pointerless(t) {
			f.releaseSlot(name, t)
		}
	} else {
		f.names[object] = name
	}
}

// local declares a variable with VALUE, or with its zero value.
func (f *fn) local(object types.Object, value string) {
	t := subst(object.Type(), f.with)
	if f.takeResult(object, t, value) {
		return
	}
	name := f.next("v_" + mangle(object.Name()))
	if value == "" {
		value = f.g.zero(t)
	}
	if f.boxed[object] {
		f.line("%s *%s = %s;", f.g.c(t), name, f.g.allocate(t, ""))
		f.line("*%s = %s;", name, value)
		name = "(*" + name + ")"
	} else if _, clear := f.byteLocals[object]; clear {
		f.byteSlot(name, t, value)
		f.byteLocals[object] = name
		name += ".v"
	} else {
		f.line("%s %s = %s;", f.g.c(t), name, value)
	}
	f.names[object] = name
}

func (g *gen) global(v *types.Var) string {
	if name := g.globals[v]; name != "" {
		return name
	}
	if zeroSize(v.Type()) {
		name := "(*(" + g.c(v.Type()) + " *)&go_zerobase)"
		g.globals[v] = name
		return name
	}
	g.serial++
	name := fmt.Sprintf("g_%s_%d", mangle(v.Name()), g.serial)
	g.globals[v] = name
	if home := g.home[v.Pkg()]; home != nil && home.embeds[v] != nil {
		g.embedGlobal(v, name, home.embeds[v])
	} else {
		fmt.Fprintf(&g.data, "static %s %s;\n", g.c(v.Type()), name)
	}
	return name
}

// Constant array literals cannot observe a partially initialized variable.
// Write their elements into the zeroed global instead of putting an entire
// copy of each lookup table on the startup goroutine's shadow stack.
func (f *fn) initArray(v *types.Var, rhs ast.Expr) bool {
	lit, ok := ast.Unparen(rhs).(*ast.CompositeLit)
	if !ok || v.Name() == "_" || !types.Identical(v.Type(), f.t(lit)) {
		return false
	}
	a, ok := under(v.Type()).(*types.Array)
	if !ok {
		return false
	}
	if _, ok := under(a.Elem()).(*types.Basic); !ok {
		return false
	}
	for _, e := range lit.Elts {
		if pair, ok := e.(*ast.KeyValueExpr); ok {
			e = pair.Value
		}
		if f.info.Types[e].Value == nil {
			return false
		}
	}
	dest := f.g.global(v)
	if int64(len(lit.Elts)) < a.Len() {
		// Earlier initializers can write through an interface method.
		f.line("go_zero(&%s, sizeof %s);", dest, dest)
	}
	f.compositeInto(lit, v.Type(), dest)
	return true
}

func (g *gen) initializer(item *pkg, init *types.Initializer) string {
	f := &fn{g: g, info: item.info, sig: types.NewSignatureType(nil, nil, nil, nil, nil, false),
		names: map[types.Object]string{}, boxed: map[types.Object]bool{}}
	name := f.next("init")
	f.traceStart(name, item.types.Path()+".init", init.Rhs.Pos())
	f.findBoxed(init.Rhs)
	if g.callbacks {
		f.temps = []heldTemp{}
	}
	if len(init.Lhs) == 1 {
		v := init.Lhs[0]
		if !f.initArray(v, init.Rhs) {
			value := f.convert(f.expr(init.Rhs), f.t(init.Rhs), v.Type())
			if v.Name() != "_" {
				f.line("%s = %s;", g.global(v), value)
			} else {
				f.line("(void)%s;", value)
			}
		}
	} else {
		results := f.t(init.Rhs).(*types.Tuple)
		values := f.many(init.Rhs, len(init.Lhs))
		for i, v := range init.Lhs {
			if v.Name() != "_" {
				f.line("%s = %s;", g.global(v), f.convert(values[i], results.At(i).Type(), v.Type()))
			}
		}
	}
	f.releaseTemps(0)
	f.traceEnd()
	fmt.Fprintf(&g.prototypes, "static void %s(void);\n", name)
	fmt.Fprintf(&g.code, "static void %s(void) {\n%s}\n\n", name, f.text())
	return "  " + name + "();\n"
}
