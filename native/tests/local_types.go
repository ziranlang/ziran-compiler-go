package main

import (
	"fmt"
	"reflect"
)

type Box[T any] struct{ V T }

func outer[A any](a A) reflect.Type {
	type Item[B any] struct {
		X    A
		Y    B
		Next *Item[B]
	}
	type Alias = Item[int]
	v := Item[int]{X: a, Y: 17}
	v.Next = &v
	t := reflect.TypeOf(v)
	fmt.Println(t, t.Name(), t == reflect.TypeFor[Alias](), t.Field(2).Type.Elem() == t, v.Next.Y, reflect.TypeOf(Box[Alias]{}))
	return t
}
func main() {
	type ID int
	a, b := outer(1), outer(ID(1))
	fmt.Println(a == b, a == outer(3))
}
