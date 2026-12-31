package main

import (
	"fmt"
	"math/bits"
)

func boxedRotate(x uint64) any { return bits.RotateLeft64(x, -5) }
func rotate31(x uint64) uint64 { return bits.RotateLeft64(x, 31) }

type octet uint8

func continuation(x octet) bool { return x >= 128 && x <= 191 }
func small(x, y int8) int8      { return x*3 + y }
func choose(x, y bool) bool     { return x || !y }
func unused(x, y int) int       { return x + x }
func quotient(x, y int) int     { return x / y }
func shift(x, y int) int        { return x << y }
func twice[T ~uint8](x T) T     { return x + x }
func main() {
	fmt.Println(boxedRotate(37))
	for i := range 256 {
		if continuation(octet(i)) != (i>>6 == 2) {
			panic(i)
		}
	}
	calls := 0
	tick := func() int { calls++; return calls }
	fmt.Println(bits.RotateLeft64(uint64(tick()), tick()), calls)
	for _, k := range []int{-1 << 63, -129, -64, -33, -9, -1, 0, 1, 7, 8, 16, 31, 32, 63, 64, 65, 1<<63 - 1} {
		x := uint64(0xfedcba9876543210) + uint64(k)
		fmt.Println(bits.RotateLeft8(uint8(x), k), bits.RotateLeft16(uint16(x), k), bits.RotateLeft32(uint32(x), k), bits.RotateLeft64(x, k), bits.RotateLeft(uint(x), k), rotate31(x))
	}
	fmt.Println(unused(tick(), tick()), calls)
	unused(tick(), tick())
	fmt.Println(calls, small(100, -5), twice(octet(180)), choose(false, false))
	fmt.Println(shift(1, 7), quotient(-15, 4))
	defer func() { fmt.Println(recover() != nil) }()
	fmt.Println(quotient(1, 0))
}
