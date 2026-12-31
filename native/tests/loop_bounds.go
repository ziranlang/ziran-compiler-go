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

func parts(s string, b []byte) {
	for i := 0; i < len(s); i++ {
		fmt.Println(s[:i], s[i:i+1], s[i+1:], s[i:i])
	}
	for j := 0; j < len(b); j++ {
		fmt.Println(b[:j+1], b[j+1:], cap(b[j+1:]))
	}
}

func inverted(s string) {
	for i := 0; i < len(s); i++ {
		_ = s[i+1 : i]
	}
}

func pastEnd(s string) {
	for i := 0; i < len(s); i++ {
		_ = s[:i+2]
	}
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

type split struct {
	Left, Right string
	Found       bool
}

func divide(s string, c byte) split {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return split{Left: s[:i], Right: s[i+1:], Found: true}
		}
	}
	return split{Left: s}
}

func reorder(s string) split {
	read := func() string { s += "x"; return s }
	return split{Right: read(), Left: read()}
}

func main() {
	for _, offset := range []int32{-1, 0, 2, 3} {
		fmt.Println(readAt("abc", offset))
	}
	check(wrappedLength)
	check(bypass)
	for _, v := range []string{"", "v", "v0", "v1", "v9", "v12345"} {
		fmt.Println(guarded(v))
	}
	for _, s := range []string{"", ":", "prefix:", ":suffix", "a:b:c", "none"} {
		fmt.Println(divide(s, ':'), reorder(s))
	}
	parts("abc", make([]byte, 3, 5))
	parts("", nil)
	fmt.Println(sum("", nil), sum("abc", make([]byte, 12)))
	for _, fn := range []func(string){inverted, pastEnd, negative, increment, alias, header, shadow, other, shadowLen} {
		check(fn)
	}
}

func guarded(s string) bool {
	if len(s) < 2 || len(s) > 5 {
		return false
	}
	return s[0] == 'v' && s[1] >= '1' && s[1] <= '9'
}

func bypass(s string) {
	if len(s) == 3 {
		goto read
	}
	if len(s) < 4 {
		return
	}
read:
	fmt.Println(s[3])
}

func readAt(s string, i int32) byte {
	if i < 0 {
		return 0
	}
	if i >= int32(int64(len(s))) {
		return 0
	}
	return s[i]
}

func wrappedLength(_ string) {
	s := string(make([]byte, 128))
	i := int32(200)
	if i < 0 {
		return
	}
	if i >= int32(uint16(int8(len(s)))) {
		return
	}
	fmt.Println(s[i])
}
