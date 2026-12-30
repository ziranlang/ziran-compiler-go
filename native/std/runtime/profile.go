package runtime

// MemProfileRate is the mean byte interval between samples. A rate of one
// records every heap block. Zero disables new samples.
var MemProfileRate = 512 * 1024

// MemProfileRecord is the cumulative allocation history of one block size
// and call stack. The native reader in profile.h mirrors this layout.
type MemProfileRecord struct {
	AllocBytes, FreeBytes     int64
	AllocObjects, FreeObjects int64
	Stack0                    [32]uintptr
}

func (r *MemProfileRecord) InUseBytes() int64   { return r.AllocBytes - r.FreeBytes }
func (r *MemProfileRecord) InUseObjects() int64 { return r.AllocObjects - r.FreeObjects }
func (r *MemProfileRecord) Stack() []uintptr    { return trimStack(r.Stack0[:]) }

func trimStack(stack []uintptr) []uintptr {
	for i, pc := range stack {
		if pc == 0 {
			return stack[:i]
		}
	}
	return stack
}

func readProfile(first *MemProfileRecord, room int, all bool) int

// MemProfile reports how many records are needed, copying them only if p
// has room for all of them. inuseZero includes sites with no live blocks.
func MemProfile(p []MemProfileRecord, inuseZero bool) (n int, ok bool) {
	var first *MemProfileRecord
	if len(p) > 0 {
		first = &p[0]
	}
	n = readProfile(first, len(p), inuseZero)
	return n, n <= len(p)
}

// StackRecord contains the portable return PCs of a single goroutine.
type StackRecord struct{ Stack0 [32]uintptr }

func (r *StackRecord) Stack() []uintptr { return trimStack(r.Stack0[:]) }
func traceGoroutines(p *StackRecord, room int) int

// GoroutineProfile takes one snapshot of the cooperative scheduler.
func GoroutineProfile(p []StackRecord) (n int, ok bool) {
	var first *StackRecord
	if len(p) > 0 {
		first = &p[0]
	}
	n = traceGoroutines(first, len(p))
	return n, n <= len(p)
}

// BlockProfileRecord accumulates sampled wait time by stack. The scheduler
// measures cycles with its nanosecond monotonic clock.
type BlockProfileRecord struct {
	Count, Cycles int64
	StackRecord
}

func SetBlockProfileRate(rate int)
func SetMutexProfileFraction(rate int) int
func readContention(p *BlockProfileRecord, room int, mutex bool) int

func contentionProfile(p []BlockProfileRecord, mutex bool) (int, bool) {
	var first *BlockProfileRecord
	if len(p) != 0 {
		first = &p[0]
	}
	n := readContention(first, len(p), mutex)
	return n, n <= len(p)
}

func BlockProfile(p []BlockProfileRecord) (int, bool) { return contentionProfile(p, false) }
func MutexProfile(p []BlockProfileRecord) (int, bool) { return contentionProfile(p, true) }

// CPUProfile was removed from Go. Its exported entry still panics for callers
// of the old API. runtime/pprof owns the streaming interface.
func CPUProfile() []byte { panic("CPUProfile no longer available") }

// SetCPUProfileRate starts sampling the scheduler thread, or stops it at zero.
func SetCPUProfileRate(hz int)

// The portable scheduler has one initial thread, created before any Go frame.
func ThreadCreateProfile(p []StackRecord) (int, bool) {
	if len(p) == 0 {
		return 1, false
	}
	p[0] = StackRecord{}
	return 1, true
}
