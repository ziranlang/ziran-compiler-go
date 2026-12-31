package main

import (
	"bytes"
	"fmt"
	"log"
	"log/slog"
)

func main() {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	slog.Info("ready", "count", 3)
	fmt.Print(buf.String())
}
