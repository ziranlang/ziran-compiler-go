package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"runtime"
	"runtime/trace"
)

func main() {
	// Exercise a second start after the previous writer has fully drained.
	for run := 0; run < 2; run++ {
		var buf bytes.Buffer
		if trace.Start(&buf) != nil || !trace.IsEnabled() || trace.Start(io.Discard) == nil {
			panic("starting execution trace")
		}
		ctx, task := trace.NewTask(context.Background(), "render")
		done := make(chan bool)
		go func() {
			trace.WithRegion(ctx, "paint", func() {
				// Cross a batch boundary while the reader is parked.
				for j := 0; j < 3000; j++ {
					trace.Log(ctx, "name", "canvas")
				}
				runtime.Gosched()
			})
			done <- true
		}()
		runtime.GC()
		<-done
		task.End()
		trace.Stop()
		if trace.IsEnabled() || !bytes.Contains(buf.Bytes(), []byte("canvas")) {
			panic("incomplete execution trace")
		}
		if run == 1 {
			os.Stdout.Write(buf.Bytes())
		}
	}
}
