package main

import "fmt"

func check(f func() string) {
	defer func() {
		if err := recover(); err != nil {
			fmt.Println(err)
		}
	}()
	fmt.Println(f())
}

func main() {
	s := "a\x00bc"
	buf := []byte(s)[:2:4] // String conversion may allocate extra capacity.
	array := [4]byte{'a', 0, 'b', 'c'}
	for _, i := range []int{-1 << 63, -1, 0, 1, 2, 3, 4, 5, 1<<63 - 1} {
		check(func() string { return s[:i] })
		check(func() string { return s[i:] })
		check(func() string { return s[i:i] })
		check(func() string { return s[uint64(i):3] })
		check(func() string { return s[1:uint64(i)] })
		check(func() string { return string(buf[i:]) })
		check(func() string { return string(buf[:i]) })
		check(func() string { return string(buf[1:i:3]) })
		check(func() string { return string(buf[1:2:uint64(i)]) })
		check(func() string { return string(array[:i]) })
	}
	var empty string
	var nilSlice []byte
	fmt.Println(len(empty[:]), len(empty[0:0]), nilSlice[:] == nil)
	order := 0
	bound := func(i int) int { order = order*10 + i; return i }
	fmt.Println(s[bound(1):bound(3)], buf[bound(0):bound(2):bound(4)], order)
}
