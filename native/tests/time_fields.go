package main

import (
	"fmt"
	"time"
)

func main() {
	for _, year := range []int{-12345, -1, 0, 1, 99, 100, 999, 1000, 2006, 9999, 10000} {
		t := time.Date(year, 11, 9, 17, 8, 59, 123456789, time.FixedZone("XX", -19800))
		for _, layout := range []string{
			"2006-01-02 15:04:05", "01/02/06:03:04:05 PM", "20060102150405",
			"2006-002 -0700", "-07:00 Z07:00", "T15.000000000",
			"2006-01-02T15:04:05.999999999Z07:00", "_2006 1 2 __2 15",
			"01", "-0", "Z07", "200", "T15:04", "", "-070000", "-07:00:00",
			"-2006", "-15", "T01", ":02", " 03", "/04", "-05", "06", "-002",
			"-07", "-08", "-09", "T2", "T200", "T2006", "_2", "01Z07:00",
		} {
			for _, room := range []int{0, 1, 2, 3, 4, 5, 32} {
				var backing [40]byte
				backing[0] = '>'
				b := t.AppendFormat(backing[:1:1+room], layout)
				fmt.Println(string(b), backing[:1+room])
			}
			text := t.Format(layout)
			v, err := time.Parse(layout, text)
			fmt.Println(text, v.Unix(), v.Nanosecond(), err)
		}
	}
}
