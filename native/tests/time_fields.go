package main

import (
	"fmt"
	"time"
)

func main() {
	// Compare values, not the current wall clock. Location changes must
	// discard a monotonic reading without changing the instant.
	now := time.Now()
	for _, source := range []time.Time{now, now.Round(0), {}, time.Unix(-1, 999999999)} {
		fmt.Println(source.UTC() == source.Round(0).UTC(), source.UTC().Equal(source))
		for _, zone := range []*time.Location{time.UTC, time.FixedZone("UTC", 0), time.FixedZone("west", -12600)} {
			converted := source.In(zone)
			fmt.Println(converted.Location() == zone, converted.Equal(source), converted == converted.Round(0), converted.UTC() == source.Round(0).UTC())
		}
	}
	for pair := range 100 {
		t := time.Date(101*pair, time.Month(pair%12+1), pair%28+1, pair%24, pair%60, 59-pair%60, 0, time.UTC)
		var buf [20]byte
		buf[0] = '>'
		fmt.Println(string(t.AppendFormat(buf[:1], time.DateTime)))
	}
	for _, layout := range []string{time.RFC3339Nano, time.DateTime, "2006-01-02T15:04:05", "2006-01-02T15", "2006-01-02TT15", "2006"} {
		for _, input := range []string{"", "abc", "-001", "20x0", "2000-01-31", "2000-00-00 ", "2000-13-15 ", "2000-01-99 ", "2000-04-31 12:13:14", "1900-02-29 00:00:00", "2000-02-00T00:00:00", "2000-02-99T12:13:14", "2000-02-99T12:60:14", "2000-02-99 12:13:14!", "2000-02-29T15", "2000-01-4xT", "2000-01-01\xff"} {
			v, err := time.Parse(layout, input)
			if pe, ok := err.(*time.ParseError); ok {
				fmt.Println(pe.Layout, pe.Value, pe.LayoutElem, pe.ValueElem, pe.Message, pe.Error())
			} else {
				fmt.Println(v, err)
			}
		}
	}
	stamp := time.Unix(1, 999999999).In(time.FixedZone("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 3600))
	var outputs []string
	for _, layout := range []string{"", "MST MST MST", "15:04 MST", "2006-01-02", "January January January January January January January", time.RFC3339Nano} {
		outputs = append(outputs, stamp.Format(layout))
	}
	fmt.Println(outputs)
	for _, date := range [][7]int{
		{0, 1, 1}, {1970, 1, 1}, {2000, 2, 29}, {1900, 2, 29}, {9999, 12, 31, 23, 59, 59, 999999999},
		{-1, 1, 1}, {10000, 1, 1}, {2026, 13, 0}, {2026, 1, 1, 24, -1, 60, 1000000000},
	} {
		for _, loc := range []*time.Location{time.UTC, time.FixedZone("east", 3600)} {
			t := time.Date(date[0], time.Month(date[1]), date[2], date[3], date[4], date[5], date[6], loc)
			fmt.Println(t.Unix(), t.Nanosecond(), t.Location() == loc, t == t.UTC())
		}
	}
	original := time.UTC
	time.UTC = time.FixedZone("other", -7200)
	fmt.Println(time.Unix(0, 0).UTC().Location() == original, time.Unix(0, 0).In(time.UTC).Location() == time.UTC)
	fmt.Println(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Unix())
	time.UTC = original
	saved := *original
	*original = *time.FixedZone("replacement", 5400)
	unix := time.Date(2000, 1, 1, 0, 0, 0, 0, original).Unix()
	*original = saved
	fmt.Println(unix)
	for _, stamp := range []string{"0000-02-29T00:00:00", "1900-02-29T01:02:03", "2000-02-29T23:59:59", "2025-12-01 00:00:00", "2025-01-01T1:02:03", "", "x"} {
		for _, suffix := range []string{"Z", ".Z", ".1Z", ".0001Z", ".123456789Z", ".999999999Z", ".0000000011Z", ".12xZ", ".9\xffZ", ",12Z", ".4+01:30", "-07:00", "+00:00", "-00:00", ".+04:00", ".000000001-23:59", ".1234567890+01:00", "+24:00", "-05:60", "+6x:00", ""} {
			value := stamp + suffix
			v, err := time.Parse(time.RFC3339Nano, value)
			fmt.Println(v.Unix(), v.Nanosecond(), v.Location(), err)
			var w time.Time
			err = w.UnmarshalText([]byte(value))
			fmt.Println(w.Unix(), w.Nanosecond(), w.Location(), err)
		}
	}
	for width := 1; width <= 9; width++ {
		for _, digits := range []string{"123456789", "000000000", "012345678"} {
			for _, zone := range []string{"Z", "-03:30"} {
				v, err := time.Parse(time.RFC3339Nano, "2000-01-01T00:00:00."+digits[:width]+zone)
				fmt.Println(v.Nanosecond(), v.Format("2006-01-02T15:04:05.000000000Z07:00"), err)
			}
		}
	}
	for _, offset := range []int{0, 20700, -7200} {
		local := time.FixedZone("match", offset)
		for _, suffix := range []string{"Z", "+00:00", "+05:45", ".1-02:00", ".999999999+05:45"} {
			v, err := time.ParseInLocation(time.RFC3339Nano, "2000-01-01T00:00:00"+suffix, local)
			name, seconds := v.Zone()
			fmt.Println(v.Unix(), v.Nanosecond(), name, seconds, v.Location() == local, err)
		}
	}
	for _, loc := range []*time.Location{time.UTC, time.FixedZone("YY", 20700)} {
		for _, layout := range []string{time.DateTime, "2006-01-02T15:04:05"} {
			for _, value := range []string{"0000-02-29 00:00:00", "2000-02-29T23:59:59", "1900-02-29 12:00:00", "2020-04-31 01:01:01", "2001-00-00 24:60:60", "2022-01-01  11:12:13", "2022-01-01 11:12:13.1"} {
				v, err := time.ParseInLocation(layout, value, loc)
				fmt.Println(v.Unix(), v.Nanosecond(), v.Location(), err)
			}
			for i := range layout {
				for _, ch := range []byte{0, '/', ':', '9', 255} {
					b := []byte(layout)
					b[i] = ch
					v, err := time.ParseInLocation(layout, string(b), loc)
					fmt.Println(v.Unix(), err)
				}
			}
		}
		for _, layout := range []string{time.DateTime + ",000000000", "2006-01-02T15:04:05.000000000Z07:00"} {
			for _, ns := range []int64{0, 1, 999999999} {
				for room := 18; room <= 36; room++ {
					var buf [40]byte
					b := time.Unix(0, ns).In(loc).AppendFormat(buf[:1:1+room], layout)
					fmt.Println(string(b), &b[0] == &buf[0], buf)
				}
			}
		}
	}
	for _, ns := range []int{0, 1, 10, 9999, 10000, 99999999, 100000000, 900000010, 999999999} {
		t := time.Unix(0, int64(ns)).UTC()
		for _, layout := range []string{".000000000", ".999999999", ",000", ",999999"} {
			for room := 0; room <= 11; room++ {
				var buf [12]byte
				buf[0] = '>'
				b := t.AppendFormat(buf[:1:room+1], layout)
				fmt.Println(string(b), buf)
			}
		}
	}
	for _, layout := range []string{"1", "01", "2", "02", "15", "04", "05", "1/2"} {
		for _, value := range []string{"", "0", "2", "00", "01", "12", "31", "59", "99", "02/3", "2/03", "3/", "/2", "1:", "\xff0", "0\x00"} {
			v, err := time.Parse(layout, value)
			fmt.Println(v.Unix(), err)
		}
	}
	// Exercise a single instant across local midnight and a leap-year boundary.
	for _, offset := range []int{-12 * 3600, -30, 0, 30, 5*3600 + 45*60, 14 * 3600} {
		loc := time.FixedZone("fixed", offset)
		for _, unix := range []int64{-1, 951868799, 951868800, 1709251199, 1709251200} {
			instant := time.Unix(unix, 123456789).In(loc)
			for _, layout := range []string{time.DateTime, "2006-01-02T15:04:05.000000000Z07:00", "2006-01-02 15:04:05,000000000Z07:00", "2006-01-02 15:04:05 MST -07:00:00"} {
				for _, room := range []int{18, 19, 28, 29, 30, 35} {
					var buf [36]byte
					buf[0] = '>'
					b := instant.AppendFormat(buf[:1:room+1], layout)
					fmt.Println(string(b), buf)
				}
			}
		}
	}
	for _, year := range []int{-12345, -1, 0, 1, 99, 100, 999, 1000, 2006, 9999, 10000} {
		t := time.Date(year, 11, 9, 17, 8, 59, 123456789, time.FixedZone("XX", -19800))
		for _, layout := range []string{
			"2006-01-02 15:04:05", "01/02/06:03:04:05 PM", "20060102150405",
			"2006-01-02T15:04:05", "2006-01-02 15:04:05,000 MST -07:00",
			"2006-01-02T15:04:05.999 002 15", "2006-01-02 15:04:052006",
			"2006-002 -0700", "-07:00 Z07:00", "T15.000000000",
			"2006-01-02T15:04:05.999999999Z07:00", "_2006 1 2 __2 15",
			"01", "-0", "Z07", "200", "T15:04", "", "-070000", "-07:00:00",
			"-2006", "-15", "T01", ":02", " 03", "/04", "-05", "06", "-002",
			"-07", "-08", "-09", "T2", "T200", "T2006", "_2", "01Z07:00",
		} {
			for _, room := range []int{0, 1, 2, 3, 4, 5, 18, 19, 20, 32} {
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
