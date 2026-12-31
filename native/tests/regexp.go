package main

import (
	"bytes"
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

func main() {
	done := make(chan bool)
	go func() {
		fmt.Println(runtime.Stack(make([]byte, 512), false) > 0)
		bounded := regexp.MustCompile(`^[A-Za-z0-9._:-]{1,160}$`)
		for _, n := range []int{0, 1, 159, 160, 161} {
			fmt.Println(bounded.MatchString(strings.Repeat("a", n)))
		}
		for _, expr := range []string{`([ab]){0,1000}?b`, `([ab]){0,1000}b`, `(?:a(?:b(?:c)??)?)??`} {
			fmt.Println(regexp.MustCompile(expr).FindStringSubmatchIndex("abbb"))
		}
		done <- true
	}()
	<-done
	const pattern = `(?P<word>\pL+)(?:-(\d+))?`
	const text = "é-42 xy 77 日本-8"
	b := []byte(text)
	fmt.Println(regexp.Match(pattern, b))
	fmt.Println(regexp.MatchString(pattern, text))
	fmt.Println(regexp.MatchReader(pattern, strings.NewReader(text)))
	fmt.Println(regexp.QuoteMeta(`x[$]a+b.?`))
	_, bad := regexp.Compile("[")
	_, badPOSIX := regexp.CompilePOSIX(`\d`)
	fmt.Println(bad != nil, badPOSIX != nil)
	first := regexp.MustCompile("a|ab")
	longest := first.Copy()
	longest.Longest()
	fmt.Println(first.FindString("ab"), longest.FindString("ab"), regexp.MustCompilePOSIX("a|ab").FindString("ab"))
	fmt.Println(regexp.MustCompile(`abc.+`).LiteralPrefix())
	r, err := regexp.Compile(pattern)
	if err != nil {
		panic(err)
	}
	fmt.Println(r.String(), r.NumSubexp(), r.SubexpNames(), r.SubexpIndex("word"), r.SubexpIndex("absent"))
	fmt.Println(r.Match(b), r.MatchReader(bytes.NewReader(b)), r.MatchString(text))
	fmt.Println(r.Find(b), r.FindIndex(b), r.FindSubmatch(b), r.FindSubmatchIndex(b))
	fmt.Println(r.FindString(text), r.FindStringIndex(text), r.FindStringSubmatch(text), r.FindStringSubmatchIndex(text))
	fmt.Println(r.FindReaderIndex(bytes.NewReader(b)), r.FindReaderSubmatchIndex(strings.NewReader(text)))
	for _, n := range []int{-1, 0, 2} {
		fmt.Println(r.FindAll(b, n), r.FindAllIndex(b, n), r.FindAllSubmatch(b, n), r.FindAllSubmatchIndex(b, n))
		fmt.Println(r.FindAllString(text, n), r.FindAllStringIndex(text, n), r.FindAllStringSubmatch(text, n), r.FindAllStringSubmatchIndex(text, n))
		fmt.Println(r.Split(text, n))
	}
	const template = `${word}=$2$$`
	match := r.FindSubmatchIndex(b)
	fmt.Println(string(r.Expand([]byte("+"), []byte(template), b, match)), string(r.ExpandString(nil, template, text, match)))
	fmt.Println(string(r.ReplaceAll(b, []byte(template))), r.ReplaceAllString(text, template))
	fmt.Println(string(r.ReplaceAllLiteral(b, []byte(template))), r.ReplaceAllLiteralString(text, template))
	fmt.Println(string(r.ReplaceAllFunc(b, bytes.ToUpper)), r.ReplaceAllStringFunc(text, strings.ToUpper))
	data, e := r.MarshalText()
	dst, ae := r.AppendText([]byte("re="))
	var decoded regexp.Regexp
	fmt.Println(string(data), e == nil, string(dst), ae == nil, decoded.UnmarshalText(data) == nil, decoded.String(), decoded.UnmarshalText([]byte("[")) != nil)
}
