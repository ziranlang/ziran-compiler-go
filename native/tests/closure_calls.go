package main

import "fmt"

func apply[T ~int | ~string](x T) T {
	twice := func(y T) T { return y + y }
	return twice(x)
}

func main() {
	n := 4
	add := func(x int) int { return n + x }
	defer func() { fmt.Println(add(3)) }()
	fmt.Println(add(2), apply(5), apply("go"))
	n++
	fmt.Println((add)(1), func(x int) int { return add(x) }(7))
	for i := range 3 {
		add := func(x int) int { return i + x }
		fmt.Println(add(i))
	}
	var first = func(v ...int) int { return v[0] }
	left, right := func() int { return n }, func() int { return -n }
	fmt.Println(first(left(), right()), right())
	left, extra := right, 12
	fmt.Println(left(), extra)
	change := func() int { return 1 }
	defer fmt.Println(change())
	change = func() int { return 2 }
	fmt.Println(change())
	alias := func() int { return 3 }
	p := &alias
	*p = change
	fmt.Println(alias())
	mutated := func() int { return 4 }
	func() { mutated = change }()
	fmt.Println(mutated())
	values := make(chan int, 1)
	send := func(x int) { values <- x }
	go send(add(6))
	fmt.Println(<-values)
}
