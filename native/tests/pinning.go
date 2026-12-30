package main

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"
)

type block [4096]byte

var finalized = make(chan byte, 1)

// Let the allocating goroutine exit so neither its stack nor a caller's
// argument slots can be responsible for keeping the object alive.
func install(a, b *runtime.Pinner, ready chan struct{}) {
	data := new(block)
	data[100] = 42
	runtime.SetFinalizer(data, func(p *block) { finalized <- p[100] })
	a.Pin(data)
	a.Pin(data)
	b.Pin(unsafe.Pointer(&data[100]))
	close(ready)
}
func checkLive() {
	for range 3 {
		runtime.GC()
		runtime.Gosched()
	}
	select {
	case <-finalized:
		panic("pinned block finalized")
	default:
	}
}
func invalid(v any) {
	defer func() { e := recover(); _, ok := e.(runtime.Error); fmt.Println(ok, e) }()
	var p runtime.Pinner
	p.Pin(v)
}
func main() {
	var a, b runtime.Pinner
	a.Unpin()
	a.Pin((*block)(nil))
	a.Unpin()
	invalid(nil)
	invalid(12)
	ready := make(chan struct{})
	go install(&a, &b, ready)
	<-ready
	checkLive()
	a.Unpin()
	a.Unpin()
	checkLive()
	b.Unpin()
	for range 100 {
		runtime.GC()
		select {
		case x := <-finalized:
			fmt.Println("released", x)
			return
		default:
			time.Sleep(time.Millisecond)
		}
	}
	panic("pinned block still live after Unpin")
}
