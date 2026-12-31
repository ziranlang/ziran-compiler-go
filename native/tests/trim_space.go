package main

import (
	"fmt"
	"strings"
	"unicode"
)

func main() {
	trim := strings.TrimSpace
	for _, s := range []string{"", " \t\r\v\n\f", "\u0085\u00a0", "\u2003Go\u3000", "\x00", " \xff \x80 ", "\u3000\xe2\x80", "\xf0\x90\x80\x80", "\u2000\u200b\u205f", "\u2003\u2003a b\u2003\u2003"} {
		fmt.Printf("%x\n", trim(s))
	}
	var sum uint64
	for i := range 65536 {
		s := strings.TrimSpace(string([]byte{' ', byte(i >> 8), byte(i), '\t'}))
		sum = sum*31 + uint64(len(s))
		for j := range len(s) {
			sum = sum*31 + uint64(s[j])
		}
	}
	fmt.Println(sum)
	for _, r := range []rune{-1, 0xffff, 0x10000, 0x10ffff, 0x110000} {
		fmt.Println(r, unicode.IsSpace(r))
	}
	unicode.White_Space = &unicode.RangeTable{
		R16: []unicode.Range16{{Lo: 0x100, Hi: 0x100, Stride: 1}, {Lo: 0xfffd, Hi: 0xfffd, Stride: 1}},
		R32: []unicode.Range32{{Lo: 0x10000, Hi: 0x10000, Stride: 1}},
	}
	for _, s := range []string{"ĀabcĀ", "\xffa\x80", "\u2003abc\u2003", "\U00010000\tX\n\U00010000"} {
		fmt.Printf("%x\n", trim(s))
	}
	fmt.Println(unicode.IsSpace(0x10000))
	unicode.White_Space.R32 = nil
	fmt.Println(unicode.IsSpace(0x10000))
	unicode.White_Space = nil
	defer func() { fmt.Println(recover() != nil) }()
	fmt.Println(unicode.IsSpace(0x10000))
}
