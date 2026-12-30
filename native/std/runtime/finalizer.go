package runtime

import (
	"internal/reflectlite"
	"unsafe"
)

// Registrations are kept outside the Go heap. Only the callback and its
// captures are roots until the collector queues a finalizer.
func watch(obj, fn any, cleanup bool, worker func()) uint64
func unwatch(id uint64)
func nextCallback(obj, fn *any) bool

// Return at the end of each batch. A permanently parked worker could
// retain the last finalized object through dead stack slots.
func runCallbacks() {
	var obj, fn any
	for nextCallback(&obj, &fn) {
		if obj == nil {
			go fn.(func())()
		} else {
			reflectlite.ValueOf(fn).Call([]reflectlite.Value{reflectlite.ValueOf(obj)})
		}
	}
}

func SetFinalizer(obj, finalizer any) {
	t := reflectlite.TypeOf(obj)
	if t == nil || t.Kind() != reflectlite.Pointer {
		panic("runtime.SetFinalizer: first argument is not a pointer")
	}
	if finalizer != nil {
		f := reflectlite.TypeOf(finalizer)
		if f.Kind() != reflectlite.Func || f.IsVariadic() || f.NumIn() != 1 || !t.AssignableTo(f.In(0)) {
			panic("runtime.SetFinalizer: incompatible finalizer")
		}
	}
	watch(obj, finalizer, false, runCallbacks)
}

// The handle cannot contain the target pointer, since even an integer
// containing its address could keep it alive in a conservative collector.
type Cleanup struct{ id uint64 }

func (c Cleanup) Stop() { unwatch(c.id) }

func AddCleanup[T, S any](p *T, f func(S), arg S) Cleanup {
	if p == nil {
		panic("runtime.AddCleanup: ptr is nil")
	}
	v := reflectlite.ValueOf(arg)
	if (v.Kind() == reflectlite.Pointer || v.Kind() == reflectlite.UnsafePointer) && v.UnsafePointer() == unsafe.Pointer(p) {
		panic("runtime.AddCleanup: ptr is equal to arg, cleanup will never run")
	}
	return Cleanup{watch(p, func() { f(arg) }, true, runCallbacks)}
}

// Pinner retains references to Go heap objects. The collector never moves
// objects, so a strong reference also keeps the original address stable.
// Sharing the reference list lets unpinning clear every entry at once.
type Pinner struct{ state *pinList }
type pinList struct{ refs []unsafe.Pointer }

func inHeap(ptr unsafe.Pointer) bool

func checkPins(list *pinList) {
	if len(list.refs) != 0 {
		panic(errorString("runtime error: runtime.Pinner: found leaking pinned pointer; forgot to call Unpin()?"))
	}
}

func (p *Pinner) Pin(pointer any) {
	v := reflectlite.ValueOf(pointer)
	if !v.IsValid() {
		panic(errorString("runtime error: runtime.Pinner: argument is nil"))
	}
	if v.Kind() != reflectlite.Pointer && v.Kind() != reflectlite.UnsafePointer {
		panic(errorString("runtime error: runtime.Pinner: argument is not a pointer: " + v.Type().String()))
	}
	ptr := v.UnsafePointer()
	if !inHeap(ptr) {
		return
	}
	if p.state == nil {
		p.state = new(pinList)
		SetFinalizer(p.state, checkPins)
	}
	p.state.refs = append(p.state.refs, ptr)
}

func (p *Pinner) Unpin() {
	if p.state != nil {
		// A conservative scan sees the entire backing array, even past len.
		clear(p.state.refs)
		p.state.refs = p.state.refs[:0]
	}
}
