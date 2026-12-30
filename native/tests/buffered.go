package main

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

func input() {
	r := bufio.NewReaderSize(strings.NewReader("Aλ,one\ntwo\r\nthree\nlast"), 16)
	fmt.Println(r.Size(), r.Buffered())
	fmt.Println(r.Peek(3))
	fmt.Println(r.Peek(20))
	fmt.Println(r.Buffered())
	fmt.Println(r.ReadByte())
	fmt.Println(r.UnreadByte(), r.UnreadByte())
	fmt.Println(r.Discard(1))
	fmt.Println(r.ReadRune())
	fmt.Println(r.UnreadRune(), r.UnreadRune())
	fmt.Println(r.ReadSlice(','))
	fmt.Println(r.ReadString('\n'))
	fmt.Println(r.ReadLine())
	fmt.Println(r.ReadBytes('\n'))
	var p [2]byte
	fmt.Println(r.Read(p[:]))
	fmt.Println(p)
	var out bytes.Buffer
	fmt.Println(r.WriteTo(&out))
	fmt.Println(out.String())
	// A CR at the buffer boundary must stay paired with the following LF.
	r.Reset(strings.NewReader("123456789abcdef\r\nnext"))
	fmt.Println(r.ReadLine())
	fmt.Println(r.ReadLine())
	fmt.Println(r.ReadLine())
	fmt.Println(r.ReadLine())
}
func output() {
	var a, b bytes.Buffer
	w := bufio.NewWriterSize(&a, 8)
	fmt.Println(w.Size(), w.Available())
	fmt.Println(w.Write(append(w.AvailableBuffer(), "one"...)))
	fmt.Println(w.WriteByte(' '))
	fmt.Println(w.WriteRune('猫'))
	fmt.Println(w.Buffered(), a.String())
	fmt.Println(w.WriteString(" more words"))
	fmt.Println(w.Flush(), a.String())
	w.Reset(&b)
	fmt.Println(w.ReadFrom(strings.NewReader("123456789")))
	fmt.Println(w.Flush(), b.String())
	rw := bufio.NewReadWriter(bufio.NewReader(&a), bufio.NewWriter(&b))
	fmt.Println(rw.ReadString(' '))
	fmt.Println(rw.WriteString("!"))
	fmt.Println(rw.Flush(), b.String())
}
func tokens() {
	data := []byte("aλ b\r\nx\xff")
	fmt.Println(bufio.ScanBytes(data, false))
	fmt.Println(bufio.ScanRunes(data[1:2], false))
	fmt.Println(bufio.ScanLines(data, false))
	fmt.Println(bufio.ScanWords(data, false))
	for _, split := range []bufio.SplitFunc{bufio.ScanBytes, bufio.ScanRunes, bufio.ScanLines, bufio.ScanWords} {
		s := bufio.NewScanner(bytes.NewReader(data))
		s.Buffer(make([]byte, 2), 20)
		s.Split(split)
		for s.Scan() {
			fmt.Printf("%q %v\n", s.Text(), s.Bytes())
		}
		fmt.Println(s.Err())
	}
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(make([]byte, 1), 4)
	fmt.Println(s.Scan(), s.Err())
}
func main() { input(); output(); tokens() }
