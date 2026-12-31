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
	for _, x := range []uint32{0, 8191, 8192, 8202, 8203, 1 << 31, 1<<32 - 2, 1<<32 - 1} {
		values := []uint32{x}
		fmt.Println(x >= 8192 && x <= 8202, x < 1<<31 || x > 1<<32-2,
			values[0] >= 1<<31 && values[0] <= 1<<32-1)
		y := uint16(x)
		fmt.Println(y >= 8192 && y <= 8202, y < 8192 || y > 8202)
		wide := uint64(x) + 1<<32
		fmt.Println(wide >= 8192 && wide <= 8202, x >= 8192 && values[0] <= 8202)
	}
	for _, x := range []int32{-1 << 31, -100, -1, 0, 9, 10, 23, 24, 1<<31 - 1} {
		values := []int32{x}
		fmt.Println(x < 0 || x > 9, x >= -100 && x <= -1, x >= -1<<31 && x <= 1<<31-1,
			values[0] >= -1 && values[0] <= 23, x != 0 && values[0] >= 0 && values[0] <= 9)
		y := int64(x) + 1<<32
		fmt.Println(y < 0 || y > 9, x == 0 || x < 1 || x > 23)
	}
	for i := -128; i < 128; i++ {
		v := int8(i)
		if (v >= -12 && v <= 22) != (i >= -12 && i <= 22) {
			panic(i)
		}
	}
	for i := 0; i < 256; i++ {
		c := octet(i)
		text := string([]byte{byte(i)})
		if (text[0] == '.' || text[0] == ',') != (i == 46 || i == 44) || (c != 'E' && c != 'e') != (i != 69 && i != 101) {
			panic(i)
		}
		if (c == '+' || c == '-') != (i == 43 || i == 45) {
			panic(i)
		}
	}
	for _, month := range []int32{-1 << 31, -1, 0, 4, 5, 6, 8, 9, 10, 11, 1<<31 - 1} {
		fmt.Println(month == 4 || month == 6 || month == 9 || month == 11, month == -1<<31 || month == 0)
	}
	empty := ""
	fmt.Println(len(empty) == 0 || empty[0] == 'e' || empty[0] == 'E', len(empty) > 0 && empty[0] != 'e' && empty[0] != 'E')
	indexes := []byte{'e', 'E'}
	indexCalls := 0
	index := func() int { indexCalls++; return indexCalls - 1 }
	fmt.Println(indexes[index()] == 'E' || indexes[index()] == 'e', indexCalls)
	calls := 0
	tick := func() int { calls++; return calls }
	fmt.Println(bits.RotateLeft64(uint64(tick()), tick()), calls)
	for _, k := range []int{-1 << 63, -129, -64, -33, -9, -1, 0, 1, 7, 8, 16, 31, 32, 63, 64, 65, 1<<63 - 1} {
		x := uint64(0xfedcba9876543210) + uint64(k)
		fmt.Println(bits.RotateLeft8(uint8(x), k), bits.RotateLeft16(uint16(x), k), bits.RotateLeft32(uint32(x), k), bits.RotateLeft64(x, k), bits.RotateLeft(uint(x), k), rotate31(x))
	}
	fmt.Println(unused(tick(), tick()), calls)
	digit := func(x uint64) byte { return '0' + byte(x) }
	for _, n := range []uint64{0, 9, 208, 255, 256, 1<<64 - 1} {
		fmt.Println(digit(n), func(x uint64) int16 { return int16(int8(x)) }(n))
	}
	useFirst := func(a, b int) int { return a + a }
	fmt.Println(useFirst(tick(), tick()), calls)
	addCalls := func(a int) int { return a + calls }
	fmt.Println(addCalls(4))
	calls++
	fmt.Println(addCalls(4))
	unused(tick(), tick())
	fmt.Println(calls, small(100, -5), twice(octet(180)), choose(false, false))
	fmt.Println(shift(1, 7), quotient(-15, 4))
	defer func() { fmt.Println(recover() != nil) }()
	fmt.Println(quotient(1, 0))
}
