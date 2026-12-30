package main

import (
	"errors"
	"os"
	"syscall"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	past := time.Unix(1, 0)
	var zero time.Time
	file, err := os.CreateTemp("", "deadlines-*")
	must(err)
	defer os.Remove(file.Name())
	println(file.SetDeadline(past) == os.ErrNoDeadline, file.SetReadDeadline(past) == os.ErrNoDeadline, file.SetWriteDeadline(past) == os.ErrNoDeadline)
	raw, err := file.SyscallConn()
	must(err)
	must(raw.Control(func(fd uintptr) {
		var st syscall.Stat_t
		must(syscall.Fstat(int(fd), &st))
		println(st.Mode&syscall.S_IFMT == syscall.S_IFREG)
	}))
	must(file.Close())
	println(raw.Control(func(uintptr) { panic("closed descriptor") }) != nil, file.SetDeadline(zero) != nil)
	r, w, err := os.Pipe()
	must(err)
	defer w.Close()
	must(r.SetDeadline(past))
	must(w.SetWriteDeadline(past))
	var b [4]byte
	n, err := r.Read(b[:])
	println(n, errors.Is(err, os.ErrDeadlineExceeded))
	n, err = w.Write([]byte("now"))
	println(n, errors.Is(err, os.ErrDeadlineExceeded))
	must(w.SetWriteDeadline(zero))
	must(r.SetDeadline(zero))
	must(r.SetReadDeadline(time.Now().Add(5 * time.Millisecond)))
	n, err = r.Read(b[:])
	println(n, errors.Is(err, os.ErrDeadlineExceeded))
	must(r.SetReadDeadline(zero))
	rawR, err := r.SyscallConn()
	must(err)
	rawW, err := w.SyscallConn()
	must(err)
	done := make(chan error, 1)
	go func() {
		time.Sleep(time.Millisecond)
		done <- rawW.Write(func(fd uintptr) bool {
			n, err := syscall.Write(int(fd), []byte("data"))
			must(err)
			return n == 4
		})
	}()
	must(rawR.Read(func(fd uintptr) bool {
		n, err = syscall.Read(int(fd), b[:])
		if err == syscall.EAGAIN {
			return false
		}
		must(err)
		return true
	}))
	must(<-done)
	println(n, string(b[:n]))
	go func() { time.Sleep(time.Millisecond); done <- r.SetReadDeadline(past) }()
	_, err = r.Read(b[:])
	must(<-done)
	println(errors.Is(err, os.ErrDeadlineExceeded))
	must(r.SetReadDeadline(zero))
	go func() { time.Sleep(time.Millisecond); _, err := w.WriteString("late"); done <- err }()
	n, err = r.Read(b[:])
	must(err)
	must(<-done)
	println(n, string(b[:n]))
	// Closing a pipe must release the goroutine blocked in Read.
	go func() { time.Sleep(time.Millisecond); done <- r.Close() }()
	_, err = r.Read(b[:])
	must(<-done)
	println(errors.Is(err, os.ErrClosed))
}
