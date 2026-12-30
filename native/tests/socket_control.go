package main

import "syscall"

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func codecs() {
	var msg syscall.Msghdr
	msg.SetControllen(syscall.CmsgSpace(4))
	var header syscall.Cmsghdr
	header.SetLen(syscall.CmsgLen(4))
	println(msg.Controllen, header.Len)
	creds := syscall.Ucred{Pid: int32(syscall.Getpid()), Uid: uint32(syscall.Getuid()), Gid: uint32(syscall.Getgid())}
	rights := syscall.UnixRights(3, 5)
	control := append(rights, syscall.UnixCredentials(&creds)...)
	msgs, err := syscall.ParseSocketControlMessage(control)
	must(err)
	fds, err := syscall.ParseUnixRights(&msgs[0])
	must(err)
	got, err := syscall.ParseUnixCredentials(&msgs[1])
	must(err)
	println(len(msgs), len(fds), fds[0], fds[1], *got == creds)
	_, err = syscall.ParseUnixRights(&msgs[1])
	println(err == syscall.EINVAL)
	_, err = syscall.ParseUnixCredentials(&msgs[0])
	println(err == syscall.EINVAL)
	_, err = syscall.ParseSocketControlMessage(rights[:len(rights)-1])
	println(err == syscall.EINVAL)
}

// Close the original read end before receiving. The queued message must
// retain the pipe, even if the receiver can take only one of the descriptors.
func transfer(kind, capacity int) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, kind|syscall.SOCK_NONBLOCK, 0)
	must(err)
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	var pipe [2]int
	must(syscall.Pipe(pipe[:]))
	defer syscall.Close(pipe[1])
	rights := syscall.UnixRights(pipe[0])
	control := append(rights, rights...)
	must(syscall.Sendmsg(pair[0], []byte("r"), control, nil, 0))
	must(syscall.Close(pipe[0]))
	var buf [8]byte
	oob := make([]byte, capacity)
	n, count, flags, _, err := syscall.Recvmsg(pair[1], buf[:], oob, syscall.MSG_CMSG_CLOEXEC)
	must(err)
	println(n, string(buf[:n]), count, flags&syscall.MSG_CTRUNC != 0)
	messages, err := syscall.ParseSocketControlMessage(oob[:count])
	must(err)
	for i := range messages {
		fds, err := syscall.ParseUnixRights(&messages[i])
		must(err)
		println(len(fds))
		for _, fd := range fds {
			_, err = syscall.Write(pipe[1], []byte("live"))
			must(err)
			n, err := syscall.Read(fd, buf[:])
			must(err)
			println(string(buf[:n]))
			must(syscall.Close(fd))
		}
	}
}

func single() {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM|syscall.SOCK_NONBLOCK, 0)
	must(err)
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	var pipe [2]int
	must(syscall.Pipe(pipe[:]))
	defer syscall.Close(pipe[0])
	defer syscall.Close(pipe[1])
	bad := make([]byte, syscall.CmsgLen(0))
	println(syscall.Sendmsg(pair[0], []byte("bad"), bad, nil, 0) == syscall.EINVAL)
	println(syscall.Sendmsg(pair[0], []byte("bad"), syscall.UnixRights(-1), nil, 0) == syscall.EBADF)
	control := syscall.UnixRights(pipe[0])
	must(syscall.Sendmsg(pair[0], []byte("d"), control[:syscall.CmsgLen(4)], nil, 0))
	var buf [8]byte
	for _, action := range []int{syscall.MSG_PEEK, 0} {
		oob := make([]byte, syscall.CmsgSpace(4))
		n, count, flags, _, err := syscall.Recvmsg(pair[1], buf[:], oob, action)
		must(err)
		println(n, string(buf[:n]), count, flags&syscall.MSG_CTRUNC != 0)
		messages, err := syscall.ParseSocketControlMessage(oob[:count])
		must(err)
		fds, err := syscall.ParseUnixRights(&messages[0])
		must(err)
		must(syscall.Close(fds[0]))
	}
	must(syscall.Sendmsg(pair[0], []byte("plain"), nil, nil, 0))
	n, count, flags, _, err := syscall.Recvmsg(pair[1], buf[:], control, 0)
	must(err)
	println(string(buf[:n]), count, flags)
}

func main() {
	codecs()
	single()
	for _, kind := range []int{syscall.SOCK_DGRAM, syscall.SOCK_STREAM} {
		for _, capacity := range []int{0, syscall.CmsgLen(0), syscall.CmsgLen(4), syscall.CmsgSpace(8)} {
			transfer(kind, capacity)
		}
	}
}
