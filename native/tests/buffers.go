package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func buffers() {
	var b bytes.Buffer
	b.Grow(40)
	fmt.Println(b.Cap() >= 40, b.Available() >= 40)
	fmt.Println(b.Write(append(b.AvailableBuffer(), "ab"...)))
	fmt.Println(b.WriteByte(':'))
	fmt.Println(b.WriteRune('猫'))
	fmt.Println(b.WriteString("!end"))
	fmt.Println(b.Peek(2))
	fmt.Println(b.Peek(99))
	fmt.Println(b.Next(2))
	fmt.Println(b.ReadByte())
	fmt.Println(b.UnreadByte(), b.UnreadByte())
	fmt.Println(b.ReadBytes(':'))
	fmt.Println(b.ReadRune())
	fmt.Println(b.UnreadRune(), b.UnreadRune())
	fmt.Println(b.ReadString('!'))
	b.Truncate(2)
	fmt.Println(b.ReadFrom(strings.NewReader("ding")))
	p := make([]byte, 2)
	fmt.Println(b.Read(p))
	fmt.Println(string(p))
	var s strings.Builder
	s.Grow(40)
	fmt.Println(s.Cap() >= 40, s.Len())
	fmt.Println(b.WriteTo(&s))
	fmt.Println(s.WriteByte(' '))
	fmt.Println(s.WriteRune('λ'))
	fmt.Println(s.Write([]byte("!")))
	fmt.Println(s.WriteString(" -> "))
	fmt.Println(strings.NewReplacer("one", "1", "two", "2").WriteString(&s, "one + two"))
	first := s.String()
	s.Reset()
	fmt.Println(first, s.Len(), s.String())
	// Exercise both reader implementations on a multibyte rune and invalid UTF-8.
	const text = "|猫\xffdata"
	br := bytes.NewReader([]byte(text))
	fmt.Println(br.ReadByte())
	fmt.Println(br.UnreadByte())
	fmt.Println(br.ReadByte())
	fmt.Println(br.ReadRune())
	fmt.Println(br.UnreadRune())
	fmt.Println(br.WriteTo(&b))
	sr := strings.NewReader(text)
	fmt.Println(sr.ReadByte())
	fmt.Println(sr.UnreadByte())
	fmt.Println(sr.ReadByte())
	fmt.Println(sr.ReadRune())
	fmt.Println(sr.UnreadRune())
	fmt.Println(sr.WriteTo(&s))
	fmt.Println(b.Bytes(), []byte(s.String()))
}

type destination []byte

func (d destination) WriteAt(p []byte, off int64) (int, error) { return copy(d[off:], p), nil }
func streams() {
	data := destination("......")
	w := io.NewOffsetWriter(data, 1)
	fmt.Println(w.Seek(2, io.SeekStart))
	fmt.Println(w.Write([]byte("hi")))
	fmt.Println(w.Seek(-3, io.SeekCurrent))
	fmt.Println(w.Write([]byte("!")))
	fmt.Println(string(data))
	p := make([]byte, 6)
	limit := io.LimitedReader{R: bytes.NewReader(data), N: 4}
	fmt.Println(limit.Read(p))
	fmt.Println(p, limit.N)
	fmt.Println(limit.Read(p))
	r, writer := io.Pipe()
	done := make(chan error)
	go func() {
		_, e := writer.Write([]byte("pipe"))
		if e != nil {
			panic(e)
		}
		done <- writer.CloseWithError(errors.New("stopped"))
	}()
	n, e := r.Read(p)
	fmt.Println(n, e, string(p[:n]))
	fmt.Println(r.Read(p))
	fmt.Println(<-done, r.CloseWithError(nil))
	r, writer = io.Pipe()
	fmt.Println(r.CloseWithError(errors.New("gone")))
	fmt.Println(writer.Write(p))
	fmt.Println(writer.Close())
}
func convert() {
	var b bytes.Buffer
	payload := []byte("A long line of text\x00\xff")
	fmt.Println(hex.NewEncoder(&b).Write(payload))
	fmt.Println(b.String())
	fmt.Println(io.ReadAll(hex.NewDecoder(&b)))
	dump := hex.Dumper(&b)
	fmt.Println(dump.Write(payload[:5]))
	fmt.Println(dump.Write(payload[5:]))
	fmt.Println(dump.Close(), b.String() == hex.Dump(payload), b.String())
	for _, v := range []string{"bad", "256"} {
		_, err := strconv.ParseUint(v, 10, 8)
		num := err.(*strconv.NumError)
		fmt.Println(num.Error(), num.Unwrap() == strconv.ErrRange)
	}
}
func main() { buffers(); streams(); convert() }
