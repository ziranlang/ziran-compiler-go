package main

import (
	"runtime"
	"runtime/debug"
	"syscall"
)

func write(b []byte, flag *bool) {
	defer func() { *flag = true }()
	b[0] = 99
}

func check(b []byte) {
	var done bool
	defer func() {
		if _, ok := recover().(runtime.Error); !ok || !done {
			panic("fault recovery")
		}
	}()
	write(b, &done)
}

func main() {
	b, err := syscall.Mmap(-1, 0, syscall.Getpagesize(), syscall.PROT_READ, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		panic(err)
	}
	defer func() { println("unmap after recovery", syscall.Munmap(b) == nil) }()
	if debug.SetPanicOnFault(true) {
		panic("initial")
	}
	ch := make(chan bool)
	go func() { ch <- debug.SetPanicOnFault(false) }()
	if <-ch || !debug.SetPanicOnFault(true) {
		panic("goroutine setting")
	}
	check(b)
	check(b)
	if !debug.SetPanicOnFault(false) || b[0] != 0 {
		panic("restore")
	}
}
