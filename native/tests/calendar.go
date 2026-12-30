package main

import (
	"fmt"
	"time"
)

func main() {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	// The local clock jumps from 01:59 to 03:00. A civil day and 24 hours
	// end at different instants on this date.
	start := time.Date(2024, time.March, 10, 1, 59, 59, 123456789, loc)
	next := start.Add(time.Second)
	day := start.AddDate(0, 0, 1)
	fmt.Println(start.String(), next.String(), next.GoString(), day.Sub(start))
	fmt.Println(start.Before(next), next.After(start), day.Compare(start.Add(24*time.Hour)))
	fmt.Println(next.Date())
	fmt.Println(next.Clock())
	fmt.Println(next.ISOWeek())
	fmt.Println(next.Year(), next.Month().String(), next.Day(), next.YearDay(), next.Weekday().String())
	fmt.Println(next.Hour(), next.Minute(), next.Second(), next.Nanosecond(), next.UnixMicro(), next.UnixNano())
	fmt.Println(start.IsDST(), next.IsDST(), next.Location().String(), next.Local().Equal(next))
	begin, end := next.ZoneBounds()
	fmt.Println(begin.UTC(), end.UTC(), begin.IsZero())
	fmt.Println(next.Format(time.RFC3339Nano), string(next.AppendFormat([]byte("on "), time.RFC1123Z)))
	fmt.Println(start.Round(time.Minute), next.Truncate(time.Hour))
	var t time.Time
	b, e := next.MarshalBinary()
	fmt.Println(b, e, t.UnmarshalBinary(b), t.Equal(next), t.UnmarshalBinary(b[:2]) != nil)
	fmt.Println(next.AppendBinary([]byte{9}))
	b, e = start.GobEncode()
	fmt.Println(b, e, t.GobDecode(b), t.Equal(start))
	b, e = next.MarshalJSON()
	fmt.Println(string(b), e, t.UnmarshalJSON(b), t.Equal(next))
	b, e = start.MarshalText()
	fmt.Println(string(b), e, t.UnmarshalText(b), t.Equal(start))
	fmt.Println(next.AppendText([]byte("t=")))
	_, err = time.Parse(time.DateOnly, "2023-02-29")
	fmt.Println(err.(*time.ParseError).Error())
	d, err := time.ParseDuration("-1h30m2.123456789s")
	fmt.Println(err, d.String(), d.Abs(), d.Hours(), d.Minutes(), d.Seconds(), d.Milliseconds(), d.Microseconds(), d.Nanoseconds(), d.Round(time.Minute), d.Truncate(time.Minute))
	timer := time.NewTimer(time.Hour)
	fmt.Println(timer.Reset(time.Minute), timer.Stop())
	tick := time.NewTicker(time.Hour)
	tick.Reset(time.Millisecond)
	fmt.Println((<-tick.C).IsZero())
	tick.Stop()
}
