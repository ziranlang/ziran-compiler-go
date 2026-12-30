package main

import (
	"log"
	"os"
)

func main() {
	defer func() { panic("fatal returned") }()
	log.New(os.Stdout, "local ", 0).Fatalln("line", 3)
}
