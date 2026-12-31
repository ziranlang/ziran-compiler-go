package main

import "fmt"

func sum(s string, dst []byte) int {
	n := 0
	var i int64 = 1
	for i < int64(len(s)) {
		n += int(s[i])
		i++
	}
	for j := 0; j < len(dst); j++ {
		dst[j] = byte(j)
		n += int(dst[j])
	}
	return n
}

func negative(s string) {
	for i := -1; i < len(s); i++ {
		_ = s[i]
	}
}

func increment(s string) {
	for i := 0; i < len(s); i++ {
		i++
		_ = s[i]
	}
}

func alias(s string) {
	for i := 0; i < len(s); i++ {
		p := &i
		*p = 3
		_ = s[i]
	}
}

func header(s string) {
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		b = b[:0]
		b[i] = 0
	}
}

func shadow(s string) {
	for i := 0; i < len(s); i++ {
		i := 5
		_ = s[i]
	}
}

func other(s string) {
	b := ""
	for i := 0; i < len(s); i++ {
		_ = b[i]
	}
}

func shadowLen(s string) {
	len := func(string) int { return 4 }
	for i := 0; i < len(s); i++ {
		_ = s[i]
	}
}

func check(fn func(string)) {
	defer func() { fmt.Println(recover()) }()
	fn("abc")
}

func main() {
	fmt.Println(sum("", nil), sum("abc", make([]byte, 12)))
	for _, fn := range []func(string){negative, increment, alias, header, shadow, other, shadowLen} {
		check(fn)
	}
}
