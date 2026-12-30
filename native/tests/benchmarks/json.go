// Measure compact records with plain text, UTF-8 and JSON escape sequences.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type record struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

func measure(name, text string) {
	rows := make([]record, 1000)
	for i := range rows {
		rows[i] = record{i, text}
		if name == "distinct" {
			rows[i].Text = fmt.Sprintf("%s%d", text, i)
		}
	}
	var encoded []byte
	var decoded []record
	// Exercise dispatch through a dynamic destination as well as the direct call.
	for _, op := range []string{"encode", "decode", "dynamic"} {
		best := time.Hour
		for range 5 {
			var err error
			decoded = nil
			start := time.Now()
			if op == "encode" {
				encoded, err = json.Marshal(rows)
			} else if op == "dynamic" {
				var dst any = &decoded
				err = json.Unmarshal(encoded, dst)
			} else {
				err = json.Unmarshal(encoded, &decoded)
			}
			best = min(best, time.Since(start))
			if err != nil {
				panic(err)
			}
			if op != "encode" {
				if len(decoded) != len(rows) {
					panic("row count")
				}
				for i := range rows {
					if rows[i] != decoded[i] {
						panic("record mismatch")
					}
				}
			}
		}
		fmt.Println(op+"_"+name, len(encoded), bytes.Count(encoded, []byte{'\\'}))
		fmt.Fprintf(os.Stderr, "%-16s %8.3f ms\n", op+"_"+name, float64(best.Nanoseconds())/1e6)
	}
}

func main() {
	measure("plain", "cafeteria by the river")
	measure("utf8", "café del río 水 🌊")
	measure("escapes", "line 1\n\"line 2\" <&>\\")
	measure("distinct", "line 1\n\"line 2\" <&>\\")
}
