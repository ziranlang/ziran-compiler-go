package reflectlite

// These hooks let the toolchain's reflect/iter.go operate directly on our
// descriptors, including named integer types and iterator function values.
func (v Value) abiType() *rtype { return v.Type().common() }
func (v Value) kind() Kind      { return v.Kind() }

func canRangeFunc(t *rtype, arity int) bool {
	if t.Kind() != Func || t.NumIn() != 1 || t.NumOut() != 0 {
		return false
	}
	y := t.In(0)
	return y.Kind() == Func && y.NumIn() == arity && y.NumOut() == 1 && y.Out(0) == TypeFor[bool]()
}

func (t *rtype) CanSeq() bool {
	k := t.Kind()
	if k == Func {
		return canRangeFunc(t, 1)
	}
	return k >= Int && k <= Uintptr || k == Chan || t.CanSeq2()
}

func (t *rtype) CanSeq2() bool {
	switch t.Kind() {
	case Array, Slice, Map, String:
		return true
	case Pointer:
		return t.elem.Kind() == Array
	case Func:
		return canRangeFunc(t, 2)
	}
	return false
}
