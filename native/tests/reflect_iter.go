package main

import (
	"iter"
	"reflect"
	"runtime"
)

type count int16
type Record struct{ N int }
type Wrapper struct{ *Record }

func sequence(yield func(int) bool) {
	for i := 0; i < 4; i++ {
		if !yield(i) {
			return
		}
	}
}
func pairs(yield func(int, string) bool) {
	if yield(1, "a") {
		yield(2, "b")
	}
}

func checkPanic(f func()) { defer func() { println(recover() != nil) }(); f() }

func channels() {
	t := reflect.ChanOf(reflect.BothDir, reflect.TypeFor[int]())
	println(t == reflect.TypeOf((chan int)(nil)), t.String())
	c := reflect.MakeChan(t, 2)
	v, ok := c.TryRecv()
	println(v.IsValid(), ok)
	c.Send(reflect.ValueOf(12))
	println(c.TrySend(reflect.ValueOf(7)), c.TrySend(reflect.ValueOf(6)))
	println(c.Len(), c.Cap())
	c.Close()
	for n := range c.Seq() {
		println(n.Int())
	}
	v, ok = c.TryRecv()
	println(v.IsValid(), v.Int(), ok)
	var nilChan chan int
	println(reflect.ValueOf(nilChan).TrySend(reflect.ValueOf(2)))
	checkPanic(func() { reflect.ValueOf((<-chan int)(nilChan)).Close() })
	unbuffered := make(chan *int)
	go func() { n := 99; reflect.ValueOf(unbuffered).Send(reflect.ValueOf(&n)) }()
	v, ok = reflect.ValueOf(unbuffered).Recv()
	println(v.Elem().Int(), ok)
}
func pull() {
	next, stop := iter.Pull(sequence)
	println(next())
	println(next())
	stop()
	stop()
	println(next())
	pair, finish := iter.Pull2(pairs)
	defer finish()
	println(pair())
	println(pair())
	println(pair())
	checkPanic(func() { n, s := iter.Pull(func(f func(int) bool) { defer func() { panic("stop") }(); f(1) }); n(); s() })
	done := make(chan bool)
	go func() {
		defer close(done)
		n, _ := iter.Pull(func(func(int) bool) { runtime.Goexit() })
		n()
		done <- true
	}()
	println(<-done)
}

func nested() (int, int) {
	for i := range sequence {
		for j := range sequence {
			if i+j == 5 {
				return i, j
			}
		}
	}
	return -1, -1
}

func nestedDefers() (count int) {
	for i := range sequence {
		for j := range sequence {
			defer func() { count += i + j }()
			if i+j == 5 {
				return
			}
		}
	}
	return
}

func main() {
	i, j := nested()
	println(i, j, nestedDefers())
	a := [4]int{1, 2, 3, 4}
	v := reflect.ValueOf(&a).Elem().Slice3(1, 2, 3)
	v.Index(0).SetInt(7)
	println(v.Len(), v.Cap(), a[1], v.Slice3(1, 2, 2).Index(0).Int(), v.Slice3(2, 2, 2).Pointer() == v.Pointer())
	checkPanic(func() { v.Slice3(0, 2, 3) })
	checkPanic(func() { reflect.ValueOf(a).Slice3(0, 1, 2) })
	checkPanic(func() { reflect.ValueOf("test").Slice3(0, 1, 2) })
	for _, x := range []any{count(3), "éx", [2]byte{}, (*[3]int)(nil), sequence, pairs, func(int) {}, map[int]int{3: 4}} {
		v := reflect.ValueOf(x)
		println(v.Type().CanSeq(), v.Type().CanSeq2())
		if v.Type().CanSeq() {
			for i := range v.Seq() {
				println(i.Type().String(), i.Int())
				if i.Int() == 1 {
					break
				}
			}
		}
	}
	for _, x := range []any{"éx", []byte{17, 18}, &[2]int{7, 8}, map[int]int{3: 4}, pairs} {
		for i, v := range reflect.ValueOf(x).Seq2() {
			print(i.Int(), " ")
			switch v.Kind() {
			case reflect.String:
				println(v.String())
			case reflect.Uint8:
				println(v.Uint())
			default:
				println(v.Int())
			}
		}
	}
	for _, x := range []Wrapper{{}, {&Record{8}}} {
		v, err := reflect.ValueOf(x).FieldByIndexErr([]int{0, 0})
		if err != nil {
			println(err.Error())
		} else {
			println(v.Int())
		}
	}
	channels()
	pull()
}
