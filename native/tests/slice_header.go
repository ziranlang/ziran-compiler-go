package main

import "fmt"

func window(s string, lo, hi int64) string {
	return s[lo:hi]
}

func capped(b []byte, lo, hi, end int) []byte {
	return b[lo:hi:end]
}

func main() {
	for lo := 0; lo <= 6; lo++ {
		for hi := lo; hi <= 6; hi++ {
			v := capped([]byte("abcdef"), lo, hi, 6)
			fmt.Println(window("abcdef", int64(lo), int64(hi)), string(v), cap(v))
		}
	}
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
