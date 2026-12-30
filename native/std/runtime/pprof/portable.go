package pprof

import (
	"bufio"
	"fmt"
	"internal/profilerecord"
	"io"
	"runtime"
	"sort"
	"unsafe"
)

// Only register event sources supplied by the portable scheduler and heap.
// Keep the toolchain's registry, custom profiles, and text and proto writers.
func lockProfiles() {
	profiles.mu.Lock()
	if profiles.m == nil {
		profiles.m = map[string]*Profile{
			"goroutine":    goroutineProfile,
			"threadcreate": threadcreateProfile,
			"heap":         heapProfile,
			"allocs":       allocsProfile,
			"block":        blockProfile,
			"mutex":        mutexProfile,
		}
	}
}

// Each source site represents one frame. Its entry PC identifies the declaration.
func runtime_expandFinalInlineFrame(pcs []uintptr) []uintptr { return pcs }
func runtime_FrameSymbolName(f *runtime.Frame) string        { return f.Function }
func runtime_FrameStartLine(f *runtime.Frame) int {
	_, line := f.Func.FileLine(f.Entry)
	return line
}

// Portable PCs index the generated source map, independently of host mappings.
func pcLimit() uint64
func (b *profileBuilder) readMapping() { b.addMapping(2, pcLimit(), 0, "", "") }

func traceGoroutines(records *runtime.StackRecord, labels *unsafe.Pointer, room int) int
func pprof_goroutineProfileWithLabels(p []profilerecord.StackRecord, labels []unsafe.Pointer) (int, bool) {
	var first *runtime.StackRecord
	var label *unsafe.Pointer
	var records []runtime.StackRecord
	if len(p) > 0 {
		records = make([]runtime.StackRecord, len(p))
		first = &records[0]
		if len(labels) >= len(p) {
			label = &labels[0]
		}
	}
	n := traceGoroutines(first, label, len(p))
	if n > len(p) {
		return n, false
	}
	for i := range p[:n] {
		p[i].Stack = records[i].Stack()
	}
	return n, true
}

// Portable MemStats only exposes a subset of the host allocator's counters.
func writeHeapInternal(w io.Writer, debug int, defaultSampleType string) error {
	var stats runtime.MemStats
	if debug != 0 {
		runtime.ReadMemStats(&stats)
	}
	n, _ := runtime.MemProfile(nil, true)
	var records []runtime.MemProfileRecord
	for {
		records = make([]runtime.MemProfileRecord, n+50)
		var ok bool
		n, ok = runtime.MemProfile(records, true)
		if ok {
			records = records[:n]
			break
		}
	}
	if debug == 0 {
		p := make([]profilerecord.MemProfileRecord, n)
		for i := range records {
			r := &records[i]
			p[i] = profilerecord.MemProfileRecord{AllocObjects: r.AllocObjects, FreeObjects: r.FreeObjects, ObjectSize: r.AllocBytes / r.AllocObjects, Stack: r.Stack()}
		}
		return writeHeapProto(w, p, int64(runtime.MemProfileRate), defaultSampleType)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].InUseBytes() < records[j].InUseBytes() })
	var total runtime.MemProfileRecord
	for i := range records {
		r := &records[i]
		total.AllocBytes += r.AllocBytes
		total.FreeBytes += r.FreeBytes
		total.AllocObjects += r.AllocObjects
		total.FreeObjects += r.FreeObjects
	}
	out := bufio.NewWriter(w)
	fmt.Fprintf(out, "heap profile: %d: %d [%d: %d] @ heap/%d\n", total.InUseObjects(), total.InUseBytes(), total.AllocObjects, total.AllocBytes, 2*runtime.MemProfileRate)
	for i := range records {
		r := &records[i]
		fmt.Fprintf(out, "%d: %d [%d: %d] @", r.InUseObjects(), r.InUseBytes(), r.AllocObjects, r.AllocBytes)
		for _, pc := range r.Stack() {
			fmt.Fprintf(out, " %#x", pc)
		}
		fmt.Fprintln(out)
		printStackRecord(out, r.Stack(), false)
	}
	fmt.Fprintf(out, "\n# runtime.MemStats\n# Alloc = %d\n# TotalAlloc = %d\n# Sys = %d\n# NumGC = %d\n", stats.Alloc, stats.TotalAlloc, stats.Sys, stats.NumGC)
	return out.Flush()
}

func pprof_cyclesPerSecond() int64   { return 1e9 }
func pprof_makeProfStack() []uintptr { return make([]uintptr, len(runtime.StackRecord{}.Stack0)) }
func pprof_blockProfileInternal(p []profilerecord.BlockProfileRecord) (int, bool) {
	return contention(p, runtime.BlockProfile)
}
func pprof_mutexProfileInternal(p []profilerecord.BlockProfileRecord) (int, bool) {
	return contention(p, runtime.MutexProfile)
}
func contention(p []profilerecord.BlockProfileRecord, read func([]runtime.BlockProfileRecord) (int, bool)) (int, bool) {
	records := make([]runtime.BlockProfileRecord, len(p))
	n, ok := read(records)
	if ok {
		for i := range records[:n] {
			r := &records[i]
			p[i] = profilerecord.BlockProfileRecord{Count: r.Count, Cycles: r.Cycles, Stack: r.Stack()}
		}
	}
	return n, ok
}

func pprof_threadCreateInternal(p []profilerecord.StackRecord) (int, bool) {
	var records [1]runtime.StackRecord
	n, ok := runtime.ThreadCreateProfile(records[:min(len(p), len(records))])
	if ok {
		p[0].Stack = records[0].Stack()
	}
	return n, ok
}

func readCPU(words **uint64, n *int, labels **unsafe.Pointer, count *int) bool
func readProfile() ([]uint64, []unsafe.Pointer, bool) {
	var words *uint64
	var labels *unsafe.Pointer
	var n, count int
	eof := readCPU(&words, &n, &labels, &count)
	return unsafe.Slice(words, n), unsafe.Slice(labels, count), eof
}
