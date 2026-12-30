// Package os covers files, standard streams, arguments and the environment.
package os

import (
	"io"
	"syscall"
)

const DevNull = "/dev/null"
const supportsCloseOnExec = true

var (
	Stdin  = newFile(0, "/dev/stdin", kindNewFile, false)
	Stdout = newFile(1, "/dev/stdout", kindNewFile, false)
	Stderr = newFile(2, "/dev/stderr", kindNewFile, false)
	Args   = arguments()
)

func initFileSpace()
func init() { initFileSpace() }

func exit(code int)
func argument(i int) *string

func arguments() []string {
	var list []string
	for i := 0; ; i++ {
		s := argument(i)
		if s == nil {
			return list
		}
		list = append(list, *s)
	}
}

func (f *File) Name() string { return f.name }
func (f *File) Write(b []byte) (int, error) {
	if err := f.checkValid("write"); err != nil {
		return 0, err
	}
	n, err := f.write(b)
	if n < 0 {
		n = 0
	}
	if err != nil {
		return n, f.wrapErr("write", err)
	}
	if n != len(b) {
		return n, io.ErrShortWrite
	}
	return n, nil
}
func (f *File) WriteString(s string) (int, error) { return f.Write([]byte(s)) }

func Exit(code int)                        { exit(code) }
func Getenv(name string) string            { s, _ := LookupEnv(name); return s }
func LookupEnv(name string) (string, bool) { return syscall.Getenv(name) }

func Environ() []string { return syscall.Environ() }
func Clearenv()         { syscall.Clearenv() }
func Setenv(key, value string) error {
	if err := syscall.Setenv(key, value); err != nil {
		return &SyscallError{"setenv", err}
	}
	return nil
}
func Unsetenv(key string) error { return syscall.Unsetenv(key) }

func hostname(b []byte) int

func Hostname() (string, error) {
	// Leave space for the terminating NUL even at the Linux name limit.
	var buf [256]byte
	if n := hostname(buf[:]); n < 0 {
		return "", NewSyscallError("gethostname", syscall.Errno(-n))
	}
	for i, c := range buf {
		if c == 0 {
			return string(buf[:i]), nil
		}
	}
	return "", NewSyscallError("gethostname", syscall.ENAMETOOLONG)
}

func executablePath(b []byte) int

func Executable() (string, error) {
	for size := 256; ; size *= 2 {
		b := make([]byte, size)
		n := executablePath(b)
		if n < 0 {
			return "", NewSyscallError("executable", syscall.Errno(-n))
		}
		if n < size {
			return string(b[:n]), nil
		}
	}
}
