package main

import "runtime"

var kept [64]*[2048]byte
var other *[8192]byte

//go:noinline
func allocate() {
	for i := range kept {
		kept[i] = new([2048]byte)
	}
}

//go:noinline
func another() { other = new([8192]byte) }

func main() {
	rate := &runtime.MemProfileRate
	*rate = 1
	allocate()
	for i := 1; i < len(kept); i++ {
		kept[i] = nil
	}
	another()
	for i := 0; i < 3; i++ {
		runtime.GC()
	}
	var short [1]runtime.MemProfileRecord
	short[0].AllocBytes = -1
	n, ok := runtime.MemProfile(short[:], true)
	if n < 2 || ok || short[0].AllocBytes != -1 {
		panic("partial profile")
	}
	for _, all := range []bool{true, false} {
		p := make([]runtime.MemProfileRecord, n+100)
		nn, ok := runtime.MemProfile(p, all)
		if !ok {
			panic("missing profile")
		}
		found, second := false, false
		for i := range p[:nn] {
			r := &p[i]
			if !all && r.InUseObjects() == 0 {
				panic("released site")
			}
			frames := runtime.CallersFrames(r.Stack())
			for more := true; more; {
				frame, next := frames.Next()
				more = next
				switch frame.Function {
				case "main.another":
					second = r.InUseBytes() == 8192
				case "main.allocate":
					if r.AllocObjects != 64 || r.AllocBytes != 64*2048 || r.InUseObjects() < 1 || r.FreeObjects < 1 || r.InUseBytes() != r.InUseObjects()*2048 || frame.Line <= 0 {
						panic("bad allocation or free counts")
					}
					found = true
				}
			}
		}
		if !found || !second {
			panic("lost allocation site")
		}
	}
	runtime.KeepAlive(kept)
}
