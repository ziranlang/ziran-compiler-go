package main

import (
	"encoding/binary"
	"fmt"
)

func write[I int | uint64](b []byte, i I, v uint64) { binary.LittleEndian.PutUint64(b[i:], v) }
func read[I int | uint64](b []byte, i I) uint64     { return binary.LittleEndian.Uint64(b[i:]) }
func half(b []byte, i int) uint16                   { return binary.LittleEndian.Uint16(b[i:]) }
func other(b []byte, i int) uint16                  { return binary.BigEndian.Uint16(b[i:]) }
func swapped(b []byte, i int, j int) uint32         { return binary.LittleEndian.Uint32(b[j:]) }
func check[I int | uint64](i I, load bool) {
	b := make([]byte, 13, 24)
	defer func() { fmt.Println(i, b, recover()) }()
	if load {
		fmt.Println(read(b, i))
		return
	}
	write(b, i, 0x123456789abcdef0)
	fmt.Println(read(b, i))
}

type writer struct {
	pos  int
	word uint64
	used uint
}

func store[I int | uint64](b []byte, pos I, word uint64) {
	binary.LittleEndian.PutUint64(b[pos:], word)
}
func (w writer) flush(b []byte) writer {
	store(b, w.pos, w.word)
	w.pos += int(w.used >> 3)
	w.word >>= (w.used &^ 7) & 63
	w.used &= 7
	return w
}
func flushAt(i int) {
	w := writer{i, 0x8070605040302010, 37}
	b := make([]byte, 13, 24)
	defer func() { fmt.Println(w, b, recover()) }()
	fmt.Println(w.flush(b))
}
func main() {
	for _, i := range []int{-1 << 63, -1, 0, 1, 5, 6, 13, 14, 1<<63 - 1} {
		flushAt(i)
		for _, r := range []bool{true, false} {
			check(i, r)
			check(uint64(i), r)
		}
	}
	b := []byte{7, 29, 5, 8, 16, 32}
	fmt.Println(half(b, 1), other(b, 1), swapped(b, 0, 2))
	calls := 0
	next := func() int { calls++; return calls }
	fmt.Println(half(b, next()), calls)
}
