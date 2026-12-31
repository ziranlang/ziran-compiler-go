package main

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	v2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	for _, escape := range []bool{false, true} {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(escape)
		for i := 0; i < 256; i++ {
			must(e.Encode(strings.Repeat("a", i%17) + string([]byte{byte(i)}) + "abc\u2028雪\u2029end"))
		}
		fmt.Print(b.String())
	}
	stream()
	formatting()
	options()
	diagnostics()
}

func stream() {
	d := json.NewDecoder(strings.NewReader(`[9007199254740993, -1.20e+3, {"name":"é","extra":true}] 42`))
	d.UseNumber()
	d.DisallowUnknownFields()
	start, err := d.Token()
	must(err)
	fmt.Println(start.(json.Delim).String(), d.InputOffset())
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	for index := 0; d.More(); index++ {
		if index == 2 {
			var v struct {
				Name string `json:"name"`
			}
			err := d.Decode(&v)
			fmt.Println(v.Name, err, d.InputOffset())
			break
		}
		t, err := d.Token()
		must(err)
		n := t.(json.Number)
		i, ie := n.Int64()
		f, fe := n.Float64()
		fmt.Println(n.String(), i, ie == nil, f, fe == nil, d.InputOffset())
		must(n.MarshalJSONTo(enc))
	}
	end, err := d.Token()
	must(err)
	rest, err := io.ReadAll(d.Buffered())
	must(err)
	fmt.Println(end.(json.Delim).String(), string(rest))
	dec := jsontext.NewDecoder(&out)
	var n json.Number
	for range 2 {
		must(n.UnmarshalJSONFrom(dec))
		fmt.Println(n.String())
	}
}

func formatting() {
	v := map[string][]string{"names": {"<abc>", "a&b", "\n"}}
	raw, err := json.Marshal(v)
	must(err)
	pretty, err := json.MarshalIndent(v, "", "  ")
	must(err)
	var indented, compact, escaped, stream bytes.Buffer
	must(json.Indent(&indented, raw, "", "  "))
	must(json.Compact(&compact, pretty))
	enc := json.NewEncoder(&stream)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	must(enc.Encode(v))
	json.HTMLEscape(&escaped, stream.Bytes())
	fmt.Println(json.Valid(raw), !json.Valid(raw[:len(raw)-1]), bytes.Equal(pretty, indented.Bytes()), bytes.Equal(raw, compact.Bytes()), bytes.Equal(bytes.TrimSpace(escaped.Bytes()), pretty), stream.String())
}

func options() {
	defaults := json.DefaultOptionsV1()
	check := func(set func(bool) json.Options, off json.Options) {
		initial, ok := v2.GetOption(defaults, set)
		disabled, specified := v2.GetOption(off, set)
		if !ok || !initial || !specified || disabled {
			panic("incorrect option")
		}
	}
	check(json.CallMethodsWithLegacySemantics, json.CallMethodsWithLegacySemantics(false))
	check(json.FormatByteArrayAsArray, json.FormatByteArrayAsArray(false))
	check(json.FormatBytesWithLegacySemantics, json.FormatBytesWithLegacySemantics(false))
	check(json.FormatDurationAsNano, json.FormatDurationAsNano(false))
	check(json.MatchCaseSensitiveDelimiter, json.MatchCaseSensitiveDelimiter(false))
	check(json.MergeWithLegacySemantics, json.MergeWithLegacySemantics(false))
	check(json.OmitEmptyWithLegacySemantics, json.OmitEmptyWithLegacySemantics(false))
	check(json.ParseBytesWithLooseRFC4648, json.ParseBytesWithLooseRFC4648(false))
	check(json.ParseTimeWithLooseRFC3339, json.ParseTimeWithLooseRFC3339(false))
	check(json.ReportErrorsWithLegacySemantics, json.ReportErrorsWithLegacySemantics(false))
	check(json.StringifyWithLegacySemantics, json.StringifyWithLegacySemantics(false))
	check(json.UnmarshalArrayFromAnyLength, json.UnmarshalArrayFromAnyLength(false))
}

type rejected int

var cause = errors.New("invalid value")

func (rejected) MarshalJSON() ([]byte, error) { return nil, cause }

func diagnostics() {
	var n int
	syntax := json.Unmarshal([]byte(`{"a":[1,]}`), &n).(*json.SyntaxError)
	fmt.Println(syntax.Offset, syntax.Error())
	invalid := json.Unmarshal([]byte(`0`), n).(*json.InvalidUnmarshalError)
	fmt.Println(invalid.Error())
	mismatch := json.Unmarshal([]byte(`"NaN"`), &n).(*json.UnmarshalTypeError)
	fmt.Println(mismatch.Error(), mismatch.Unwrap())
	_, err := json.Marshal(make(chan int))
	fmt.Println(err.(*json.UnsupportedTypeError).Error())
	_, err = json.Marshal(math.Inf(1))
	fmt.Println(err.(*json.UnsupportedValueError).Error())
	_, err = json.Marshal(rejected(1))
	wrapped := err.(*json.MarshalerError)
	fmt.Println(wrapped.Error(), wrapped.Unwrap() == cause)
	// These deprecated errors have public methods but are no longer returned.
	fmt.Println((&json.InvalidUTF8Error{S: "\xff"}).Error())
	t := reflect.TypeOf(struct{ hidden int }{})
	fmt.Println((&json.UnmarshalFieldError{Key: "hidden", Type: t, Field: t.Field(0)}).Error())
}
