package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type record struct {
	ID    uint32
	N     int16
	Flags [2]byte
}

func main() {
	value := record{0x12345678, -3, [2]byte{0, 255}}
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := make([]byte, binary.Size(value))
		n, e := binary.Encode(data, order, value)
		var r record
		m, d := binary.Decode(data, order, &r)
		fmt.Println(n, e == nil, data, m, d == nil, r == value)
		fmt.Println(binary.Append([]byte{9}, order, value))
		var b bytes.Buffer
		var s record
		fmt.Println(binary.Write(&b, order, value) == nil, binary.Read(&b, order, &s) == nil, s == value)
		_, e = binary.Encode(data[:7], order, value)
		_, d = binary.Decode(data[:7], order, &r)
		fmt.Println(e != nil, d != nil, binary.Size("text"))
	}
	var tmp [binary.MaxVarintLen64]byte
	for _, n := range []int64{-1 << 63, -65, -1, 0, 127, 1<<63 - 1} {
		signed := binary.AppendVarint(nil, n)
		k := binary.PutVarint(tmp[:], n)
		v, m := binary.Varint(signed)
		read, err := binary.ReadVarint(bytes.NewReader(signed))
		fmt.Println(bytes.Equal(tmp[:k], signed), v, m, read, err == nil)
		u := uint64(n)
		unsigned := binary.AppendUvarint(nil, u)
		k = binary.PutUvarint(tmp[:], u)
		uv, m := binary.Uvarint(unsigned)
		ur, err := binary.ReadUvarint(bytes.NewReader(unsigned))
		fmt.Println(bytes.Equal(tmp[:k], unsigned), uv, m, ur, err == nil)
	}
	fmt.Println(binary.Uvarint(bytes.Repeat([]byte{255}, 11)))
	fmt.Println(binary.Varint([]byte{128}))
}
