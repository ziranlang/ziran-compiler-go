package main

import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

func failure(call func()) {
	defer func() { fmt.Println(recover()) }()
	call()
}

func main() {
	// Exercise overflow, previous-value returns and both CAS outcomes at each width.
	{
		var n int32
		atomic.StoreInt32(&n, 1<<31-1)
		fmt.Println(atomic.AddInt32(&n, 1), atomic.SwapInt32(&n, 12), atomic.AndInt32(&n, 6), atomic.OrInt32(&n, 1))
		fmt.Println(atomic.CompareAndSwapInt32(&n, 9, 3), atomic.CompareAndSwapInt32(&n, 5, 2), atomic.LoadInt32(&n))
		var a atomic.Int32
		a.Store(1<<31 - 1)
		fmt.Println(a.Add(1), a.Swap(12), a.And(6), a.Or(1))
		fmt.Println(a.CompareAndSwap(9, 3), a.CompareAndSwap(5, 2), a.Load())
	}
	{
		var n int64
		atomic.StoreInt64(&n, 1<<63-1)
		fmt.Println(atomic.AddInt64(&n, 1), atomic.SwapInt64(&n, 12), atomic.AndInt64(&n, 6), atomic.OrInt64(&n, 1))
		fmt.Println(atomic.CompareAndSwapInt64(&n, 9, 3), atomic.CompareAndSwapInt64(&n, 5, 2), atomic.LoadInt64(&n))
		var a atomic.Int64
		a.Store(1<<63 - 1)
		fmt.Println(a.Add(1), a.Swap(12), a.And(6), a.Or(1))
		fmt.Println(a.CompareAndSwap(9, 3), a.CompareAndSwap(5, 2), a.Load())
	}
	{
		var n uint32
		atomic.StoreUint32(&n, 1<<32-1)
		fmt.Println(atomic.AddUint32(&n, 1), atomic.SwapUint32(&n, 12), atomic.AndUint32(&n, 6), atomic.OrUint32(&n, 1))
		fmt.Println(atomic.CompareAndSwapUint32(&n, 9, 3), atomic.CompareAndSwapUint32(&n, 5, 2), atomic.LoadUint32(&n))
		var a atomic.Uint32
		a.Store(1<<32 - 1)
		fmt.Println(a.Add(1), a.Swap(12), a.And(6), a.Or(1))
		fmt.Println(a.CompareAndSwap(9, 3), a.CompareAndSwap(5, 2), a.Load())
	}
	{
		var n uint64
		atomic.StoreUint64(&n, 1<<64-1)
		fmt.Println(atomic.AddUint64(&n, 1), atomic.SwapUint64(&n, 12), atomic.AndUint64(&n, 6), atomic.OrUint64(&n, 1))
		fmt.Println(atomic.CompareAndSwapUint64(&n, 9, 3), atomic.CompareAndSwapUint64(&n, 5, 2), atomic.LoadUint64(&n))
		var a atomic.Uint64
		a.Store(1<<64 - 1)
		fmt.Println(a.Add(1), a.Swap(12), a.And(6), a.Or(1))
		fmt.Println(a.CompareAndSwap(9, 3), a.CompareAndSwap(5, 2), a.Load())
	}
	{
		var n uintptr
		atomic.StoreUintptr(&n, ^uintptr(0))
		fmt.Println(atomic.AddUintptr(&n, 1), atomic.SwapUintptr(&n, 12), atomic.AndUintptr(&n, 6), atomic.OrUintptr(&n, 1))
		fmt.Println(atomic.CompareAndSwapUintptr(&n, 9, 3), atomic.CompareAndSwapUintptr(&n, 5, 2), atomic.LoadUintptr(&n))
		var a atomic.Uintptr
		a.Store(^uintptr(0))
		fmt.Println(a.Add(1), a.Swap(12), a.And(6), a.Or(1))
		fmt.Println(a.CompareAndSwap(9, 3), a.CompareAndSwap(5, 2), a.Load())
	}
	var flag atomic.Bool
	flag.Store(true)
	fmt.Println(flag.Swap(false), flag.CompareAndSwap(false, true), flag.Load())
	var a, b int
	var p atomic.Pointer[int]
	p.Store(&a)
	fmt.Println(p.Swap(&b) == &a, p.CompareAndSwap(&b, nil), p.Load() == nil)
	var ptr unsafe.Pointer
	atomic.StorePointer(&ptr, unsafe.Pointer(&a))
	fmt.Println(atomic.SwapPointer(&ptr, unsafe.Pointer(&b)) == unsafe.Pointer(&a), atomic.CompareAndSwapPointer(&ptr, unsafe.Pointer(&b), nil), atomic.LoadPointer(&ptr) == nil)
	var v atomic.Value
	fmt.Println(v.Load(), v.CompareAndSwap(1, 2), v.CompareAndSwap(nil, 42), v.Swap(7))
	v.Store(6)
	type other int
	failure(func() { v.Store(other(6)) })
	failure(func() { v.Swap(nil) })
	failure(func() { v.Swap("different") })
	failure(func() { v.CompareAndSwap(3, nil) })
	failure(func() { v.CompareAndSwap("different", 1) })
	failure(func() { v.CompareAndSwap(nil, "different") })
	fmt.Println(v.Load(), v.CompareAndSwap(6, 8), v.Load())
	var slices atomic.Value
	slices.Store([]int{1, 2})
	fmt.Println(slices.Swap([]int{3}), slices.Load())
	var typedNil atomic.Value
	typedNil.Store((*int)(nil))
	fmt.Println(typedNil.Load() != nil, typedNil.CompareAndSwap((*int)(nil), &a))
}
