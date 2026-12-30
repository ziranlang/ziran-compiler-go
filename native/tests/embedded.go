package main

import (
	"embed"
	"fmt"
	"io"
)

type label string
type octet uint8
type filesystem = embed.FS

//go:embed "testdata/embedded/plain.txt"
var title label

var (
	//go:embed `testdata/embedded/plain.txt`
	raw []octet
	//go:embed testdata/embedded/plain.txt
	other []byte
)
var initial = string(other)

//go:embed testdata/embedded
//go:embed testdata/embedded/nested/*.txt testdata/embedded/plain.txt
var normal embed.FS

//go:embed all:testdata/embedded
var all filesystem

func main() {
	raw[0] = 'X'
	fmt.Printf("%q %q %q %q %d\n", title, raw, other, initial, cap(raw))
	for _, fs := range []embed.FS{normal, all} {
		for _, dir := range []string{".", "testdata", "testdata/embedded", "testdata/embedded/nested"} {
			entries, err := fs.ReadDir(dir)
			fmt.Println(dir, err)
			for _, entry := range entries {
				fmt.Println(entry.Name(), entry.IsDir())
			}
		}
		for _, path := range []string{"testdata/embedded/plain.txt", "testdata/embedded/_private.txt", "testdata/embedded/nested/message.txt", "../missing", "testdata/embedded"} {
			data, err := fs.ReadFile(path)
			fmt.Printf("%q %v\n", data, err)
			if len(data) > 0 {
				data[0] = '!'
			}
		}
		f, err := fs.Open("testdata/embedded/plain.txt")
		if err != nil {
			panic(err)
		}
		b, err := io.ReadAll(f)
		fmt.Printf("%q %v %v\n", b, err, f.Close())
	}
}
