// Package runtime has the parts of Go's runtime interface that compiled
// programs can use.
package runtime

import "unsafe"

const (
	GOOS     = "linux"
	GOARCH   = "zx"
	Compiler = "ziran"
)

type Error interface {
	error
	RuntimeError()
}

type Func struct {
	name  string
	entry uintptr
}

func traceInfo(pc uintptr) (name, file string, line int, entry uintptr)
func tracePCs(skip int, pcs *uintptr, n int) int
func traceStack(buf *byte, n int, all bool) int

// All call sites in one function share the same *Func. The single-threaded
// scheduler cannot switch during this lookup and insertion.
var functions = make(map[uintptr]*Func)

func FuncForPC(pc uintptr) *Func {
	name, _, _, entry := traceInfo(pc)
	if entry == 0 {
		return nil
	}
	if f := functions[entry]; f != nil {
		return f
	}
	f := &Func{name, entry}
	functions[entry] = f
	return f
}
func (f *Func) Name() string {
	if f == nil {
		return ""
	}
	return f.name
}

type Frame struct {
	PC       uintptr
	Func     *Func
	Function string
	File     string
	Line     int
	Entry    uintptr
}
type Frames struct{ pcs []uintptr }

func (f *Frames) Next() (Frame, bool) {
	for len(f.pcs) > 0 {
		pc := f.pcs[0] &^ uintptr(1)
		f.pcs = f.pcs[1:]
		name, file, line, entry := traceInfo(pc)
		if entry != 0 {
			for len(f.pcs) > 0 && FuncForPC(f.pcs[0]) == nil {
				f.pcs = f.pcs[1:]
			}
			return Frame{pc, FuncForPC(entry), name, file, line, entry}, len(f.pcs) > 0
		}
	}
	return Frame{}, false
}
func CallersFrames(callers []uintptr) *Frames { return &Frames{callers} }
func Callers(skip int, pc []uintptr) int {
	if len(pc) == 0 {
		return 0
	}
	return tracePCs(skip, &pc[0], len(pc))
}
func Caller(skip int) (uintptr, string, int, bool) {
	var pc uintptr
	if tracePCs(skip+1, &pc, 1) == 0 {
		return 0, "", 0, false
	}
	pc--
	_, file, line, _ := traceInfo(pc)
	return pc, file, line, true
}
func Stack(buf []byte, all bool) int {
	if len(buf) == 0 {
		return 0
	}
	return traceStack(&buf[0], len(buf), all)
}
func KeepAlive(any)

// The cooperative scheduler always has a single worker. Resetting its
// default parallelism is equivalent to setting that one worker explicitly.
func GOMAXPROCS(int) int    { return 1 }
func SetDefaultGOMAXPROCS() { GOMAXPROCS(NumCPU()) }

// The compiler builds with CGO_ENABLED=0. No C-to-Go callbacks can run.
func NumCgoCall() int64 { return 0 }

var cgoTraceback, cgoContext, cgoSymbolizer unsafe.Pointer

func SetCgoTraceback(version int, traceback, context, symbolizer unsafe.Pointer) {
	if version != 0 {
		panic("unsupported version")
	}
	if cgoTraceback != nil && cgoTraceback != traceback || cgoContext != nil && cgoContext != context || cgoSymbolizer != nil && cgoSymbolizer != symbolizer {
		panic("call SetCgoTraceback only once")
	}
	cgoTraceback, cgoContext, cgoSymbolizer = traceback, context, symbolizer
}
func NumCPU() int { return 1 }
func GC()
func Version() string { return "go1.27.4" }

// errorString is a failure that the language itself reports.
type errorString string

func (e errorString) RuntimeError() {}
func (e errorString) Error() string { return string(e) }

// A nil panic must remain distinguishable from a call to recover outside
// of a panic. A typed nil pointer already has a dynamic type of its own.
type PanicNilError struct{ _ [0]*PanicNilError }

func (*PanicNilError) Error() string { return "runtime error: panic called with nil argument" }
func (*PanicNilError) RuntimeError() {}

// The assertion site formats its diagnostic from the two type descriptors.
// The C runtime allocates this single-string payload for the pointer receiver.
type TypeAssertionError struct{ message string }

func (e *TypeAssertionError) Error() string { return e.message }
func (*TypeAssertionError) RuntimeError()   {}

// Goexit runs the calling goroutine's deferred calls and ends that goroutine.
func Goexit()
func Gosched()
func NumGoroutine() int

func GOROOT() string
func Breakpoint()
func LockOSThread()   {}
func UnlockOSThread() {}
func (f *Func) FileLine(pc uintptr) (string, int) {
	_, file, line, entry := traceInfo(pc)
	if f == nil || entry != f.entry {
		return "", 0
	}
	return file, line
}
func (f *Func) Entry() uintptr { return f.entry }

type MemStats struct {
	Alloc, TotalAlloc, Sys, Lookups, Mallocs, Frees                    uint64
	HeapAlloc, HeapSys, HeapIdle, HeapInuse, HeapReleased, HeapObjects uint64
	StackInuse, StackSys, NextGC, LastGC, PauseTotalNs                 uint64
	NumGC, NumForcedGC                                                 uint32
}

// heap gives a number about the heap: 0 the bytes in use after the last
// collection and allocated since, 1 all bytes ever allocated, 2 the size of the
// heap, 3 the size that starts the next collection, 4 the total collection count,
// 5 the number of completed explicit collections.
func heap(which int) uint64

func ReadMemStats(m *MemStats) {
	used, size := heap(0), heap(2)
	*m = MemStats{Alloc: used, HeapAlloc: used, HeapInuse: used, TotalAlloc: heap(1), Sys: size, HeapSys: size,
		HeapIdle: size - min(size, used), NextGC: heap(3), NumGC: uint32(heap(4)), NumForcedGC: uint32(heap(5))}
}
