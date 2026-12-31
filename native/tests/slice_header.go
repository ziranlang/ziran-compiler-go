package main

import "fmt"

func main() {
	src := []byte("abcdef")[:6:6]
	x := src[1:4:5]
	y, z := src[:2], src[2:]
	src[1] = '!'
	fmt.Println(string(x), cap(x), string(y), string(z))
	a, b := x[1:], x[:1]
	a, b = b[:], a[:]
	fmt.Println(string(a), string(b))
	text := "abcdef"
	head, tail := text[:3], text[3:]
	text = ""
	fmt.Println(head, tail)
	n := 0
	makeSlice := func() []byte { n++; return src }
	t := makeSlice()[1:4]
	fmt.Println(n, string(t))
	var empty []int
	view := empty[:0:0]
	fmt.Println(view == nil)
}
