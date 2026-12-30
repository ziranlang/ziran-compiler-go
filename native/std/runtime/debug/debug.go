package debug

import "runtime"

type Module struct {
	Path, Version, Sum string
	Replace            *Module
}
type BuildSetting struct{ Key, Value string }
type BuildInfo struct {
	GoVersion, Path string
	Main            Module
	Deps            []*Module
	Settings        []BuildSetting
}

func ReadBuildInfo() (*BuildInfo, bool) { return nil, false }

// SetGCPercent sets how much the heap may grow before the next collection.
func SetGCPercent(percent int) int
func SetMemoryLimit(int64) int64 { return 1<<63 - 1 }
func SetMaxStack(int) int        { return 1 << 30 }
func FreeOSMemory()              { runtime.GC() }
func Stack() []byte {
	for size := 1024; ; size *= 2 {
		buf := make([]byte, size)
		if n := runtime.Stack(buf, false); n < len(buf) {
			return buf[:n]
		}
	}
}
func PrintStack() { print(string(Stack())) }

// SetPanicOnFault controls whether unexpected memory faults cause a panic
// in this goroutine. It returns the previous setting.
func SetPanicOnFault(enabled bool) bool

// SetTraceback selects the stack detail printed for an unrecovered panic.
// The initial GOTRACEBACK setting is a lower bound.
func SetTraceback(level string)
