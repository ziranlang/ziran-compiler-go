package main

import "fmt"

type counters struct{ bins [256]uint32 }

func (c *counters) count(input []byte) {
	for _, v := range input {
		c.bins[v]++
	}
}
func checkNil(n int) {
	defer func() { fmt.Println(n, recover() != nil) }()
	var c *counters
	c.count(make([]byte, n))
}
func main() {
	for _, n := range []int{0, 1, 7, 8, 9, 15, 16, 17, 255, 256, 1025} {
		checkNil(n)
		var c counters
		c.bins[255] = ^uint32(0)
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i*17 + 255)
		}
		c.count(b)
		fmt.Println(c.bins[255], c.bins[16], c.bins[0])
	}
	var a [256]byte
	for i := range a {
		a[i] = byte(i + 1)
	}
	for _, v := range a[:] {
		a[v]++
	}
	fmt.Println(a)
	var short [255]uint32
	defer func() { fmt.Println(recover()) }()
	for _, v := range []byte{0, 1, 2, 3, 255, 4, 5, 6, 7} {
		short[v]++
	}
}
