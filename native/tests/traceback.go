package main

import "runtime/debug"

func blocked(ready chan struct{}) {
	close(ready)
	select {}
}

func main() {
	ready := make(chan struct{})
	go blocked(ready)
	<-ready
	debug.SetTraceback("all")
	panic("traceback test")
}
