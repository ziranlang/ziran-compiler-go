package main

func classify(s string) int {
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			i++
			continue
		}
		if c >= 'a' && c <= 'z' {
			i++
			continue
		}
		break
	}
	return i
}

func reversed(s string) int {
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= 248 && c <= 255 {
			i++
			continue
		}
		if c >= 120 && c <= 127 {
			i++
			continue
		}
		break
	}
	return i
}

func crossing(s string) int {
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= 6 && c <= 9 {
			i++
			continue
		}
		if c >= 14 && c <= 17 {
			i++
			continue
		}
		break
	}
	return i
}

func different(c byte) int {
	var a, b int
	for i := 0; i < 1; i++ {
		if c >= 65 && c <= 90 {
			a++
			continue
		}
		if c >= 97 && c <= 122 {
			b++
			continue
		}
	}
	return a - b
}

func main() {
	for i := range 256 {
		s := string([]byte{byte(i)})
		println(i, classify(s), reversed(s), crossing(s), different(byte(i)))
	}
	println(classify("aZQq9"), reversed("\x78\xff\x80"), crossing("\x06\x10\x0a"))
}
