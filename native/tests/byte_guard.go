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

type width int64

func digit(s string, i int) width {
	b := s[i]
	if b < 128 {
		if b == '_' || (b >= '0' && b <= '9') {
			return 1
		}
		return 0
	}
	return -1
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
	fmt.Println(classify(s[:hi], i), classify(s[lo:], i))
	fmt.Println(classify(s[:hi], func() int64 {
		s = ""
		return offset(i)
	}()))
}

func interval(s string, i int, enabled bool) {
	defer func() {
		if v := recover(); v != nil {
			fmt.Println(v)
		}
	}()
	fmt.Println(!enabled || i < 0 || s[i] < 128 || s[i] > 191)
	fmt.Println(enabled && i >= 0 && s[i] >= 128 && s[i] <= 191)
	if !enabled || i < 0 {
		return
	}
	b := []byte(s)
	calls = 0
	fmt.Println(b[i] >= 128 && b[i] <= 191, s[i] >= 128 && s[0] <= 191,
		s[i] >= 128 && b[i] <= 191, s[offset(int64(i))] >= 128 && s[offset(int64(i))] <= 191, calls)
}

func outside(s string, i int) bool {
	return s[i] < '0' || s[i] > '9'
}

func main() {
	for v := 0; v <= 255; v++ {
		b := []byte{'v', byte(v)}
		s := string(b)
		want := v < 48 || v > 57
		var expected width
		if v >= 128 {
			expected = -1
		} else if v == '_' || !want {
			expected = 1
		}
		if digit(s, 1) != expected || digit(s[1:], 0) != expected {
			panic(v)
		}
		if outside(s, 1) != want || (s[0] != 'v' || s[1] < 48 || s[1+0] > 57) != want || (b[1] < 48 || b[1] > 57) != want {
			panic(v)
		}
		if !(s[1] < 48 || s[0] > 57) || (s[1] < 0 || s[1] > 255) {
			panic(v)
		}
		calls = 0
		_ = s[offset(1)] < 48 || s[offset(1)] > 57
		if v < 48 && calls != 2 || v >= 48 && calls != 22 {
			panic(calls)
		}
	}
	for i := -1; i <= 6; i++ {
		interval("\xff\x7f\x80\xbf\xc0", i, false)
		interval("\xff\x7f\x80\xbf\xc0", i, true)
	}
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
