package main

import (
	"fmt"
	"strings"
	"unsafe"
)

type name string

const special = "\x00\xff\"\\?" + "世"

var calls int

func read(s string) string {
	calls++
	return s
}

type item struct{ text string }
type pair struct{ first, second item }

func fields(s string) pair {
	calls++
	return pair{item{s}, item{"a" + s}}
}

func recognized(s string) bool {
	return s == "" || "aa" == s || s == special || s == "\xff"
}

func ordinary(s name) bool {
	return s != "" && special != s
}

func main() {
	const block = "0123456789abcdef"
	const full = block + special + special + block + block
	for _, src := range []string{"", "a", special, full, strings.Repeat(full, 100)} {
		a, b := strings.Clone(src), strings.Clone(src)
		fmt.Println(a == src, b == src, len(src) > 0 && unsafe.StringData(a) == unsafe.StringData(src), len(src) > 0 && unsafe.StringData(a) == unsafe.StringData(b))
	}
	for _, input := range []string{full[:63], full, full + "!", "!" + full} {
		for i := -1; i < len(input); i++ {
			b := []byte(input)
			if i >= 0 {
				b[i] ^= 1
			}
			v := string(b)
			fmt.Println(read(v) == full, full+"!" != read(v), strings.HasPrefix(read(v), full), strings.HasSuffix(read(v), full), strings.HasPrefix(read(v), full+"!"))
		}
	}
	for _, text := range []string{"", "\x00", "\xff", "aa", "aaa", special, "0123456789abcdef", "0123456789abcdefg"} {
		for i := -1; i < len(text); i++ {
			b := []byte(text)
			if i >= 0 {
				b[i] ^= 1
			}
			s := string(b)
			v := fields(s)
			before := calls
			fmt.Println(recognized(read(s)), ordinary(name(read(s))), recognized(v.first.text), recognized(("!" + s)[1:]))
			if calls != before+2 {
				panic(calls)
			}
			fmt.Println(v.first.text == special, "aa" == fields(s).second.text,
				strings.HasPrefix(v.second.text, "aa"), strings.HasSuffix(fields(s).first.text, "a"))
			fmt.Println(read(s) == "", "\xff" == read(s), string(b) != "aa", name(s) == special, special != read(s),
				read(s) == "0123456789abcdef", "0123456789abcdefg" != read(s), s != "" && read(s) == "\x00", any(name(s)) == special)
			switch name(read(s)) {
			case "", "\xff", special:
				fmt.Println(1)
			case name(read("aa")), "aaa":
				fmt.Println(2)
			default:
				fmt.Println(3)
			}
			fmt.Println(strings.HasPrefix(read(s), "a"), strings.HasSuffix(read(s), "aa"),
				strings.HasPrefix(read(s), special), strings.HasSuffix(read("xx"+s), special),
				strings.HasPrefix(s, "0123456789abcdef"), strings.HasSuffix(s, "0123456789abcdefg"),
				strings.HasPrefix(s, ""), strings.HasSuffix(s, read(s)))
			fmt.Println(calls)
		}
	}
}
