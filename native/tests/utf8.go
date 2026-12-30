package main

import "unicode/utf8"

func main() {
	decode := utf8.DecodeRuneInString
	for _, s := range []string{
		"", "\x00", "A", "é", "世", "𐀀", "\U0010ffff", "�",
		"\xff", "\xc0\x80", "\xe0\x80\x80", "\xed\xa0\x80", "\xf0\x80\x80\x80",
		"\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\xf0\x90\x80", "\xe2a\x80",
	} {
		r, n := decode(s)
		println(r, n)
	}
	var sum uint64
	for i := 0; i < 65536; i++ {
		r, n := utf8.DecodeRuneInString(string([]byte{byte(i >> 8), byte(i)}))
		sum = sum*31 + uint64(r)*4 + uint64(n)
	}
	println(sum)
}
