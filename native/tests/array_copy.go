package main

import "fmt"

type table [1 << 17]byte

var lookup = table{3: 11, 12, 1<<17 - 1: 99}
var names = [...]string{1: "one", "two"}
var order int
var sequence = [3]int{2: next(), 0: next(), next()}

func next() int {
	order++
	return order
}

func main() {
	fmt.Println(lookup[0], lookup[3], lookup[4], lookup[len(lookup)-1], names, sequence)
	lookup[3]++
	fmt.Println(lookup[3])
	x := [3]int{1, 2, 3}
	y := x
	y[0] = 9
	fmt.Println(x[0], y[0])
}
