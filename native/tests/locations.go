package main

import "time"

func main() {
	for _, month := range []time.Month{time.January, time.July} {
		at := time.Date(2024, month, 1, 12, 0, 0, 0, time.Local)
		zone, offset := at.Zone()
		println(time.Local.String(), zone, offset, at.IsDST(), at.Unix())
	}
	for _, name := range []string{"America/New_York", "Asia/Kathmandu", "Australia/Lord_Howe", "Pacific/Chatham"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			panic(err)
		}
		for _, month := range []time.Month{time.January, time.July} {
			at := time.Date(2024, month, 1, 12, 0, 0, 0, loc)
			zone, offset := at.Zone()
			println(loc.String(), zone, offset, at.IsDST(), at.Unix())
		}
	}
	for _, name := range []string{"Invalid/Unknown", "../etc/localtime", "/UTC"} {
		loc, err := time.LoadLocation(name)
		println(loc == nil, err != nil)
	}
}
