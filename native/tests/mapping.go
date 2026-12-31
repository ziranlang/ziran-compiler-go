package main

import (
	"os"
	"syscall"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func atBoundary(x []byte) {
	defer func() { println(recover() != nil) }()
	println(uint16(x[0]) | uint16(x[1])<<8)
}

func main() {
	p := syscall.Getpagesize()
	const flags = syscall.MAP_PRIVATE | syscall.MAP_ANON
	const rw = syscall.PROT_READ | syscall.PROT_WRITE
	for _, n := range []int{0, -1} {
		b, err := syscall.Mmap(-1, 0, n, rw, flags)
		println(b == nil, err == syscall.EINVAL)
	}
	_, err := syscall.Mmap(-1, 1, p, rw, flags)
	println(err == syscall.EINVAL)
	b, err := syscall.Mmap(-1, 0, 2*p, rw, flags)
	check(err)
	println(len(b) == 2*p, cap(b) == len(b), b[p])
	b[p-1], b[p] = 41, 42
	check(syscall.Mprotect(b[p:], syscall.PROT_NONE))
	atBoundary(b[p-1 : p])
	check(syscall.Mprotect(b[p:], syscall.PROT_READ))
	println(b[p-1], b[p])
	for _, bad := range [][]byte{nil, b[:p], b[:p:p], b[p:], make([]byte, p)} {
		println(syscall.Munmap(bad) == syscall.EINVAL)
	}
	check(syscall.Munmap(b))
	println(syscall.Munmap(b) == syscall.EINVAL)
	f, err := os.CreateTemp(".", "mapping-*")
	check(err)
	defer os.Remove(f.Name())
	_, err = f.WriteAt([]byte("hello"), int64(p))
	check(err)
	pos, err := f.Seek(0, 1)
	check(err)
	println(pos)
	_, err = f.WriteAt([]byte("x"), -1)
	println(err != nil)
	data, err := syscall.Mmap(int(f.Fd()), int64(p), 5, rw, syscall.MAP_FILE|syscall.MAP_PRIVATE)
	check(err)
	check(f.Close())
	println(string(data))
	data[0] = 'y'
	check(syscall.Munmap(data))
	contents, err := os.ReadFile(f.Name())
	check(err)
	println(string(contents[p:]))
}
