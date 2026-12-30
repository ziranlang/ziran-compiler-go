package main

import (
	"bytes"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"
)

func wait(m *sync.Mutex, started, done chan struct{}) {
	close(started)
	m.Lock()
	m.Unlock()
	close(done)
}

//go:noinline
func release(m *sync.Mutex) { m.Unlock() }

func main() {
	runtime.GOMAXPROCS(1)
	runtime.SetBlockProfileRate(1)
	old := runtime.SetMutexProfileFraction(1)
	if runtime.SetMutexProfileFraction(-1) != 1 {
		panic("fraction")
	}
	var m sync.Mutex
	m.Lock()
	started, done := make(chan struct{}), make(chan struct{})
	go wait(&m, started, done)
	<-started
	time.Sleep(time.Millisecond)
	release(&m)
	<-done
	runtime.SetBlockProfileRate(0)
	if runtime.SetMutexProfileFraction(old) != 1 {
		panic("restore")
	}
	for _, name := range []string{"block", "mutex"} {
		read := runtime.BlockProfile
		fn := "main.wait"
		if name == "mutex" {
			read = runtime.MutexProfile
			fn = "main.release"
		}
		n, ok := read(nil)
		if ok || n == 0 {
			panic(name + " missing")
		}
		records := make([]runtime.BlockProfileRecord, n+10)
		n, ok = read(records)
		if !ok || n == 0 {
			panic(name + " read")
		}
		found := false
		for i := range records[:n] {
			r := &records[i]
			if r.Count < 1 || r.Cycles < 1 {
				panic("empty record")
			}
			frames := runtime.CallersFrames(r.Stack())
			for {
				f, more := frames.Next()
				if f.Function == fn {
					found = true
				}
				if !more {
					break
				}
			}
		}
		if !found {
			panic(name + " wrong stack")
		}
		p := pprof.Lookup(name)
		var out bytes.Buffer
		if p == nil || p.Count() == 0 || p.WriteTo(&out, 1) != nil || !bytes.Contains(out.Bytes(), []byte(fn)) {
			panic(name + " text")
		}
		out.Reset()
		if p.WriteTo(&out, 0) != nil || !bytes.HasPrefix(out.Bytes(), []byte{31, 139}) {
			panic(name + " gzip")
		}
	}
}
