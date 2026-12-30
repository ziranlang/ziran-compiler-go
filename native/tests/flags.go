package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

type label string

func (v *label) Set(s string) error           { *v = label(strings.ToUpper(s)); return nil }
func (v *label) String() string               { return string(*v) }
func (v label) MarshalText() ([]byte, error)  { return []byte(v), nil }
func (v *label) UnmarshalText(b []byte) error { return v.Set(string(b)) }
func show(f *flag.Flag)                       { fmt.Println(f.Name, f.DefValue, f.Value.String()) }
func logValue(s string) error                 { fmt.Println("callback", s); return nil }

// Bind variants of each flag to shared storage so that parsing also tests
// whether assignments through an alias update the original destination.
func local() {
	f := flag.NewFlagSet("test", flag.ContinueOnError)
	f.Init("local", flag.ContinueOnError)
	var out bytes.Buffer
	f.SetOutput(&out)
	fmt.Println(f.Name(), f.ErrorHandling(), f.Output() == &out, f.Parsed())
	f.BoolVar(f.Bool("quiet", false, "quiet"), "q", false, "quiet")
	f.IntVar(f.Int("jobs", 1, "job count"), "j", 1, "job count")
	f.Int64Var(f.Int64("start", 0, "start"), "s", 0, "start")
	f.UintVar(f.Uint("width", 0, "width"), "w", 0, "width")
	f.Uint64Var(f.Uint64("limit", 0, "limit"), "l", 0, "limit")
	f.Float64Var(f.Float64("rate", 0, "rate"), "r", 0, "rate")
	f.StringVar(f.String("name", "", "output `file`"), "n", "", "name")
	f.DurationVar(f.Duration("wait", time.Second, "wait"), "d", time.Second, "wait")
	f.BoolFunc("trace", "enable trace", logValue)
	f.Func("add", "append", logValue)
	var tag, word label
	f.Var(&tag, "tag", "tag")
	f.TextVar(&word, "word", label("init"), "word")
	fmt.Println(flag.UnquoteUsage(f.Lookup("name")))
	fmt.Println(f.Parse(arguments()), f.Set("jobs", "13"), f.Set("absent", "2") != nil)
	fmt.Println(f.NArg(), f.Arg(0), f.Args(), f.NFlag(), f.Parsed())
	f.Visit(show)
	f.VisitAll(show)
	f.PrintDefaults()
	fmt.Print(out.String())
	out.Reset()
	fmt.Println(f.Parse([]string{"-r=oops"}), out.Len() > 0)
}
func arguments() []string {
	return []string{"-q", "-j=5", "-s", "-10000000000", "-w=12", "-l=10000000000", "-r=.25", "-n=a.txt", "-d=1m2s", "-tag=hot", "-word=green", "-trace", "-add", "x", "--", "-arg", "file"}
}
func main() {
	local()
	flag.CommandLine = flag.NewFlagSet("global", flag.ContinueOnError)
	var out bytes.Buffer
	flag.CommandLine.SetOutput(&out)
	flag.BoolVar(flag.Bool("quiet", false, "quiet"), "q", false, "quiet")
	flag.IntVar(flag.Int("jobs", 1, "job count"), "j", 1, "job count")
	flag.Int64Var(flag.Int64("start", 0, "start"), "s", 0, "start")
	flag.UintVar(flag.Uint("width", 0, "width"), "w", 0, "width")
	flag.Uint64Var(flag.Uint64("limit", 0, "limit"), "l", 0, "limit")
	flag.Float64Var(flag.Float64("rate", 0, "rate"), "r", 0, "rate")
	flag.StringVar(flag.String("name", "", "name"), "n", "", "name")
	flag.DurationVar(flag.Duration("wait", time.Second, "wait"), "d", time.Second, "wait")
	flag.BoolFunc("trace", "enable trace", logValue)
	flag.Func("add", "append", logValue)
	var tag, word label
	flag.Var(&tag, "tag", "tag")
	flag.TextVar(&word, "word", label("init"), "word")
	os.Args = append([]string{"test"}, arguments()...)
	flag.Parse()
	fmt.Println(flag.Set("jobs", "9"), flag.Lookup("j").Value.String())
	fmt.Println(flag.NArg(), flag.Arg(1), flag.Args(), flag.NFlag(), flag.Parsed())
	flag.Visit(show)
	flag.VisitAll(show)
	flag.PrintDefaults()
	fmt.Print(out.String())
}
