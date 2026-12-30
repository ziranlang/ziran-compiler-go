package main

import (
	"fmt"
	"reflect"
	"unsafe"
)

type Empty struct{ A [0]uint64 }
type Tail struct {
	B byte
	E Empty
}

var calls int

func next() Empty     { calls++; return Empty{} }
func size[T any](v T) { fmt.Println(unsafe.Sizeof(v), unsafe.Alignof(v), reflect.TypeOf(v).Size()) }
func args(v ...Empty) { fmt.Println(len(v), &v[0] == &v[1]) }
func check(f func())  { defer func() { fmt.Println(recover()) }(); f() }
func main() {
	size([0]uint64{})
	size(Empty{})
	size([10]Empty{})
	size(Tail{})
	s := make([]Empty, 1)
	s = append(s, next(), next())
	s = append(s, s...)
	a := [3]Empty{2: next()}
	a[2], s[1] = next(), next()
	args(next(), next())
	fmt.Println(calls, len(s), cap(s), &s[0] == &s[4:][1], &a[0] == &a[2], copy(s, a[:]))
	clear(s)
	for i, e := range s {
		a[i%3] = e
	}
	var z [0]int
	fmt.Println(z[:] == nil, len(z[:]), &a[:][0] == &a[2])
	check(func() { _ = s[len(s)] })
	check(func() { z[len(s)] = 1 })
	big := make([]Empty, int(^uint(0)>>1))
	check(func() { big = append(big, next()) })
	fmt.Println(calls)
}
