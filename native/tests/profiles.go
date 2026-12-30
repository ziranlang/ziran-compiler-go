package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"runtime"
	"runtime/pprof"
	"strings"
)

func waiting(ready, finish chan struct{}) {
	close(ready)
	<-finish
}

func main() {
	runtime.MemProfileRate = 1
	ready, finish := make(chan struct{}), make(chan struct{})
	pprof.Do(context.Background(), pprof.Labels("worker", "sample"), func(context.Context) {
		go waiting(ready, finish)
	})
	<-ready
	defer close(finish)
	runtime.GC()
	var short [1]runtime.StackRecord
	short[0].Stack0[0] = 999
	if n, ok := runtime.GoroutineProfile(short[:]); ok || n < 2 || short[0].Stack0[0] != 999 {
		panic("short goroutine profile")
	}
	stacks := make([]runtime.StackRecord, runtime.NumGoroutine()+16)
	n, ok := runtime.GoroutineProfile(stacks)
	if !ok || n < 2 {
		panic("empty goroutine profile")
	}
	found := false
	for i := range stacks[:n] {
		frames := runtime.CallersFrames(stacks[i].Stack())
		for {
			f, more := frames.Next()
			if f.Function == "main.waiting" {
				found = true
			}
			if !more {
				break
			}
		}
	}
	if !found {
		panic("missing parked goroutine")
	}
	var out bytes.Buffer
	profile := pprof.Lookup("goroutine")
	if profile == nil || profile.Count() < 2 || profile.Name() != "goroutine" || pprof.Lookup("unknown") != nil {
		panic("profile lookup")
	}
	for _, debug := range []int{1, 2} {
		out.Reset()
		if err := profile.WriteTo(&out, debug); err != nil || !strings.Contains(out.String(), "main.waiting") || debug == 1 && !strings.Contains(out.String(), `"worker":"sample"`) {
			panic("missing goroutine stack or label")
		}
	}
	custom := pprof.NewProfile("held")
	custom.Add(ready, 0)
	custom.Add(finish, 10000)
	if custom.Count() != 2 {
		panic("missing custom event")
	}
	out.Reset()
	if err := pprof.Lookup("heap").WriteTo(&out, 1); err != nil || !strings.Contains(out.String(), "heap profile:") {
		panic("missing heap profile")
	}
	for _, name := range []string{"goroutine", "threadcreate", "heap", "allocs", "held"} {
		out.Reset()
		if err := pprof.Lookup(name).WriteTo(&out, 0); err != nil {
			panic(err)
		}
		r, err := gzip.NewReader(&out)
		if err != nil {
			panic(err)
		}
		data, err := io.ReadAll(r)
		if err != nil || len(data) == 0 {
			panic("invalid profile")
		}
		if err := r.Close(); err != nil {
			panic(err)
		}
	}
	custom.Remove(ready)
	custom.Remove(finish)
	if custom.Count() != 0 {
		panic("resource still held")
	}
}
