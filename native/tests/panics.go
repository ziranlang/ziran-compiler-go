package main

import (
	"fmt"
	"runtime"
)

func describe(f func()) {
	defer func() {
		err := recover()
		switch e := err.(type) {
		case *runtime.PanicNilError:
			e.RuntimeError()
			fmt.Printf("%T %s\n", e, e.Error())
		case *runtime.TypeAssertionError:
			e.RuntimeError()
			fmt.Printf("%T %s\n", e, e.Error())
		default:
			fmt.Printf("%T %v\n", err, err)
		}
	}()
	f()
}
func main() {
	describe(func() { panic(nil) })
	describe(func() { var i any; _ = i.(int) })
	describe(func() { var i any; _ = i.(fmt.Stringer) })
	describe(func() { var i any = 12; _ = i.(string) })
	describe(func() { var i any = 12; _ = i.(fmt.Stringer) })
	describe(func() { var p *int; panic(p) })
	pc, _, _, ok := runtime.Caller(0)
	f := runtime.FuncForPC(pc)
	fmt.Println(ok, f.Entry() != 0, runtime.FuncForPC(f.Entry()).Name() == f.Name())
	r := runtime.MemProfileRecord{AllocBytes: 96, FreeBytes: 32, AllocObjects: 3, FreeObjects: 1, Stack0: [32]uintptr{1, 3, 5}}
	fmt.Println(r.InUseBytes(), r.InUseObjects(), r.Stack())
}
