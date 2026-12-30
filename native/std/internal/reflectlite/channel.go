package reflectlite

import "unsafe"

func newChan(size, capacity int) unsafe.Pointer
func closeChan(c unsafe.Pointer)
func sendChan(c, data unsafe.Pointer, wait bool) bool
func recvChan(c, data unsafe.Pointer, wait bool) int
func lenChan(c unsafe.Pointer) int
func capChan(c unsafe.Pointer) int

func ChanOf(dir ChanDir, elem Type) Type {
	e := elem.common()
	if e.size >= 65536 {
		panic("reflect.ChanOf: element size too large")
	}
	var name string
	var direction int
	switch dir {
	case BothDir:
		name = "chan " + e.name
		if len(e.name) >= 2 && e.name[:2] == "<-" {
			name = "chan (" + e.name + ")"
		}
	case SendDir:
		name = "chan<- " + e.name
		direction = 1
	case RecvDir:
		name = "<-chan " + e.name
		direction = 2
	default:
		panic("reflect.ChanOf: invalid dir")
	}
	return makeType(madeKey{Chan, e, nil, direction}, &rtype{name: name, kind: 15, size: 8, elem: e, length: direction})
}

func MakeChan(t Type, capacity int) Value {
	if t.Kind() != Chan {
		panic("reflect.MakeChan of non-chan type")
	}
	if capacity < 0 {
		panic("reflect.MakeChan: negative buffer size")
	}
	if t.ChanDir() != BothDir {
		panic("reflect.MakeChan: unidirectional channel type")
	}
	v := Zero(t)
	*(*unsafe.Pointer)(v.p) = newChan(v.t.elem.size, capacity)
	return v
}

func (v Value) channel(op string) unsafe.Pointer {
	if v.Kind() != Chan {
		v.wrong(op)
	}
	if !v.CanInterface() {
		panic("reflect: reflect.Value." + op + " using value obtained using unexported field")
	}
	return v.word()
}

func (v Value) Close() {
	c := v.channel("Close")
	if v.t.ChanDir() == RecvDir {
		panic("reflect: close of receive-only channel")
	}
	closeChan(c)
}

func (v Value) Recv() (Value, bool)    { return v.receive("Recv", true) }
func (v Value) TryRecv() (Value, bool) { return v.receive("TryRecv", false) }
func (v Value) receive(op string, wait bool) (Value, bool) {
	c := v.channel(op)
	if v.t.ChanDir() == SendDir {
		panic("reflect: recv on send-only channel")
	}
	x := Zero(v.t.elem)
	result := recvChan(c, x.p, wait)
	if result < 0 {
		return Value{}, false
	}
	return x, result != 0
}

func (v Value) Send(x Value)         { v.send("Send", x, true) }
func (v Value) TrySend(x Value) bool { return v.send("TrySend", x, false) }
func (v Value) send(op string, x Value, wait bool) bool {
	c := v.channel(op)
	if v.t.ChanDir() == RecvDir {
		panic("reflect: send on recv-only channel")
	}
	if !x.CanInterface() {
		panic("reflect: reflect.Value." + op + " using value obtained using unexported field")
	}
	return sendChan(c, x.assigned(v.t.elem, op).keyData(), wait)
}
