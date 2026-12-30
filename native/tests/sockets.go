package main

import (
	"syscall"
	"unsafe"
)

// Match the raw option entry points used by golang.org/x/net/internal/socket.
//
//go:linkname rawSet syscall.setsockopt
func rawSet(fd, level, opt int, value unsafe.Pointer, size uintptr) error

//go:linkname rawGet syscall.getsockopt
func rawGet(fd, level, opt int, value unsafe.Pointer, size *uint32) error

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	listener()
	datagrams()
	messages()
	batch()
	println(syscall.SOMAXCONN, syscall.IPPROTO_TCP, syscall.TCP_NODELAY, syscall.IP_TTL, syscall.IPV6_V6ONLY)
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	must(err)
	println(syscall.Listen(fd, 1) == syscall.EINVAL)
	must(syscall.Close(fd))
	for _, kind := range []int{syscall.SOCK_STREAM, syscall.SOCK_DGRAM, syscall.SOCK_SEQPACKET} {
		pair, err := syscall.Socketpair(syscall.AF_UNIX, kind|syscall.SOCK_NONBLOCK, 0)
		must(err)
		a, b := pair[0], pair[1]
		var raw int32
		size := uint32(unsafe.Sizeof(raw))
		must(rawSet(a, syscall.SOL_SOCKET, syscall.SO_KEEPALIVE, unsafe.Pointer(&raw), uintptr(size)))
		raw = -1
		must(rawGet(a, syscall.SOL_SOCKET, syscall.SO_KEEPALIVE, unsafe.Pointer(&raw), &size))
		println(raw, size, rawGet(-1, syscall.SOL_SOCKET, syscall.SO_TYPE, unsafe.Pointer(&raw), &size) == syscall.EBADF)
		typ, err := syscall.GetsockoptInt(a, syscall.SOL_SOCKET, syscall.SO_TYPE)
		must(err)
		must(syscall.SetsockoptInt(a, syscall.SOL_SOCKET, syscall.SO_KEEPALIVE, 1))
		value, err := syscall.GetsockoptInt(a, syscall.SOL_SOCKET, syscall.SO_KEEPALIVE)
		must(err)
		var buf [12]byte
		_, err = syscall.Read(b, buf[:])
		println(typ == kind, value, err == syscall.EAGAIN)
		n, err := syscall.Write(a, []byte("hello"))
		must(err)
		m, err := syscall.Read(b, buf[:])
		must(err)
		println(n, m, string(buf[:m]))
		if kind == syscall.SOCK_STREAM {
			must(syscall.Shutdown(a, syscall.SHUT_WR))
			n, err = syscall.Read(b, buf[:])
			println(n, err == nil)
			_, err = syscall.Write(b, []byte("ack"))
			must(err)
			m, err = syscall.Read(a, buf[:])
			must(err)
			println(string(buf[:m]))
		}
		must(syscall.Close(a))
		must(syscall.Close(b))
		_, err = syscall.GetsockoptInt(b, syscall.SOL_SOCKET, syscall.SO_TYPE)
		println(err == syscall.EBADF)
	}
}

func listener() {
	println(syscall.Bind(-1, &syscall.SockaddrInet4{Port: -1}) == syscall.EINVAL)
	println(syscall.Connect(-1, &syscall.SockaddrInet6{Port: 65536}) == syscall.EINVAL)
	server, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_NONBLOCK, 0)
	must(err)
	defer syscall.Close(server)
	must(syscall.Bind(server, &syscall.SockaddrUnix{}))
	addr, err := syscall.Getsockname(server)
	must(err)
	name := addr.(*syscall.SockaddrUnix).Name
	println(len(name) > 1, name[0] == '@')
	must(syscall.Listen(server, 1))
	_, _, err = syscall.Accept(server)
	println(err == syscall.EAGAIN)
	client, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	must(err)
	defer syscall.Close(client)
	must(syscall.Connect(client, addr))
	peer, err := syscall.Getpeername(client)
	must(err)
	println(peer.(*syscall.SockaddrUnix).Name == name)
	fd, _, err := syscall.Accept4(server, syscall.SOCK_CLOEXEC)
	must(err)
	defer syscall.Close(fd)
	_, err = syscall.Write(client, []byte("connected"))
	must(err)
	var b [16]byte
	n, err := syscall.Read(fd, b[:])
	must(err)
	println(string(b[:n]))
}

