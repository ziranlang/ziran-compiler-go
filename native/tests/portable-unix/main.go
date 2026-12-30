package main

import (
	"syscall"

	"golang.org/x/sys/unix"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
	must(err)
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	kind, err := unix.GetsockoptInt(pair[0], unix.SOL_SOCKET, unix.SO_TYPE)
	must(err)
	if kind != unix.SOCK_DGRAM {
		panic("wrong socket type")
	}
	_, err = unix.GetsockoptInt(-1, unix.SOL_SOCKET, unix.SO_TYPE)
	if err != unix.EBADF {
		panic("bad descriptor")
	}
	must(unix.Sendmsg(pair[0], []byte("hello"), nil, nil, 0))
	var buf [16]byte
	n, _, _, _, err := unix.Recvmsg(pair[1], buf[:], nil, 0)
	must(err)
	if string(buf[:n]) != "hello" {
		panic("message mismatch")
	}
	_, _, _, _, err = unix.Recvmsg(pair[1], buf[:], nil, unix.MSG_DONTWAIT)
	if err != unix.EAGAIN {
		panic("empty queue")
	}
	data, err := unix.Mmap(-1, 0, 4096, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON)
	must(err)
	data[4095] = 42
	data, err = unix.Mremap(data, 8192, unix.MREMAP_MAYMOVE)
	must(err)
	if data[4095] != 42 || data[4096] != 0 {
		panic("remap mismatch")
	}
	must(unix.Munmap(data))
	println("socket messages, options and mappings passed")
}
