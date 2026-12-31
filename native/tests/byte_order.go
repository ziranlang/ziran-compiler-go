package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

func attempt(b []byte, width int, write bool) {
	defer func() { fmt.Println(recover(), b) }()
	const x uint64 = 0xdeadbeef1234abcd
	order := binary.LittleEndian
	switch width {
	case 2:
		if write {
			order.PutUint16(b, uint16(x&65535))
		} else {
			fmt.Print(order.Uint16(b), " ")
		}
	case 4:
		if write {
			order.PutUint32(b, uint32(x&0xffffffff))
		} else {
			fmt.Print(order.Uint32(b), " ")
		}
	case 8:
		if write {
			order.PutUint64(b, x)
		} else {
			fmt.Print(order.Uint64(b), " ")
		}
	}
}

func main() {
	for _, width := range []int{2, 4, 8} {
		for n := 0; n <= width; n++ {
			storage := [10]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
			b := storage[1 : 1+n]
			attempt(b, width, true)
			attempt(b, width, false)
			fmt.Println(storage)
		}
	}
	var input [1025]byte
	for i := range input {
		input[i] = byte(i*73 + 19)
	}
	for _, poly := range []uint32{crc32.IEEE, crc32.Castagnoli, crc32.Koopman} {
		table := crc32.MakeTable(poly)
		for _, size := range []int{0, 1, 7, 8, 9, 15, 16, 17, 23, 24, 25, 31, 32, 33, 1024} {
			data := input[1 : 1+size]
			sum := crc32.Update(0x98675321, table, data)
			fmt.Println(size, sum)
			for split := 0; split <= len(data); split++ {
				partial := crc32.Update(0x98675321, table, data[:split])
				if crc32.Update(partial, table, data[split:]) != sum {
					panic("split checksum")
				}
			}
		}
	}
}
