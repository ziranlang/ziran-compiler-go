package main

import (
	"fmt"
	"strings"
)

type name string

const special = "\x00\xff\"\\?" + "世"

var calls int

func read(s string) string {
	calls++
	return s
}

func main() {
	for _, text := range []string{"", "\x00", "\xff", "aa", "aaa", special, "0123456789abcdef", "0123456789abcdefg"} {
		for i := -1; i < len(text); i++ {
			b := []byte(text)
			if i >= 0 {
				b[i] ^= 1
			}
			s := string(b)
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
