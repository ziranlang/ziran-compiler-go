package syscall

import "unsafe"

// The compiler selects one entry point per supported constant trap. Preserve
// the Linux result tuple and pass pointer-sized arguments to the C99 ABI.
func rawResult(n int) (uintptr, uintptr, Errno) {
	if n < 0 {
		return ^uintptr(0), 0, Errno(-n)
	}
	return uintptr(n), 0, 0
}

func rawSendmsg(_, fd, msg, flags uintptr) (uintptr, uintptr, Errno) {
	return rawResult(transferMessage(true, int(fd), (*Msghdr)(unsafe.Pointer(msg)), int(flags)))
}

func rawRecvmsg(_, fd, msg, flags uintptr) (uintptr, uintptr, Errno) {
	return rawResult(transferMessage(false, int(fd), (*Msghdr)(unsafe.Pointer(msg)), int(flags)))
}

func rawGetsockopt(_, fd, level, option, value, size, _ uintptr) (uintptr, uintptr, Errno) {
	return rawResult(getOption(int(fd), int(level), int(option), unsafe.Pointer(value), (*uint32)(unsafe.Pointer(size))))
}

func remapMemory(address unsafe.Pointer, oldSize, newSize uintptr, flags int, target unsafe.Pointer, result *unsafe.Pointer) int

func rawMunmap(_, address, size, _ uintptr) (uintptr, uintptr, Errno) {
	return rawResult(unmapMemory(unsafe.Pointer(address), size))
}

func rawMmap(_, hint, size, prot, flags, fd, offset uintptr) (uintptr, uintptr, Errno) {
	var result unsafe.Pointer
	if n := mapMemory(unsafe.Pointer(hint), int(fd), int64(offset), int(size), int(prot), int(flags), &result); n < 0 {
		return rawResult(n)
	}
	return uintptr(result), 0, 0
}

func rawMremap(_, address, oldSize, newSize, flags, target, _ uintptr) (uintptr, uintptr, Errno) {
	var result unsafe.Pointer
	if n := remapMemory(unsafe.Pointer(address), oldSize, newSize, int(flags), unsafe.Pointer(target), &result); n < 0 {
		return rawResult(n)
	}
	return uintptr(result), 0, 0
}
