package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"runtime"
	"runtime/pprof"
	"time"
)

var sum uint64

//go:noinline
func measuredWork() {
	end := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(end) {
		for i := 0; i < 10000; i++ {
			sum = sum*33 + uint64(i)
		}
	}
}

func main() {
	// Stop before the writer has a chance to run, then reuse the profiler.
	if err := pprof.StartCPUProfile(io.Discard); err != nil {
		panic(err)
	}
	pprof.StopCPUProfile()
	var buf bytes.Buffer
	if err := pprof.StartCPUProfile(&buf); err != nil {
		panic(err)
	}
	if pprof.StartCPUProfile(io.Discard) == nil {
		panic("duplicate CPU profile")
	}
	runtime.Gosched()
	pprof.Do(context.Background(), pprof.Labels("phase", "compute"), func(context.Context) { measuredWork() })
	runtime.GC()
	pprof.StopCPUProfile()
	pprof.StopCPUProfile()
	if _, err := os.Stdout.Write(buf.Bytes()); err != nil {
		panic(err)
	}
}
