package main

import "fmt"

var calls, slow int

func text(s string) string {
	calls = calls*10 + 1
	return s
}

func offset(i int64) int64 {
	calls = calls*10 + 2
	return i
}

func classify(s string, i int64) int {
	b := s[i]
	if b < 128 {
		if b == '_' || (b >= '0' && b <= '9') {
			return 1
		}
		return -1
	}
	slow++
	return int(b)
}

func lower(s string, i uint8) bool {
	c := s[i]
	if c >= 'a' {
		return c <= 'z'
	}
	return false
}

func mixed(s string, i int64) byte {
	b := s[i]
	if (b >= '0' && b <= '9') || b == '_' {
		return b + 1
	}
	return b
}

func check(s string, i int64) {
	calls = 0
	defer func() { fmt.Println(recover() != nil, calls, slow) }()
	fmt.Println(classify(text(s), offset(i)), lower(s, uint8(i)), mixed(s, i))
}

func substring(s string, lo, hi int, i int64) {
	calls = 0
	defer func() { fmt.Println(recover(), calls, slow) }()
	fmt.Println(classify(text(s)[lo:hi], i))
	fmt.Println(classify(s[:hi], func() int64 {
		s = ""
		return offset(i)
	}()))
}

func main() {
	const s = "_09az\x00\x80\xff"
	for i := -1; i <= len(s); i++ {
		check(s, int64(i))
	}
	check("", 0)
	check(s, 1<<62)
	for i := -1; i <= len(s)+1; i++ {
		substring(s, 1, i, 0)
		substring(s, 0, len(s), int64(i))
	}
}
