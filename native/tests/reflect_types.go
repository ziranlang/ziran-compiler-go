package main

import (
	"fmt"
	"reflect"
	"runtime"
)

func reject(f func()) { defer func() { fmt.Println(recover() != nil) }(); f() }
func main() {
	i := reflect.TypeOf(1)
	b := reflect.TypeOf(byte(1))
	a := reflect.ArrayOf(3, i)
	fmt.Println(a == reflect.TypeFor[[3]int](), reflect.SliceOf(i) == reflect.TypeOf([]int{}), reflect.MapOf(i, b) == reflect.TypeOf(map[int]byte{}))
	v := reflect.New(a).Elem()
	v.Index(1).SetInt(32)
	fmt.Println(v.Interface().([3]int))
	fields := []reflect.StructField{{Name: "X", Type: b}, {Name: "Y", Type: a, Tag: `json:"why"`}, {Name: "Z", Type: reflect.ArrayOf(0, i)}}
	t := reflect.StructOf(fields)
	fmt.Println(t.String(), t.Size(), t.Align(), t.Field(1).Offset, t.Field(2).Offset, t == reflect.TypeFor[struct {
		X byte
		Y [3]int `json:"why"`
		Z [0]int
	}]())
	fields[1].Tag = `json:"other"`
	u := reflect.StructOf(fields)
	fmt.Println(t == u, t.AssignableTo(u), t.ConvertibleTo(u), u == reflect.StructOf(fields))
	fields[1].Name = "Changed"
	x := reflect.New(u).Elem()
	x.Field(1).Index(2).SetInt(5)
	runtime.GC()
	fmt.Println(x.Field(1).Interface(), u.Field(1).Name)
	fmt.Println(reflect.StructOf(nil) == reflect.TypeOf(struct{}{}))
	reject(func() { reflect.StructOf([]reflect.StructField{{Name: "a", Type: i}}) })
	reject(func() { reflect.StructOf([]reflect.StructField{{Name: "X", Type: i}, {Name: "X", Type: i}}) })
	reject(func() { reflect.ArrayOf(-1, i) })
	reject(func() { reflect.MapOf(reflect.SliceOf(i), b) })
}
