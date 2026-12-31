package main

import (
	"runtime"
	"strings"
)

func worker(n int, done chan int) {
	defer close(done)
	defer func() {
		v := recover()
		if n%3 == 1 {
			if v != n {
				panic("wrong recovered panic")
			}
		} else if v != nil {
			panic(v)
		}
		done <- n
	}()
	if n%5 == 0 {
		runtime.Gosched()
	}
	switch n % 3 {
	case 1:
		panic(n)
	case 2:
		runtime.Goexit()
		panic("returned from Goexit")
	}
}

func main() {
	// Run successive jobs around a blocked worker that must retain its stack.
	ready, stop := make(chan bool), make(chan bool)
	value := make(chan int)
	go func() {
		item := new([32]int)
		item[17] = 42
		close(ready)
		<-stop
		value <- item[17]
	}()
	<-ready
	for i := 0; i < 128; i++ {
		done := make(chan int, 1)
		go worker(i, done)
		if x, ok := <-done; !ok || x != i {
			panic("lost result")
		}
		if _, ok := <-done; ok {
			panic("duplicate result")
		}
		if i%16 == 0 {
			runtime.GC()
		}
	}
	checked := make(chan bool)
	go func() {
		var stack [8192]byte
		n := runtime.Stack(stack[:], false)
		if strings.Contains(string(stack[:n]), "main.worker(") {
			panic("retired worker in stack trace")
		}
		close(checked)
	}()
	<-checked
	close(stop)
	println(<-value)
}
