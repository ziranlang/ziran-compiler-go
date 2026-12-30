// Run direct Linux file operations in a private directory. Compare observable
// contents and metadata, since inode numbers and credentials vary by provider.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	cwd, err := syscall.Getwd()
	must(err)
	current, err := os.Getwd()
	must(err)
	groups, err := syscall.Getgroups()
	must(err)
	osGroups, err := os.Getgroups()
	must(err)
	fmt.Println(cwd == current, syscall.Getpid() == os.Getpid(), slices.Equal(groups, osGroups))
	fmt.Println(syscall.Getuid() == os.Getuid(), syscall.Geteuid() == os.Geteuid(), syscall.Getegid() == os.Getegid())
	dir, err := os.MkdirTemp("", "go-syscall-")
	must(err)
	defer os.RemoveAll(dir)
	base, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	must(err)
	defer syscall.Close(base)
	left := filepath.Join(dir, "left")
	must(syscall.Mkdir(left, 0700))
	must(syscall.Mkdirat(base, "right", 0700))
	first := filepath.Join(left, "file")
	fd, err := syscall.Creat(first, 0600)
	must(err)
	n, err := syscall.Write(fd, []byte("hello"))
	must(err)
	must(syscall.Fsync(fd))
	must(syscall.Close(fd))
	fd, err = syscall.Openat(base, "left/file", syscall.O_RDWR, 0)
	must(err)
	defer syscall.Close(fd)
	offset, err := syscall.Seek(fd, 2, 0)
	must(err)
	m, err := syscall.Pwrite(fd, []byte("ZX"), 1)
	must(err)
	buf := make([]byte, 32)
	read, err := syscall.Pread(fd, buf, 0)
	must(err)
	at, err := syscall.Seek(fd, 0, 1)
	must(err)
	fmt.Println(n, m, offset, at, string(buf[:read]))
	must(syscall.Truncate(first, 4))
	must(syscall.Access(first, 0))
	must(syscall.Chmod(first, 0640))
	var stat, other syscall.Stat_t
	must(syscall.Stat(first, &stat))
	fmt.Println(stat.Size, stat.Mode&0777)
	must(syscall.Fchmodat(base, "left/file", 0600, 0))
	must(syscall.Fchownat(base, "left/file", -1, -1, 0))
	must(syscall.Chown(first, -1, -1))
	must(syscall.Renameat(base, "left/file", base, "right/moved"))
	name := filepath.Join(dir, "final")
	must(syscall.Rename(filepath.Join(dir, "right/moved"), name))
	must(syscall.Link(name, first))
	must(syscall.Stat(first, &other))
	fmt.Println(other.Ino == stat.Ino, other.Mode&0777, other.Nlink)
	link := filepath.Join(dir, "pointer")
	must(syscall.Symlink("final", link))
	must(syscall.Lchown(link, -1, -1))
	must(syscall.Lstat(link, &other))
	read, err = syscall.Readlink(link, buf[:3])
	must(err)
	fmt.Println(other.Mode&syscall.S_IFMT == syscall.S_IFLNK, string(buf[:read]))
	stamps := []syscall.Timeval{{Sec: 1700000000, Usec: 100}, {Sec: 1700000010, Usec: 123456}}
	must(syscall.Utimes(name, stamps))
	must(syscall.Stat(first, &stat))
	fmt.Println(stat.Mtim.Nano() == stamps[1].Nano())
	stamps[1].Sec++
	must(syscall.Futimesat(base, "final", stamps))
	must(syscall.Fstat(fd, &stat))
	fmt.Println(stat.Mtim.Nano() == stamps[1].Nano())
	ns := []syscall.Timespec{{Sec: 1700000012, Nsec: 1}, {Sec: 1700000013, Nsec: 345678901}}
	must(syscall.UtimesNano(name, ns))
	must(syscall.Stat(link, &stat))
	fmt.Println(stat.Mtim == ns[1], syscall.Utimes(name, nil) == syscall.EINVAL, syscall.Futimesat(base, "final", stamps[:1]) == syscall.EINVAL)
	stamps[0].Usec = 1000000
	fmt.Println(syscall.Utimes(name, stamps) == syscall.EINVAL)
	stamps[0].Usec = -1
	fmt.Println(syscall.Futimesat(base, "final", stamps) == syscall.EINVAL)
	_, err = syscall.Openat(base, "final\x00bad", syscall.O_RDONLY, 0)
	fmt.Println(err == syscall.EINVAL, syscall.Renameat(base, "final", base, "bad\x00name") == syscall.EINVAL, syscall.Access(name+"\x00bad", 0) == syscall.EINVAL)
}