func datagrams() {
	var fd [2]int
	var addr [2]syscall.Sockaddr
	for i := range fd {
		var err error
		fd[i], err = syscall.Socket(syscall.AF_UNIX, syscall.SOCK_DGRAM|syscall.SOCK_NONBLOCK, 0)
		must(err)
		defer syscall.Close(fd[i])
		must(syscall.Bind(fd[i], &syscall.SockaddrUnix{}))
		addr[i], err = syscall.Getsockname(fd[i])
		must(err)
	}
	var b [4]byte
	must(syscall.Sendto(fd[0], []byte("hello"), 0, addr[1]))
	n, from, err := syscall.Recvfrom(fd[1], b[:], syscall.MSG_PEEK|syscall.MSG_TRUNC)
	must(err)
	println(n, string(b[:]), from.(*syscall.SockaddrUnix).Name == addr[0].(*syscall.SockaddrUnix).Name)
	n, _, err = syscall.Recvfrom(fd[1], b[:], 0)
	must(err)
	println(n, string(b[:n]))
	_, _, err = syscall.Recvfrom(fd[1], b[:], 0)
	println(err == syscall.EAGAIN)
	must(syscall.Sendto(fd[0], nil, 0, addr[1]))
	n, _, err = syscall.Recvfrom(fd[1], b[:], 0)
	println(n, err == nil)
}

func messages() {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM|syscall.SOCK_NONBLOCK, 0)
	must(err)
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	var buf [8]byte
	must(syscall.Sendmsg(pair[0], []byte("first"), nil, nil, 0))
	n, oob, flags, from, err := syscall.Recvmsg(pair[1], buf[:3], nil, 0)
	must(err)
	println(n, string(buf[:n]), oob, flags&syscall.MSG_TRUNC != 0, from == nil)
	n, err = syscall.SendmsgN(pair[0], []byte("second"), nil, nil, 0)
	must(err)
	println(n)
	for _, mode := range []int{syscall.MSG_PEEK, 0} {
		n, _, flags, _, err = syscall.Recvmsg(pair[1], buf[:], nil, mode)
		must(err)
		println(n, string(buf[:n]), flags)
	}
	must(syscall.Sendmsg(pair[0], nil, nil, nil, 0))
	n, _, _, _, err = syscall.Recvmsg(pair[1], buf[:], nil, 0)
	must(err)
	println(n)
	_, _, _, _, err = syscall.Recvmsg(pair[1], buf[:], nil, 0)
	println(err == syscall.EAGAIN)
}

type message struct {
	header syscall.Msghdr
	n      uint32
	_      [4]byte
}

func batch() {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM|syscall.SOCK_NONBLOCK, 0)
	must(err)
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	var messages [3]message
	var vec [3][2]syscall.Iovec
	var data [3][5]byte
	for i := range messages {
		vec[i][0] = syscall.Iovec{Base: &data[i][0], Len: 2}
		vec[i][1] = syscall.Iovec{Base: &data[i][2], Len: 3}
		messages[i].header = syscall.Msghdr{Iov: &vec[i][0], Iovlen: 2}
	}
	copy(data[0][:], "hello")
	copy(data[1][:], "world")
	// Go omits SYS_SENDMMSG on amd64. Linux numbers the call eight
	// past recvmmsg on amd64 and mips64le, and 269 on arm64.
	var n uintptr
	var code syscall.Errno
	if syscall.SYS_RECVMMSG == 243 {
		n, _, code = syscall.Syscall6(269, uintptr(pair[0]), uintptr(unsafe.Pointer(&messages[0])), 2, 0, 0, 0)
	} else {
		n, _, code = syscall.Syscall6(syscall.SYS_RECVMMSG+8, uintptr(pair[0]), uintptr(unsafe.Pointer(&messages[0])), 2, 0, 0, 0)
	}
	println(n, code == 0, messages[0].n, messages[1].n)
	data = [3][5]byte{}
	vec[1][1].Len = 1
	messages[2].n = 17
	for range 2 {
		n, _, code = syscall.Syscall6(syscall.SYS_RECVMMSG, uintptr(pair[1]), uintptr(unsafe.Pointer(&messages[0])), 3, syscall.MSG_DONTWAIT, 0, 0)
		println(int(n), code == syscall.EAGAIN, messages[0].n, messages[1].n, messages[2].n, messages[1].header.Flags&syscall.MSG_TRUNC != 0)
	}
	println(string(data[0][:]), string(data[1][:3]))
}
