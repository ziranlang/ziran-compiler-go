package main

import (
	"fmt"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
)

//go:noinline
func inspect() {
	pc, file, line, ok := runtime.Caller(0)
	fn := runtime.FuncForPC(pc)
	path, n := fn.FileLine(pc)
	fmt.Println(ok, fn.Name(), fn.Entry() == reflect.ValueOf(inspect).Pointer(), strings.HasSuffix(file, "stack_frames.go"), path == file, line == n)
	var pcs [2]uintptr
	count := runtime.Callers(1, pcs[:])
	walk := runtime.CallersFrames(pcs[:count])
	a, more := walk.Next()
	b, last := walk.Next()
	end, _ := walk.Next()
	fmt.Println(fn == runtime.FuncForPC(fn.Entry()), fn == a.Func)
	fmt.Println(count, a.Function, a.Entry == fn.Entry(), more, b.Function, last, end.Function == "")
	fmt.Println(runtime.Callers(0, nil), runtime.FuncForPC(0) == nil, runtime.Stack(nil, true))
}

//go:noinline
func fail() { panic("test") }
func catch() {
	defer func() {
		recover()
		runtime.Gosched()
		fmt.Println(strings.Contains(string(debug.Stack()), "main.fail("))
	}()
	fail()
}

//go:noinline
func worker(ready, stop, done chan struct{}) {
	defer close(done)
	close(ready)
	<-stop
	runtime.Goexit()
}

//go:noinline
func callLine(arg int) int {
	_, _, line, _ := runtime.Caller(1)
	fmt.Println(arg, line)
	return line
}

func main() {
	// A nested argument updates the caller PC before the outer call.
	callLine(
		callLine(0),
	)
	inspect()
	ready, stop, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go worker(ready, stop, done)
	<-ready
	catch()
	runtime.GC()
	buf := make([]byte, 65536)
	n := runtime.Stack(buf, true)
	fmt.Println(strings.Contains(string(buf[:n]), "main.worker("), strings.Contains(string(buf[:n]), "main.fail("))
	n = runtime.Stack(buf, false)
	fmt.Println(strings.Contains(string(buf[:n]), "main.worker("), strings.Contains(string(buf[:n]), "main.main("), runtime.Stack(buf[:5], false))
	close(stop)
	<-done
}
