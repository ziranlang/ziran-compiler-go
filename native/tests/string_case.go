package main

import (
	"fmt"
	"strings"
)

func main() {
	upper, lower := strings.ToUpper, strings.ToLower
	for _, s := range []string{"", "\x00@AZ[a`z{\x7f", "PascalCase", "aẞßZ", "aİıſKZ", "a\xffb\xc0\x80Z", strings.Repeat("abcXYZ!", 1024) + "世"} {
		fmt.Printf("%x %x\n", upper(s), lower(s))
	}
	for i := 0; i < 256; i++ {
		s := string([]byte{'A', byte(i), 'z'})
		fmt.Printf("%x %x\n", strings.ToUpper(s), strings.ToLower(s))
	}
}
