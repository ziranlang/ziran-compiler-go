package main

import (
	"encoding/hex"
	"fmt"
)

func main() {
	data := make([]uint8, 256)
	for i := 0; i < len(data); i++ {
		data[i] = byte(i)
	}
	text := hex.EncodeToString(data)
	decoded, err := hex.DecodeString(text)
	fmt.Println(text, err == nil, hex.EncodeToString(decoded))
	for _, n := range []int{-513, -256, -1, 0, 255, 256, 511} {
		fmt.Println(byte(n), uint8(n))
	}
	fmt.Println(hex.EncodeToString([]uint8("é")))
}
