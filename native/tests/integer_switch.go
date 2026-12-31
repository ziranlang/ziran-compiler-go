package main

import "fmt"

type code uint64

func classify(x code) int {
	n := 0
	switch x {
	case 0, 1:
		n++
		fallthrough
	default:
		n += 2
	case 1 << 63:
		n = 3
	case 1<<64 - 1:
		n = 4
	}
	return n
}

func main() {
	for _, x := range []code{0, 1, 2, 1 << 63, 1<<64 - 1} {
		fmt.Println(x, classify(x))
	}
	for _, x := range []int64{-1 << 63, -1, 0, 1, 2, 3} {
		switch x {
		case -1 << 63, -1:
			fmt.Println("negative", x)
		case 0, 1:
			fmt.Println("low", x)
		case 2:
			break
		}
	}
	calls := 0
	next := func(x int) int { calls++; return x }
	for i := range 5 {
		switch next(i) {
		case 0, 1, 2, 3:
		case next(4):
			fmt.Println("last", calls)
		}
	}
	fmt.Println(calls)
}
