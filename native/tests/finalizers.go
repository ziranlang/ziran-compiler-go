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

type wrapper struct{ child *resource }

// A direct call may leave a copy of a boxed argument on the interpreter's
// dispatch stack. Only the selected address remains live across collection.
var emptyWrapper wrapper

//go:noinline
func observe(w *wrapper) { runtime.KeepAlive(w) }

//go:noinline
func selectAddress(w wrapper, keep bool, done chan bool) {
	selected := &emptyWrapper
	if keep {
		selected = &w
	}
	observe(selected)
	for i := 0; i < 100; i++ {
		runtime.GC()
		select {
		case <-done:
			if keep {
				panic("selected argument finalized")
			}
			return
		default:
		}
		if keep {
			if selected.child.values[0] != 73 {
				panic("lost selected argument")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	panic("discarded argument retained")
}

func boxedArgument(keep bool) {
	done := make(chan bool, 1)
	w := wrapper{new(resource)}
	w.child.values[0] = 73
	runtime.SetFinalizer(w.child, func(*resource) { done <- true })
	selectAddress(w, keep, done)
}

func useWrapper(w wrapper, n int) {
	runtime.GC()
	w.child.values[0] += n
	w.child = nil
}

func passSlice(s []*resource) ([]*resource, []*resource) {
	runtime.GC()
	return s, s
}

// Direct last uses, indirect calls and a later use of the same variable
// all reach the same body. Only the direct last use owns its caller's slot.
func transfers() {
	w := wrapper{new(resource)}
	useWrapper(w, 1)
	fn := useWrapper
	fn(w, 2)
	values := []*resource{w.child}
	useWrapper(w, 4)
	a, b := passSlice(values[:])
	runtime.GC()
	if a[0] != b[0] || b[0].values[0] != 7 || values[0] != a[0] {
		panic("lost transferred reference")
	}
}

// Tiny pointer-free objects may share a block. Each pointer has its own
// finalizer registration, alignment and contents, even across collections.
func tinyObjects() {
	var a [64]*byte
	var b [64]*uint16
	var c [64]*uint32
	for i := range a {
		a[i], b[i], c[i] = new(byte), new(uint16), new(uint32)
		if uintptr(unsafe.Pointer(b[i]))%2 != 0 || uintptr(unsafe.Pointer(c[i]))%4 != 0 {
			panic("unaligned small allocation")
		}
		*a[i], *b[i], *c[i] = byte(i+1), uint16(i+300), uint32(i+90000)
		runtime.SetFinalizer(c[i], func(*uint32) { panic("live tiny object finalized") })
	}
	runtime.GC()
	for i := range a {
		if *a[i] != byte(i+1) || *b[i] != uint16(i+300) || *c[i] != uint32(i+90000) {
			panic("overlapping small allocations")
		}
		runtime.SetFinalizer(c[i], nil)
	}
}

// Result padding is private to the caller. Clearing the temporary must
// leave both a nested argument and the assigned pointer live across GC.
func padded() (wrapper, bool) {
	p := &resource{}
	p.values[0] = 37
	runtime.SetFinalizer(p, func(x *resource) { x.values[0] = 0 })
	return wrapper{p}, true
}

func forward(ok bool, p *resource) (bool, *resource, byte) {
	runtime.GC()
	return ok, p, 5
}

func checkPadded(w wrapper, valid bool) {
	ok, p, tag := forward(valid, w.child)
	runtime.GC()
	if !ok || p.values[0]+int(tag) != 42 {
		panic("lost padded result")
	}
	runtime.SetFinalizer(p, nil)
}

type result struct {
	item  wrapper
	valid bool
}

func paddedStruct() result {
	w, ok := padded()
	return result{w, ok}
}

func main() {
	checkPadded(padded())
	r := paddedStruct()
	runtime.GC()
	checkPadded(r.item, r.valid)
	original := paddedStruct()
	copied := original
	original = result{}
	runtime.GC()
	checkPadded(copied.item, copied.valid)
	runtime.GC()
	boxedArgument(true)
	boxedArgument(false)
	tinyObjects()
	transfers()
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
