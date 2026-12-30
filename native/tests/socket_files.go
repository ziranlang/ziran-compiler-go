// Duplicating sockets must keep the new owner usable after closing the original.
package main

import (
	"net"
	"os"
	"syscall"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func stream() {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix"})
	must(err)
	addr := l.Addr().(*net.UnixAddr)
	f, err := l.File()
	must(err)
	must(l.Close())
	listener, err := net.FileListener(f)
	must(err)
	must(f.Close())
	println(listener.Addr().String() == addr.Name)
	c, err := net.DialUnix("unix", nil, addr)
	must(err)
	peer, err := listener.Accept()
	must(err)
	must(listener.Close())
	f, err = c.File()
	must(err)
	must(c.Close())
	conn, err := net.FileConn(f)
	must(err)
	must(f.Close())
	_, err = conn.Write([]byte("hello"))
	must(err)
	var data [8]byte
	n, err := peer.Read(data[:])
	must(err)
	println(conn.RemoteAddr().String() == addr.Name, string(data[:n]))
	must(conn.Close())
	must(peer.Close())
}

func packets() {
	a, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Net: "unixgram"})
	must(err)
	f, err := a.File()
	must(err)
	must(a.Close())
	conn, err := net.FilePacketConn(f)
	must(err)
	must(f.Close())
	b, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Net: "unixgram"})
	must(err)
	_, err = b.WriteTo([]byte("packet"), conn.LocalAddr())
	must(err)
	var data [8]byte
	n, addr, err := conn.ReadFrom(data[:])
	must(err)
	println(addr.String() == b.LocalAddr().String(), string(data[:n]))
	must(b.Close())
	must(conn.Close())
}

func descriptors() {
	var p [2]int
	must(syscall.Pipe(p[:]))
	defer syscall.Close(p[1])
	first, err := syscall.Dup(p[0])
	must(err)
	defer syscall.Close(first)
	second, err := syscall.Dup(p[1])
	must(err)
	defer syscall.Close(second)
	must(syscall.Dup2(first, first))
	println(syscall.Dup3(first, first, 0) == syscall.EINVAL)
	must(syscall.Dup2(first, second))
	syscall.CloseOnExec(second)
	must(syscall.Dup3(first, p[0], syscall.O_CLOEXEC))
	defer syscall.Close(p[0])
	_, err = syscall.Write(p[1], []byte("xyz"))
	must(err)
	var buf [1]byte
	for _, fd := range []int{p[0], first, second} {
		n, err := syscall.Read(fd, buf[:])
		must(err)
		println(n, string(buf[:n]))
	}
}

func main() {
	descriptors()
	stream()
	packets()
	r, w, err := os.Pipe()
	must(err)
	_, err = net.FileConn(r)
	println(err != nil)
	must(w.Close())
	must(r.Close())
	_, err = syscall.Dup(-1)
	println(err == syscall.EBADF)
}
