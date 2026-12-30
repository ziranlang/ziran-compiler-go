package main

import "fmt"

func check(f func()) {
	defer func() { fmt.Println(recover()) }()
	f()
}
func main() {
	a := [3]int{}
	b := a[:2]
	s := "abc"
	neg, n, large := -1, 4, ^uint64(0)
	check(func() { _ = a[large] })
	check(func() { b[large] = 0 })
	check(func() { _ = s[neg:] })
	check(func() { _ = s[:large] })
	check(func() { _ = a[neg:n] })
	check(func() { _ = b[neg:n] })
	check(func() { _ = b[large:neg:n] })
	check(func() { _ = a[neg:large:3] })
	check(func() { _ = b[n:1:2] })
	check(func() { _ = a[neg:1:3] })
}
