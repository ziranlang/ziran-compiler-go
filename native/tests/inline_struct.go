package main

import "fmt"

type sample struct {
	value uint16
	width byte
}
type acc struct {
	word uint64
	used uint
}

func combine(a, b, c, d sample) (uint64, uint) {
	n := uint(a.width)
	m := n + uint(b.width)
	k := m + uint(c.width)
	bits := uint64(a.value) | uint64(b.value)<<(n&63) | uint64(c.value)<<(m&63) | uint64(d.value)<<(k&63)
	return bits, k + uint(d.width)
}
func (x acc) push(value uint64, n uint) acc {
	x.word |= value << (x.used & 63)
	x.used += n
	return x
}
func (x sample) bump(y byte) sample    { x.width += y; return x }
func (x *sample) mutate()              { x.width++ }
func divide(x sample, n uint16) uint16 { return x.value / n }
func main() {
	calls := 0
	next := func() sample { calls++; return sample{uint16(calls * 3), byte(17 * calls)} }
	x := acc{3, 6}
	y := x.push(combine(next(), next(), next(), next()))
	fmt.Println(x, y, calls)
	s := sample{7, 255}
	p := &s
	fmt.Println(p.bump(3), s)
	p.mutate()
	fmt.Println(s, divide(s, 2))
	defer func() { fmt.Println(recover() != nil) }()
	fmt.Println(divide(s, 0))
}
