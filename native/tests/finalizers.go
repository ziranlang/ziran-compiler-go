package main

import (
	"runtime"
	"time"
	"unsafe"
)

type resource struct{ values [8]int }

var events = make(chan int, 8)

func cleanup(n int) { events <- n }

func install(ready chan struct{}) {
	p := new(resource)
	p.values[1] = 42
	runtime.SetFinalizer(p, func(*resource) { panic("removed finalizer") })
	runtime.SetFinalizer(p, nil)
	runtime.SetFinalizer(p, func(x any) int {
		events <- x.(*resource).values[1]
		return 7
	})
	stopped := runtime.AddCleanup(p, cleanup, 12)
	runtime.AddCleanup(p, cleanup, 84)
	stopped.Stop()
	stopped.Stop()
	runtime.GC()
	select {
	case <-events:
		panic("live object finalized")
	default:
	}
	runtime.KeepAlive(p)
	close(ready)
}

// Releasing stale stack copies must leave borrowed storage and captures intact.
func aliases() (result *resource) {
	var slots [2]*resource
	slots[1] = &resource{}
	view := slots[:]
	ptr := &view[1]
	get := func() *resource { return *ptr }
	defer func() { result.values[0] += 2 }()
	for i := range 3 {
		if i != 0 && get().values[0] != i {
			panic("lost borrowed value")
		}
		get().values[0]++
		runtime.GC()
	}
	return get()
}

func address() unsafe.Pointer {
	p := new(resource)
	p.values[0] = 42
	runtime.SetFinalizer(p, func(p *resource) { p.values[0] = 0 })
	return unsafe.Pointer(p)
}

//go:uintptrescapes
func checkAddresses(done chan bool, args ...uintptr) {
	runtime.GC()
	runtime.GC()
	for _, arg := range args {
		if (*resource)(unsafe.Pointer(arg)).values[0] != 42 {
			panic("lost variadic argument")
		}
	}
	done <- true
}

func main() {
	done := make(chan bool)
	go checkAddresses(done, uintptr(address()), uintptr(address()))
	<-done
	if aliases().values[0] != 5 {
		panic("lost named result")
	}
	var empty runtime.Cleanup
	empty.Stop()
	ready := make(chan struct{})
	go install(ready)
	<-ready
	for _, want := range []int{42, 84} {
		for tries := 0; ; tries++ {
			runtime.GC()
			select {
			case got := <-events:
				if got != want {
					panic("out of order or canceled callback")
				}
				println(got)
			default:
				if tries >= 100 {
					panic("missing callback")
				}
				time.Sleep(time.Millisecond)
				continue
			}
			break
		}
	}
}
