// Compare syscall's Go conversions and the records supplied by the file provider.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"unsafe"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func panics(f func()) {
	defer func() { fmt.Println(recover()) }()
	f()
}

func arguments() {
	for _, args := range [][]string{nil, {""}, {"alpha", "", "β", "a=b"}, {"good", "\x00bad"}, {"last\x00"}} {
		vec, err := syscall.SlicePtrFromStrings(args)
		if err != nil {
			fmt.Println(vec == nil, err == syscall.EINVAL)
			panics(func() { syscall.StringSlicePtr(args) })
		} else {
			old := syscall.StringSlicePtr(args)
			runtime.GC()
			fmt.Println(len(vec), vec[len(args)] == nil, old[len(args)] == nil)
			for i, arg := range args {
				fmt.Println(unsafe.String(vec[i], len(arg)+1) == arg+"\x00", unsafe.String(old[i], len(arg)+1) == arg+"\x00")
			}
		}
		for _, arg := range args {
			data, err := syscall.ByteSliceFromString(arg)
			ptr, pe := syscall.BytePtrFromString(arg)
			if err != nil {
				fmt.Println(data == nil, ptr == nil, err == syscall.EINVAL, pe == err)
				panics(func() { syscall.StringBytePtr(arg) })
				panics(func() { syscall.StringByteSlice(arg) })
				continue
			}
			fmt.Println(bytes.Equal(data, syscall.StringByteSlice(arg)), string(data) == arg+"\x00", unsafe.String(ptr, len(data)) == unsafe.String(syscall.StringBytePtr(arg), len(data)))
		}
	}
}

func timestamps() {
	for _, ns := range []int64{-1 << 63, -1000000001, -1999, -1000, -1, 0, 1, 999, 1000, 999999999, 1<<63 - 1} {
		ts := syscall.NsecToTimespec(ns)
		tv := syscall.NsecToTimeval(ns)
		sec, nsec := ts.Unix()
		secs, nanos := tv.Unix()
		fmt.Println(sec, nsec, ts.Nano(), syscall.TimespecToNsec(ts), secs, nanos, tv.Nano(), syscall.TimevalToNsec(tv))
	}
}

func directory() {
	dir, err := os.MkdirTemp("", "go-dirents-")
	must(err)
	defer os.RemoveAll(dir)
	for _, name := range []string{"one", "two", "tres-三"} {
		must(os.WriteFile(filepath.Join(dir, name), nil, 0600))
	}
	for _, raw := range []bool{false, true} {
		fd, err := syscall.Open(dir, syscall.O_RDONLY, 0)
		must(err)
		var names []string
		buf := make([]byte, 4096)
		for {
			var n int
			if raw {
				n, err = syscall.Getdents(fd, buf)
			} else {
				n, err = syscall.ReadDirent(fd, buf)
			}
			must(err)
			if n == 0 {
				break
			}
			for data := buf[:n]; len(data) > 0; {
				used, count, next := syscall.ParseDirent(data, 1, names)
				if used <= 0 || count != len(next)-len(names) || count > 1 {
					panic("dirent progress")
				}
				data, names = data[used:], next
			}
		}
		must(syscall.Close(fd))
		slices.Sort(names)
		fmt.Println(names)
	}
	fmt.Println(syscall.ParseDirent([]byte{0, 1, 2}, -1, []string{"prefix"}))
}

func main() {
	arguments()
	timestamps()
	directory()
	for _, e := range []syscall.Errno{0, syscall.ENOSYS, syscall.ENOTSUP, syscall.EAGAIN, syscall.ETIMEDOUT, syscall.EPERM, syscall.EINTR, syscall.ENOENT, syscall.EEXIST, 9999, ^syscall.Errno(0)} {
		fmt.Println(e.Error(), e.Temporary(), e.Timeout(), e.Is(errors.ErrUnsupported), e.Is(os.ErrPermission), e.Is(os.ErrNotExist), e.Is(os.ErrExist))
	}
	for e := syscall.Errno(0); e <= 135; e++ {
		fmt.Println(e.Error())
	}
	for sig := syscall.Signal(-1); sig <= 65; sig++ {
		sig.Signal()
		fmt.Println(sig.String())
	}
	syscall.Clearenv()
	must(syscall.Setenv("ZIRAN_ARGUMENT", "a=b"))
	fmt.Println(syscall.Getenv("ZIRAN_ARGUMENT"))
	must(syscall.Unsetenv("ZIRAN_ARGUMENT"))
	fmt.Println(syscall.Getenv("ZIRAN_ARGUMENT"))
}
