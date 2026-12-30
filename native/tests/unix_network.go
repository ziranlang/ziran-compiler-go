// Use kernel-assigned abstract addresses so parallel runs have independent sockets.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func control(c syscall.RawConn, err error) {
	must(err)
	must(c.Control(func(fd uintptr) { println(int(fd) >= 0) }))
}

func streams(ctx context.Context) {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix"})
	must(err)
	l.SetUnlinkOnClose(false)
	control(l.SyscallConn())
	addr := l.Addr().(*net.UnixAddr)
	println(addr.Network(), len(addr.Name) > 1 && addr.Name[0] == '@')
	must(l.SetDeadline(time.Unix(1, 0)))
	_, err = l.Accept()
	println(err.(net.Error).Timeout())
	must(l.SetDeadline(time.Time{}))
	var d net.Dialer
	d.SetMultipathTCP(false)
	println(d.MultipathTCP())
	for i := range 6 {
		var client net.Conn
		switch i {
		case 0:
			client, err = net.DialUnix("unix", nil, addr)
		case 1:
			client, err = d.DialUnix(ctx, "unix", nil, addr)
		case 2:
			client, err = net.Dial("unix", addr.Name)
		case 3:
			client, err = net.DialTimeout("unix", addr.Name, 5*time.Second)
		case 4:
			client, err = d.Dial("unix", addr.Name)
		case 5:
			client, err = d.DialContext(ctx, "unix", addr.Name)
		}
		must(err)
		server, err := l.AcceptUnix()
		must(err)
		control(server.SyscallConn())
		_, err = client.Write([]byte("stream"))
		must(err)
		must(client.(*net.UnixConn).CloseWrite())
		b, err := io.ReadAll(server)
		must(err)
		println(i, string(b))
		must(server.CloseRead())
		must(server.Close())
		must(client.Close())
	}
	must(l.Close())
	var config net.ListenConfig
	config.SetMultipathTCP(false)
	println(config.MultipathTCP())
	for i := range 2 {
		var listener net.Listener
		if i == 0 {
			listener, err = net.Listen("unix", addr.Name)
		} else {
			listener, err = config.Listen(ctx, "unix", addr.Name)
		}
		must(err)
		must(listener.Close())
	}
}

func packets(ctx context.Context) {
	a, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Net: "unixgram"})
	must(err)
	b, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Net: "unixgram"})
	must(err)
	target := b.LocalAddr().(*net.UnixAddr)
	data := []byte("packet")
	var buf [32]byte
	_, err = a.WriteTo(data, target)
	must(err)
	n, from, err := b.ReadFrom(buf[:])
	must(err)
	println(string(buf[:n]), from.String() == a.LocalAddr().String())
	_, err = a.WriteToUnix(data, target)
	must(err)
	n, sender, err := b.ReadFromUnix(buf[:])
	must(err)
	println(string(buf[:n]), sender.Name == a.LocalAddr().String())
	_, m, err := a.WriteMsgUnix(data, nil, target)
	must(err)
	n, oob, flags, sender, err := b.ReadMsgUnix(buf[:], nil)
	must(err)
	println(string(buf[:n]), m, oob, flags, sender.Name == a.LocalAddr().String())
	_, _, err = a.WriteMsgUnix(data, nil, target)
	must(err)
	n, _, flags, sender, err = b.ReadMsgUnix(buf[:3], nil)
	must(err)
	println(n, string(buf[:n]), flags&syscall.MSG_TRUNC != 0, sender.Name == a.LocalAddr().String())
	must(a.Close())
	must(b.Close())
	p, err := net.ListenPacket("unixgram", target.Name)
	must(err)
	must(p.Close())
	var config net.ListenConfig
	p, err = config.ListenPacket(ctx, "unixgram", target.Name)
	must(err)
	must(p.Close())
}

func addresses(ctx context.Context) {
	const host = "127.0.0.1"
	fmt.Println(net.ResolveTCPAddr("tcp", host+":8080"))
	fmt.Println(net.ResolveUDPAddr("udp", "[::1]:53"))
	fmt.Println(net.ResolveIPAddr("ip", host))
	fmt.Println(net.LookupHost(host))
	fmt.Println(net.LookupIP(host))
	fmt.Println(net.LookupPort("tcp", "8080"))
	var r net.Resolver
	fmt.Println(r.LookupHost(ctx, host))
	fmt.Println(r.LookupIP(ctx, "ip4", host))
	fmt.Println(r.LookupIPAddr(ctx, host))
	fmt.Println(r.LookupNetIP(ctx, "ip6", "::1"))
	fmt.Println(r.LookupPort(ctx, "udp", "5353"))
}

func main() {
	ctx := context.Background()
	streams(ctx)
	packets(ctx)
	addresses(ctx)
}
