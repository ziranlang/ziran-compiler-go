package main

import "unicode/utf8"

func main() {
	decode, last := utf8.DecodeRuneInString, utf8.DecodeLastRuneInString
	for _, s := range []string{
		"", "\x00", "A", "é", "世", "𐀀", "\U0010ffff", "�",
		"\xff", "\xc0\x80", "\xe0\x80\x80", "\xed\xa0\x80", "\xf0\x80\x80\x80",
		"\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\xf0\x90\x80", "\xe2a\x80",
		"abc世", "\xff𐀀", "é\x80", "世\x80", "\x80\x80\x80\x80\x80", "\xffA",
	} {
		r, n := decode(s)
		end, size := last(s)
		println(r, n, end, size)
	}
	var sum uint64
	for i := 0; i < 65536; i++ {
		s := string([]byte{byte(i >> 8), byte(i)})
		r, n := utf8.DecodeRuneInString(s)
		sum = sum*31 + uint64(r)*4 + uint64(n)
		r, n = utf8.DecodeLastRuneInString(s)
		sum = sum*31 + uint64(r)*4 + uint64(n)
	}
	println(sum)
}
