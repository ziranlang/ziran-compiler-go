package unix

import (
	"internal/bytealg"
	"syscall"
)

func readlinkAt(fd int, name string, buf []byte) int
func unlinkAt(fd int, name string, flags int) int
func linkAt(from int, old string, to int, name string, flags int) int
func symlinkAt(target string, fd int, name string) int

func invalid(name string) bool { return bytealg.IndexByteString(name, 0) >= 0 }

func result(n int) (int, error) {
	if n < 0 {
		return -1, syscall.Errno(-n)
	}
	return n, nil
}

func status(n int) error { _, err := result(n); return err }

func Openat(fd int, name string, flags int, perm uint32) (int, error) {
	return syscall.Openat(fd, name, flags, perm)
}

func Readlinkat(fd int, name string, b []byte) (int, error) {
	if invalid(name) {
		return -1, syscall.EINVAL
	}
	return result(readlinkAt(fd, name, b))
}

func Mkdirat(fd int, name string, perm uint32) error {
	return syscall.Mkdirat(fd, name, perm)
}

func Fchmodat(fd int, name string, mode uint32, flags int) error {
	return syscall.Fchmodat(fd, name, mode, flags)
}

func Unlinkat(fd int, name string, flags int) error {
	if invalid(name) {
		return syscall.EINVAL
	}
	return status(unlinkAt(fd, name, flags))
}

func Renameat(from int, old string, to int, name string) error {
	return syscall.Renameat(from, old, to, name)
}

func Linkat(from int, old string, to int, name string, flags int) error {
	if invalid(old) || invalid(name) {
		return syscall.EINVAL
	}
	return status(linkAt(from, old, to, name, flags))
}

func Symlinkat(target string, fd int, name string) error {
	if invalid(target) || invalid(name) {
		return syscall.EINVAL
	}
	return status(symlinkAt(target, fd, name))
}

func Fchownat(fd int, name string, uid, gid, flags int) error {
	return syscall.Fchownat(fd, name, uid, gid, flags)
}

func setTimesAt(fd int, name string, asec, ans, msec, mns int64, flags int, now bool) int
func Utimensat(fd int, name string, ts *[2]syscall.Timespec, flags int) error {
	if invalid(name) {
		return syscall.EINVAL
	}
	if ts == nil {
		return status(setTimesAt(fd, name, 0, 0, 0, 0, flags, true))
	}
	return status(setTimesAt(fd, name, ts[0].Sec, ts[0].Nsec, ts[1].Sec, ts[1].Nsec, flags, false))
}
