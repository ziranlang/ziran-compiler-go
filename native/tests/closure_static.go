package main

import "runtime"

var table [32768]func(int) int

//go:noinline
func increment() func(int) int { return func(n int) int { return n + 1 } }

func offset(k int) func(int) int { return func(n int) int { return n + k } }

var done = make(chan int, 2)

func main() {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := range table {
		table[i] = increment()
	}
	runtime.ReadMemStats(&after)
	if after.TotalAlloc-before.TotalAlloc >= uint64(len(table))*8 {
		panic("allocated empty environments")
	}
	table[1], table[2] = offset(4), offset(7)
	runtime.GC()
	if table[0](0) != 1 || table[1](0) != 4 || table[2](0) != 7 || table[len(table)-1](0) != 1 {
		panic("function values")
	}
	for range 2 {
		go func() { done <- table[0](8) }()
	}
	if <-done != 9 || <-done != 9 {
		panic("concurrent calls")
	}
}
