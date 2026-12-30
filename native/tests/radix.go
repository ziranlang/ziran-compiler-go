package main

import (
	"bytes"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"io"
)

func main() {
	data := []byte{0, 255, 42, 17, 254, 128, 1}
	{
		enc := base32.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567").WithPadding('!')
		dst := make([]byte, enc.EncodedLen(len(data)))
		enc.Encode(dst, data)
		fmt.Println(string(dst), enc.EncodeToString(data), enc.AppendEncode([]byte("+"), data))
		out := make([]byte, enc.DecodedLen(len(dst)))
		n, err := enc.Decode(out, dst)
		fmt.Println(n, err == nil, out[:n])
		fmt.Println(enc.DecodeString(string(dst)))
		fmt.Println(enc.AppendDecode([]byte{5}, dst))
		_, bad := enc.DecodeString("A?")
		fmt.Println(bad.(base32.CorruptInputError).Error())
		var buf bytes.Buffer
		w := base32.NewEncoder(enc, &buf)
		_, a := w.Write(data[:2])
		_, b := w.Write(data[2:])
		c := w.Close()
		fmt.Println(a == nil, b == nil, c == nil, buf.String())
		fmt.Println(io.ReadAll(base32.NewDecoder(enc, &buf)))
	}
	{
		enc := base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/").WithPadding('!')
		dst := make([]byte, enc.EncodedLen(len(data)))
		enc.Encode(dst, data)
		fmt.Println(string(dst), enc.EncodeToString(data), enc.AppendEncode([]byte("+"), data))
		out := make([]byte, enc.DecodedLen(len(dst)))
		n, err := enc.Decode(out, dst)
		fmt.Println(n, err == nil, out[:n])
		fmt.Println(enc.DecodeString(string(dst)))
		fmt.Println(enc.AppendDecode([]byte{5}, dst))
		_, bad := enc.DecodeString("A?")
		fmt.Println(bad.(base64.CorruptInputError).Error())
		var buf bytes.Buffer
		w := base64.NewEncoder(enc, &buf)
		_, a := w.Write(data[:2])
		_, b := w.Write(data[2:])
		c := w.Close()
		fmt.Println(a == nil, b == nil, c == nil, buf.String())
		fmt.Println(io.ReadAll(base64.NewDecoder(enc, &buf)))
	}
	_, err := base64.StdEncoding.Strict().DecodeString("Zh==")
	fmt.Println(err != nil)
}
