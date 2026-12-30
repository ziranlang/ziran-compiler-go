package syscall

// Directory-relative operations use the same C99 descriptors as os.Root.
const _AT_FDCWD = -100

func openAt(fd int, name string, flags int, perm uint32) int
func mkdirAt(fd int, name string, perm uint32) int
func chmodAt(fd int, name string, mode uint32, flags int) int
func renameAt(from int, old string, to int, name string) int
func readlinkAt(fd int, name string, buf []byte) int
func linkAt(from int, old string, to int, name string, flags int) int
func symlinkAt(target string, fd int, name string) int
func setTimesAt(fd int, name string, asec, ans, msec, mns int64, flags int, now bool) int

func Openat(fd int, name string, flags int, perm uint32) (int, error) {
	if containsByte(name, 0) {
		return -1, EINVAL
	}
	return check(openAt(fd, name, flags, perm))
}

func Mkdirat(fd int, name string, perm uint32) error {
	if containsByte(name, 0) {
		return EINVAL
	}
	_, err := check(mkdirAt(fd, name, perm))
	return err
}

func Fchmodat(fd int, name string, mode uint32, flags int) error {
	if containsByte(name, 0) {
		return EINVAL
	}
	_, err := check(chmodAt(fd, name, mode, flags))
	return err
}

func Renameat(from int, old string, to int, name string) error {
	if containsByte(old, 0) || containsByte(name, 0) {
		return EINVAL
	}
	_, err := check(renameAt(from, old, to, name))
	return err
}

func readlinkat(fd int, name string, buf []byte) (int, error) {
	if containsByte(name, 0) {
		return -1, EINVAL
	}
	return check(readlinkAt(fd, name, buf))
}

func linkat(from int, old string, to int, name string, flags int) error {
	if containsByte(old, 0) || containsByte(name, 0) {
		return EINVAL
	}
	_, err := check(linkAt(from, old, to, name, flags))
	return err
}

func symlinkat(target string, fd int, name string) error {
	if containsByte(target, 0) || containsByte(name, 0) {
		return EINVAL
	}
	_, err := check(symlinkAt(target, fd, name))
	return err
}

func Utimes(path string, tv []Timeval) error { return Futimesat(_AT_FDCWD, path, tv) }

func Futimesat(fd int, path string, tv []Timeval) error {
	if len(tv) != 2 || containsByte(path, 0) {
		return EINVAL
	}
	// Validate microseconds before converting. Overflow could otherwise turn
	// an invalid timestamp into a valid nanosecond count or UTIME_OMIT.
	for _, t := range tv {
		if t.Usec < 0 || t.Usec >= 1e6 {
			return EINVAL
		}
	}
	_, err := check(setTimesAt(fd, path, tv[0].Sec, tv[0].Usec*1000, tv[1].Sec, tv[1].Usec*1000, 0, false))
	return err
}
