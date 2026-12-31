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
	// Cover three and four byte prefixes at the overlong, surrogate and
	// maximum scalar boundaries, with bad continuations at each position.
	for _, lead := range []byte{0xdf, 0xe0, 0xe1, 0xed, 0xef, 0xf0, 0xf1, 0xf4, 0xf5} {
		for second := range 256 {
			for _, third := range []byte{0x7f, 0x80, 0xbf, 0xc0} {
				for _, fourth := range []byte{0x7f, 0x80, 0xbf, 0xc0} {
					s := string([]byte{lead, byte(second), third, fourth})
					for n := 1; n <= 4; n++ {
						v := s[:n]
						a, w := decode(v)
						b, z := last(v)
						sum = sum*31 + uint64(a)*5 + uint64(w)
						sum = sum*31 + uint64(b)*5 + uint64(z)
					}
				}
			}
		}
	}
	println(sum)
}
