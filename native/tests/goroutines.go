package main

import (
	"errors"
	"fmt"
	"iter"
	"runtime"
	"sync"
	"time"
)

func count(n int) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for i := range n {
			if !yield(i, fmt.Sprint("v", i)) {
				return
			}
		}
	}
}

func find(want string) (int, error) {
	defer fmt.Println("find done")
	for i, v := range count(10) {
		if i == 1 {
			continue
		}
		if v == want {
			return i, nil
		}
	}
	return -1, errors.New("none")
}

func exitWithDefers(done chan string) {
	defer func() { done <- fmt.Sprint("exit ", recover()) }()
	defer func() { done <- fmt.Sprint("panic ", recover()) }()
	defer func() { panic("during exit") }()
	defer func() { done <- fmt.Sprint("start ", recover()) }()
	runtime.Goexit()
	done <- "continued"
}

// Only the buffered slots retain these values across a collection. Exercise
// both sides of a wrapped ring and zero-sized slots in a closed channel.
func buffered() {
	c := make(chan *[8]int, 2)
	c <- &[8]int{1}
	c <- &[8]int{2}
	if (<-c)[0] != 1 {
		panic("first slot")
	}
	c <- &[8]int{3}
	close(c)
	runtime.GC()
	if (<-c)[0] != 2 || (<-c)[0] != 3 || <-c != nil {
		panic("wrapped slots")
	}
	empty := make(chan struct{}, 1)
	empty <- struct{}{}
	close(empty)
	if _, ok := <-empty; !ok {
		panic("missing zero-sized value")
	}
	if _, ok := <-empty; ok {
		panic("extra zero-sized value")
	}
}

func main() {
	buffered()
	exit := make(chan string)
	go func() {
		defer close(exit)
		exitWithDefers(exit)
		exit <- "returned"
	}()
	for line := range exit {
		fmt.Println(line)
	}
	ready := make(chan struct{})
	go func() { close(ready) }()
wait:
	for {
		select {
		case <-ready:
			break wait
		default:
			runtime.GC()
		}
	}
	c := make(chan int)
	done := make(chan struct{})
	go func() {
		for v := range c {
			fmt.Println("got", v)
		}
		close(done)
	}()
	for i := range 3 {
		c <- i
	}
	close(c)
	<-done
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			defer mu.Unlock()
			total += i
		}()
	}
	wg.Wait()
	fmt.Println(total)
	select {
	case <-time.After(20 * time.Millisecond):
		fmt.Println("timeout")
	case v, ok := <-make(chan int):
		fmt.Println(v, ok)
	}
	fmt.Println(find("v4"))
	fmt.Println(find("zz"))
outer:
	for i := range 3 {
		for j := range count(5) {
			if j == 2 {
				continue outer
			}
			if i == 2 {
				break outer
			}
			fmt.Println(i, j)
		}
	}
	defer func() {
		err := recover().(error)
		fmt.Printf("%v %T %+v\n", err, struct{ A []byte }{}, struct {
			A int
			B map[string]int
		}{1, map[string]int{"b": 2, "a": 1}})
	}()
	var m map[string]int
	m["x"] = 1
}
