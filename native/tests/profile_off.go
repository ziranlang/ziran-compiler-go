package main

import "runtime"

var first *[8192]byte
var kept [128]*[8192]byte

//go:noinline
func allocate() {
	for i := range kept {
		kept[i] = new([8192]byte)
	}
}

func main() {
	// Set the rate once per process, before allocating the measured blocks.
	runtime.GOMAXPROCS(1)
	rate := &runtime.MemProfileRate
	*rate = 0
	// Go records the allocation that refreshes the per-P sampling interval.
	first = new([8192]byte)
	allocate()
	for i := 0; i < 3; i++ {
		runtime.GC()
	}
	n, _ := runtime.MemProfile(nil, true)
	records := make([]runtime.MemProfileRecord, n+100)
	n, ok := runtime.MemProfile(records, true)
	if !ok {
		panic("incomplete profile")
	}
	for i := range records[:n] {
		frames := runtime.CallersFrames(records[i].Stack())
		for more := true; more; {
			frame, next := frames.Next()
			if frame.Function == "main.allocate" {
				panic("sampled while disabled")
			}
			more = next
		}
	}
	runtime.KeepAlive(kept)
}
