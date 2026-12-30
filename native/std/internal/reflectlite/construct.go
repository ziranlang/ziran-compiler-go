package reflectlite

import "unsafe"

// The compiler emits a nil-terminated list of unnamed types. Equality of
// interfaces and type assertions both rely on sharing the same descriptor.
func compiledType(i int) unsafe.Pointer

func compiled(t *rtype) *rtype {
	for i := 0; ; i++ {
		old := (*rtype)(compiledType(i))
		if old == nil || sameShape(old, t, true) {
			return old
		}
	}
}

const maxSize = int(^uint(0) >> 1)

func ArrayOf(n int, elem Type, name string) Type {
	e := elem.common()
	if n < 0 {
		panic("reflect: negative length passed to ArrayOf")
	}
	if e.size > 0 && n > maxSize/e.size {
		panic("reflect.ArrayOf: array size would exceed virtual address space")
	}
	return makeType(madeKey{Array, e, nil, n}, &rtype{name: name, kind: 9, elem: e, length: n, size: n * e.size})
}

// The spelling alone cannot distinguish unexported fields or named field
// types from different packages with the same package name.
var structs = map[string][]*rtype{}

func StructOf(fields []StructField, name string) Type {
	const overflow = "reflect.StructOf: struct size would exceed virtual address space"
	align := func(n, a int) int {
		if n > maxSize-(a-1) {
			panic(overflow)
		}
		return (n + a - 1) & -a
	}
	fs := make([]field, len(fields))
	t := &rtype{name: name, kind: 8, reflectKind: uint32(Struct), count: len(fs)}
	alignment := 1
	for i, f := range fields {
		typ := f.Type.common()
		a := typ.Align()
		alignment = max(alignment, a)
		off := align(t.size, a)
		if typ.size > maxSize-off {
			panic(overflow)
		}
		fs[i] = field{name: f.Name, tag: string(f.Tag), home: f.PkgPath, t: typ, offset: off}
		if f.Anonymous {
			fs[i].embedded = 1
		}
		t.size = off + typ.size
	}
	if len(fs) > 0 {
		t.fields = &fs[0]
		if t.size != 0 && fs[len(fs)-1].t.size == 0 {
			if t.size == maxSize {
				panic(overflow)
			}
			t.size++
		}
		t.size = align(t.size, alignment)
	}
	for _, old := range structs[name] {
		if sameShape(old, t, true) {
			return old
		}
	}
	if old := compiled(t); old != nil {
		t = old
	} else {
		for _, f := range fs {
			if f.embedded != 0 && f.t.methodCount != 0 {
				panic("reflect.StructOf: embedded methods require a compiled type")
			}
		}
	}
	structs[name] = append(structs[name], t)
	return t
}
