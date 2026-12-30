package main

import (
	"runtime"
	"sync/atomic"
	"time"
)

func main() {
	var busy, stop uint32
	done := make(chan struct{})
	go func() {
		for {
			atomic.StoreUint32(&busy, 1)
			if atomic.LoadUint32(&stop) != 0 {
				close(done)
				return
			}
		}
	}()
	for atomic.LoadUint32(&busy) == 0 {
		runtime.Gosched()
	}
	time.Sleep(time.Millisecond)
	atomic.StoreUint32(&stop, 1)
	<-done
	println("done")
}
