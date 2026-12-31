package main

import "fmt"

type counter int

func (counter) Count() int { return 1 }

func trap(f func()) { defer func() { fmt.Println(recover()) }(); f() }

//go:noinline
func invoke(c interface{ Count() int }) { c.Count() }

func filled() (int, any, int, int) {
	var n int
	next := func() int { n++; return n }
	return n, (n), next(), next()
}

func main() {
	type octet uint8
	var table [256]int
	var small [255]int
	var nilTable *[256]int
	last, negative := octet(255), -1
	table[last], table[negative&15] = 42, 7
	fmt.Println((&table)[last], table[15&negative])
	trap(func() { _ = small[last] })
	trap(func() { _ = table[:10][last] })
	trap(func() { _ = nilTable[last] })
	trap(func() { _ = table[negative&-1] })
	trap(func() { _ = table[negative&256] })

	fmt.Println(filled())
	var p *counter
	var c interface{ Count() int } = p
	trap(func() { invoke(c) })
	var m map[[1]any]bool
	k := [1]any{[]byte{1}}
	trap(func() { _ = m[k] })
	m = make(map[[1]any]bool)
	trap(func() { _, _ = m[k] })
	trap(func() { delete(m, k) })
	a := []byte("abcdefghijk")
	*(*[8]byte)(a[2:]) = *(*[8]byte)(a[:])
	fmt.Println(string(a))
	if n := 1; n == 0 {
		panic(n)
	} else if n := n + 1; n == 1 {
		panic(n)
	} else if false {
		panic(n)
	} else if n == 2 {
		fmt.Println(n)
	} else {
		panic(n)
	}
}
