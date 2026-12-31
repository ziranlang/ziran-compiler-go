package syscall

import (
	"sync"
	"unsafe"
)

// The C99 descriptor ABI uses Linux mapping flags. In particular MAP_ANON
// differs on the architecture used to select generic Go sources.
const (
	PROT_NONE     = 0
	PROT_READ     = 1
	PROT_WRITE    = 2
	PROT_EXEC     = 4
	MAP_FILE      = 0
	MAP_SHARED    = 1
	MAP_PRIVATE   = 2
	MAP_FIXED     = 16
	MAP_ANONYMOUS = 32
	MAP_ANON      = MAP_ANONYMOUS
)

func mapMemory(hint unsafe.Pointer, fd int, offset int64, length, prot, flags int, result *unsafe.Pointer) int
func unmapMemory(address unsafe.Pointer, size uintptr) int
func protectMemory(data []byte, prot int) int

// Only a complete mapping returned by Mmap may be passed to Munmap. Keep
// the exact length, since the system rounds lengths up to a page boundary.
var mappings struct {
	sync.Mutex
	active map[*byte]int
}

func Mmap(fd int, offset int64, length, prot, flags int) ([]byte, error) {
	if length <= 0 {
		return nil, EINVAL
	}
	var base unsafe.Pointer
	if _, err := check(mapMemory(nil, fd, offset, length, prot, flags, &base)); err != nil {
		return nil, err
	}
	b := unsafe.Slice((*byte)(base), length)
	mappings.Lock()
	if mappings.active == nil {
		mappings.active = make(map[*byte]int)
	}
	mappings.active[&b[0]] = length
	mappings.Unlock()
	return b, nil
}

func Munmap(data []byte) error {
	if len(data) == 0 || len(data) != cap(data) {
		return EINVAL
	}
	mappings.Lock()
	defer mappings.Unlock()
	base := &data[0]
	if mappings.active[base] != len(data) {
		return EINVAL
	}
	if _, err := check(unmapMemory(unsafe.Pointer(base), uintptr(len(data)))); err != nil {
		return err
	}
	delete(mappings.active, base)
	return nil
}

func Mprotect(data []byte, prot int) error {
	if len(data) == 0 {
		return EINVAL
	}
	_, err := check(protectMemory(data, prot))
	return err
}
