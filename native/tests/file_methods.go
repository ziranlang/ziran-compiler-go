package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	dir, err := os.MkdirTemp("", "methods-*")
	must(err)
	defer os.RemoveAll(dir)
	r, err := os.OpenRoot(dir)
	must(err)
	defer r.Close()
	must(r.MkdirAll("a/b", 0700))
	f, err := r.Create("a/b/data")
	must(err)
	n, err := f.ReadFrom(strings.NewReader("abcdef"))
	must(err)
	must(f.Truncate(4))
	offset, err := f.Seek(0, io.SeekCurrent)
	must(err)
	println(n, offset, errors.Is(f.Truncate(-1), syscall.EINVAL))
	_, err = f.Seek(0, io.SeekStart)
	must(err)
	var b bytes.Buffer
	n, err = f.WriteTo(&b)
	must(err)
	println(n, b.String())
	// Both ends implement io.Copy fast paths. A transfer must not recurse.
	dst, err := r.Create("transfer")
	must(err)
	_, err = f.Seek(0, io.SeekStart)
	must(err)
	n, err = io.Copy(dst, f)
	must(err)
	must(dst.Close())
	copied, err := r.ReadFile("transfer")
	must(err)
	println(n, string(copied))
	must(f.Chmod(0600))
	must(f.Chown(-1, -1))
	info, err := f.Stat()
	must(err)
	println(info.Size(), info.Mode().Perm())
	fd := int(f.Fd())
	must(syscall.Ftruncate(fd, 3))
	must(syscall.Fchmod(fd, 0640))
	must(syscall.Fchown(fd, -1, -1))
	println(errors.Is(f.Chdir(), syscall.ENOTDIR))
	must(f.Close())
	println(errors.Is(f.Truncate(0), os.ErrClosed), errors.Is(f.Chmod(0600), os.ErrClosed), errors.Is(f.Chown(-1, -1), os.ErrClosed))
	println(syscall.Fchdir(-1) == syscall.EBADF, syscall.Ftruncate(-1, 1) == syscall.EBADF, syscall.Fchmod(-1, 0600) == syscall.EBADF, syscall.Fchown(-1, -1, -1) == syscall.EBADF)
	must(r.Symlink("a/b/data", "link"))
	link, err := r.Readlink("link")
	must(err)
	println(link)
	must(r.Chmod("a/b/data", 0600))
	must(r.Chown("a/b/data", -1, -1))
	must(r.Lchown("link", -1, -1))
	when := time.Unix(1680000000, 0)
	must(r.Chtimes("a/b/data", when, when))
	info, err = r.Stat("link")
	must(err)
	println(info.Mode().Perm(), info.ModTime().Equal(when))
	data, err := fs.ReadFile(r.FS(), "link")
	must(err)
	println(string(data))
	f, err = r.OpenFile("a/b/data", os.O_WRONLY|os.O_APPEND, 0)
	must(err)
	_, err = f.WriteString("!")
	must(err)
	must(f.Close())
	old, err := os.Open(".")
	must(err)
	defer old.Close()
	sub, err := r.Open("a/b")
	must(err)
	defer sub.Close()
	must(sub.Chdir())
	data, err = os.ReadFile("data")
	must(err)
	println(string(data))
	must(syscall.Fchdir(int(old.Fd())))
	err = r.Link("absent", "other")
	var le *os.LinkError
	if !errors.As(err, &le) {
		panic(err)
	}
	println(le.Error(), errors.Is(le.Unwrap(), os.ErrNotExist))
	se := os.NewSyscallError("read", syscall.ETIMEDOUT).(*os.SyscallError)
	println(se.Error(), se.Timeout(), se.Unwrap() == syscall.ETIMEDOUT)
}
