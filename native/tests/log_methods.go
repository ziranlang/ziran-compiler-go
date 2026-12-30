package main

import (
	"bytes"
	"fmt"
	"log"
)

func capture(f func()) {
	defer func() { fmt.Printf("%q\n", recover()) }()
	f()
}
func main() {
	var b bytes.Buffer
	l := log.New(&b, "old ", log.Lmsgprefix)
	fmt.Println(l.Prefix(), l.Flags())
	l.SetPrefix("new ")
	capture(func() { l.Panic("plain", 1) })
	capture(func() { l.Panicf("formatted %d", 2) })
	capture(func() { l.Panicln("line", 3) })
	fmt.Printf("%q\n", b.String())
}
