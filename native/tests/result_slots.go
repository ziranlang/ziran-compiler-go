package main

import "runtime"

func text(s string) string  { return s }
func bytes(s string) []byte { return []byte(s) }
func address(n int) *int    { return &n }

func main() {
	a := text("left")
	var b = text("right")
	a, b = b, a
	x := bytes(a)
	y := bytes(b)
	x, y = y, x
	p := address(12)
	q := address(34)
	p, q = q, p
	runtime.SetFinalizer(q, func(*int) { panic("early finalizer") })
	runtime.GC()
	println(a, b, string(x), string(y), *p, *q)
	runtime.SetFinalizer(q, nil)
	var boxed any = text(a)
	z := bytes(text(boxed.(string)))
	alias := &z
	z = bytes(b)
	println(string(*alias), boxed.(string))
}
