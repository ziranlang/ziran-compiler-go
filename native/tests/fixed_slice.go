package main

import "fmt"

type data []byte

func (x *data) shrink() { *x = (*x)[:1] }
func read(mode, i int, j byte) {
	defer func() {
		if err := recover(); err != nil {
			fmt.Println(err)
		}
	}()
	src := make(data, 260)
	table := src[1:257:258]
	table[j] = 99
	tmp := src[i : i+4]
	tmp[3] = j
	fmt.Println(table[tmp[3]], tmp[i&3])
	switch mode {
	case 0:
		fmt.Println(tmp[4])
	case 1:
		table = table[:1]
		fmt.Println(table[j])
	case 2:
		tmp.shrink()
		fmt.Println(tmp[3])
	case 3:
		p := &tmp
		*p = nil
		tmp[3] = 0
	case 4:
		func() { tmp = nil }()
		fmt.Println(tmp[3])
	case 5:
		k := i - 1
		other := src[i : k+4]
		fmt.Println(other[3])
	case 6:
		short := src[:255]
		fmt.Println(short[j])
	}
}
func lookup(src []byte, i int) byte {
	table := src[:256]
	tmp := src[i : i+4]
	return table[tmp[3]] + tmp[i&3]
}
func main() {
	src := make([]byte, 256)
	src[7] = 255
	src[255] = 42
	fmt.Println(lookup(src, 4))
	for mode := 0; mode < 7; mode++ {
		read(mode, 4, 255)
	}
	read(0, 257, 1)
	read(0, -1, 1)
}
