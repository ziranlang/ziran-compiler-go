package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
)

func addresses() {
	for _, text := range []string{"0.0.0.0", "127.0.0.1", "172.20.1.2", "169.254.1.2", "224.0.0.1", "::", "::1", "::ffff:192.0.2.1", "2001:db8::1234", "fc00::1", "ff01::1", "ff02::1", "not an IP"} {
		ip := net.ParseIP(text)
		fmt.Println(ip.String(), []byte(ip.To4()), []byte(ip.To16()), ip.DefaultMask())
		fmt.Println(ip.IsGlobalUnicast(), ip.IsInterfaceLocalMulticast(), ip.IsLinkLocalMulticast(), ip.IsLinkLocalUnicast(), ip.IsLoopback(), ip.IsMulticast(), ip.IsPrivate(), ip.IsUnspecified())
		b, err := ip.MarshalText()
		var back net.IP
		fmt.Println(string(b), err, back.UnmarshalText(b), back.Equal(ip))
		fmt.Println(ip.AppendText([]byte("addr=")))
	}
	for _, s := range []string{"192.0.2.77/24", "2001:db8::125/64", "10.0.0.1/33"} {
		ip, n, e := net.ParseCIDR(s)
		if e != nil {
			fmt.Println(e)
			continue
		}
		ones, bits := n.Mask.Size()
		fmt.Println(ones, bits, n.Mask.String(), net.CIDRMask(ones, bits).String(), n.String(), n.Network(), n.Contains(ip), n.Contains(net.IPv4(10, 1, 2, 3)))
	}
	fmt.Println(net.IPv4(192, 0, 2, 77).Mask(net.IPv4Mask(255, 255, 255, 0)))
	mac, e := net.ParseMAC("02-12-34-56-78-9a")
	fmt.Println(mac.String(), e, (net.FlagUp | net.FlagLoopback).String())
	host := net.JoinHostPort("fe80::1%eth0", "8000")
	fmt.Println(net.SplitHostPort(host))
	fmt.Println(net.SplitHostPort("::1:23"))
	a := &net.IPAddr{IP: net.ParseIP("fe80::1"), Zone: "eth0"}
	fmt.Println(a.Network(), a.String())
	tcp := &net.TCPAddr{IP: a.IP, Zone: a.Zone, Port: 8080}
	fmt.Println(tcp.Network(), tcp.String(), net.TCPAddrFromAddrPort(tcp.AddrPort()).String())
	udp := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5353}
	fmt.Println(udp.Network(), udp.String(), net.UDPAddrFromAddrPort(udp.AddrPort()).String())
	unix, e := net.ResolveUnixAddr("unixgram", "@test")
	fmt.Println(unix.Network(), unix.String(), e)
}

func failures() {
	a := &net.AddrError{Err: "missing port", Addr: "::1"}
	fmt.Println(a.Error(), a.Timeout(), a.Temporary())
	invalid := net.InvalidAddrError("empty address")
	fmt.Println(invalid.Error(), invalid.Timeout(), invalid.Temporary())
	network := net.UnknownNetworkError("other")
	fmt.Println(network.Error(), network.Timeout(), network.Temporary())
	parse := &net.ParseError{Type: "IP", Text: "x"}
	fmt.Println(parse.Error(), parse.Timeout(), parse.Temporary())
	dns := &net.DNSError{Err: "timeout", Name: "example", IsTimeout: true, UnwrapErr: context.DeadlineExceeded}
	fmt.Println(dns.Error(), dns.Timeout(), dns.Temporary(), dns.Unwrap())
	config := &net.DNSConfigError{Err: errors.New("unavailable")}
	fmt.Println(config.Error(), config.Timeout(), config.Temporary(), config.Unwrap())
	op := &net.OpError{Op: "read", Net: "tcp", Err: dns}
	fmt.Println(op.Error(), op.Timeout(), op.Temporary(), op.Unwrap())
}
func pipe() {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	done := make(chan error)
	go func() { defer close(done); _, err := a.Write([]byte("payload")); done <- err }()
	var data [7]byte
	n, e := io.ReadFull(b, data[:])
	fmt.Println(n, e, string(data[:]), <-done)
	chunks := net.Buffers{[]byte("one"), nil, []byte("two"), []byte("three")}
	fmt.Println(chunks.Read(data[:4]))
	var out bytes.Buffer
	fmt.Println(chunks.WriteTo(&out))
	fmt.Println(string(data[:4]), out.String(), len(chunks))
}
func main() { addresses(); failures(); pipe() }
