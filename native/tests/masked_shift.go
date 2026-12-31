package main

import "fmt"

type small int8
type large uint64

func shift(x large, n int) large { return x << (n & 63) }
func test(n int) {
	defer func() {
		if err := recover(); err != nil {
			fmt.Println(err)
		}
	}()
	x := small(-91)
	y := large(0x8123456789abcdef)
	fmt.Println(n, x>>(7&n), x<<(n&7), x>>(n&15), shift(y, n), y>>(uint(n)&63), y<<(n&127))
	y >>= n & 63
	x <<= 7 & n
	calls := 0
	count := func() int { calls++; return n }
	fmt.Println(y, x, y<<(count()&63), calls)
	fmt.Println(y >> (n & -2))
}
func main() {
	for _, n := range []int{-1 << 63, -65, -2, -1, 0, 1, 7, 8, 31, 32, 63, 64, 127, 1<<63 - 1} {
		test(n)
	}
}
