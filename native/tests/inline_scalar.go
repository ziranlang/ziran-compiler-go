package main

import "fmt"

type octet uint8

func continuation(x octet) bool { return x >= 128 && x <= 191 }
func small(x, y int8) int8      { return x*3 + y }
func choose(x, y bool) bool     { return x || !y }
func unused(x, y int) int       { return x + x }
func quotient(x, y int) int     { return x / y }
func shift(x, y int) int        { return x << y }
func twice[T ~uint8](x T) T     { return x + x }
func main() {
	for i := range 256 {
		if continuation(octet(i)) != (i>>6 == 2) {
			panic(i)
		}
	}
	calls := 0
	tick := func() int { calls++; return calls }
	fmt.Println(unused(tick(), tick()), calls)
	unused(tick(), tick())
	fmt.Println(calls, small(100, -5), twice(octet(180)), choose(false, false))
	fmt.Println(shift(1, 7), quotient(-15, 4))
	defer func() { fmt.Println(recover() != nil) }()
	fmt.Println(quotient(1, 0))
}
