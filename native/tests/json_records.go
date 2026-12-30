package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Entry struct {
	Key     string `json:"key"`
	N       int64  `json:"delta"`
	Count   uint64
	Active  bool
	Words   []string `json:"labels"`
	Codes   []int
	Flags   []bool
	Hidden  int `json:"-"`
	private string
}

type Coded struct{ A string }

func (c Coded) MarshalJSON() ([]byte, error) { return []byte(`"custom"`), nil }

type Options struct {
	Value int `json:",omitempty"`
}

func main() {
	checkGrowth()
	checkASCII()
	checkDynamic()
	checkDecode()
	checkQuoted()
	checkEscapes()
	var rows []Entry
	for _, batch := range [][]Entry{nil, {}, {{Key: "<>&\u2028\u2029\n\x00\xff", N: -1 << 63, Count: 1<<64 - 1, Active: true, Words: []string{"", "a\"b", "😀", "\\"}, Codes: []int{-1, 2}, Flags: []bool{true, false}}, {Words: []string{}, Hidden: 3, private: "ignored"}, {Key: "abc"}}} {
		b, err := json.Marshal(batch)
		if err != nil {
			panic(err)
		}
		fmt.Println(string(b))
		rows = batch
	}
	b, err := json.Marshal(rows[0])
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
	b, err = json.Marshal([]Coded{{"a"}})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
	b, err = json.Marshal(struct{ Data []byte }{[]byte{1, 2, 255}})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
	b, err = json.Marshal(Options{})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
}

func checkDecode() {
	const full = `[{"key":"abcdefghijklmnopqrstuv","delta":-9223372036854775808,"Count":18446744073709551615,"Active":true,"labels":["one","two","three"],"Codes":[-1,0,3],"Flags":[false,true]},{"key":"","delta":0,"Count":0,"Active":false,"labels":[],"Codes":null,"Flags":[]}]`
	for _, raw := range []string{full, `[]`, `null`, ` [ { "Count": 1, "key":"😀", "labels":["a\nb"] } ] `, `[{"key":"old","key":"new"}]`, full + `!`, `[{"key":"escape\"","delta":4}]`} {
		b := []byte(raw)
		var dst []Entry
		err := json.Unmarshal(b, &dst)
		clear(b)
		out, e := json.Marshal(dst)
		if e != nil {
			panic(e)
		}
		fmt.Println(err != nil, string(out))
	}
	for i := 0; i < len(full); i++ {
		var v []Entry
		if json.Unmarshal([]byte(full[:i]), &v) == nil || v != nil {
			panic("invalid prefix")
		}
	}
	prior := []Entry{{Hidden: 9, private: "secret"}}
	if err := json.Unmarshal([]byte(full), &prior); err != nil {
		panic(err)
	}
	fmt.Println(prior[0].Hidden, prior[0].private)
	type Small struct {
		I int8
		U uint16
	}
	for _, raw := range []string{`[{"I":-128,"U":65535}]`, `[{"I":127,"U":0}]`, `[{"I":-129,"U":65536}]`, `[{"I":128,"U":1}]`, `[{"I":01,"U":1}]`, `[{"I":-0,"U":-1}]`, `[{"I":1,"U":18446744073709551616}]`} {
		var rows []Small
		err := json.Unmarshal([]byte(raw), &rows)
		b, e := json.Marshal(rows)
		if e != nil {
			panic(e)
		}
		fmt.Println(err != nil, string(b))
	}
	var nilPtr *[]Entry
	fmt.Println(json.Unmarshal([]byte(full), nilPtr) != nil)
}

// Keep all fields in declaration order so escaped strings and non-ASCII
// text exercise the specialized record decoder, including slice elements.
func checkQuoted() {
	type item struct {
		Name string
		Tags []string
	}
	for _, value := range []string{
		`"café del río 水 🌊"`, `"\t\n\f\b\r\"\\\/"`, `"\u0000\u2603"`,
		`"\ud83c\udf0a"`, `"\ud800x"`, `"\udfff"`, `"\u2028"`,
		"\"a\xffb\"", "\"\xc0\xaf\"", "\"\xed\xa0\x80\"", "\"\xf4\x90\x80\x80\"",
		`"\u12"`, `"\x41"`, "\"a\nb\"", `"unfinished\`,
	} {
		raw := []byte(`[{"Name":` + value + `,"Tags":["ok",` + value + `]}]`)
		var rows []item
		err := json.Unmarshal(raw, &rows)
		clear(raw)
		if err != nil {
			fmt.Println(err, rows == nil)
			continue
		}
		fmt.Printf("%q %q\n", rows[0].Name, rows[0].Tags)
	}
}

func decodeInto(raw string, dst any) error {
	return json.Unmarshal([]byte(raw), dst)
}

func checkDynamic() {
	var rows []Entry
	const raw = `[{"key":"á\n","delta":-3,"Count":7,"Active":true,"labels":["x"],"Codes":[1],"Flags":null}]`
	fmt.Println(decodeInto(raw, &rows), rows[0].Key, rows[0].Words)
	rows[0].Hidden = 5
	fmt.Println(decodeInto(raw, &rows), rows[0].Hidden)
	var other []struct {
		Key string `json:"key"`
	}
	fmt.Println(decodeInto(raw, &other), other[0].Key)
	var nilRows *[]Entry
	fmt.Println(decodeInto(raw, nilRows) != nil, decodeInto(raw, nil) != nil)
}

func checkASCII() {
	type row struct{ Text string }
	rows := make([]row, 256)
	for i := range rows {
		rows[i].Text = string(rune(i % 128))
	}
	rows[129].Text = "before\n水after"
	rows[130].Text = "<\xff>"
	const shared = "水\n<&>\""
	for i := 131; i < len(rows); i++ {
		rows[i].Text = shared
	}
	rows[141].Text = shared[:3]
	rows[142].Text = shared[:3]
	rows[143].Text = ""
	rows[144].Text = ""
	encoded, err := json.Marshal(rows)
	if err != nil {
		panic(err)
	}
	var dynamic any = rows
	want, err := json.Marshal(dynamic)
	if err != nil || string(encoded) != string(want) {
		panic("ASCII escaping")
	}
	fmt.Println(len(encoded))
}

// Check every ASCII escape, growth after an early escape, and malformed
// sequences after a valid escape. Source bytes must stay unchanged, and
// the decoded strings must survive reuse of that input buffer.
func checkEscapes() {
	type record struct{ S string }
	var encoded, plain strings.Builder
	for i := range 128 {
		fmt.Fprintf(&encoded, `\u%04x\u%04X`, i, i)
		plain.WriteByte(byte(i))
		plain.WriteByte(byte(i))
	}
	for _, test := range [][2]string{
		{encoded.String(), plain.String()},
		{`\n` + strings.Repeat("水", 128) + `\t\u003E`, "\n" + strings.Repeat("水", 128) + "\t>"},
		{strings.Repeat("A", 1025) + `\u0000\/`, strings.Repeat("A", 1025) + "\x00/"},
		{`\n\u0080\u00ff\ud83c\udf0a`, "\n\u0080\u00ff🌊"},
		{"\\r\xff\\n", "\r\ufffd\n"},
	} {
		raw := `[{"S":"` + test[0] + `"}]`
		b := []byte(raw)
		var rows []record
		if err := json.Unmarshal(b, &rows); err != nil || string(b) != raw {
			panic("escaped input")
		}
		clear(b)
		if len(rows) != 1 || rows[0].S != test[1] {
			panic("decoded escape")
		}
		fmt.Println(len(rows[0].S))
	}
	for _, broken := range []string{`\u00`, `\u00g0`, `\u000G`, `\v`, `\'`, "\x00", "\n", `\`} {
		var rows []record
		err := json.Unmarshal([]byte(`[{"S":"ok\n`+broken+`"}]`), &rows)
		fmt.Println(err, rows == nil)
	}
}

// Cross each decimal digit boundary, grow during repeated quotes and exercise
// the same operations inside lists. The interface call uses Go's general encoder.
func checkGrowth() {
	type row struct {
		I       int64
		U       uint64
		N       int8
		Numbers []int64
		Labels  []string
	}
	shared := strings.Repeat("\x00\n<\\\"", 80)
	var rows []row
	for power := uint64(1); ; power *= 10 {
		for _, n := range []uint64{power - 1, power, power + 1, ^power} {
			rows = append(rows, row{int64(n), n, int8(n), []int64{0, -int64(n), -1 << 63, 1<<63 - 1}, nil})
		}
		if power > ^uint64(0)/10 {
			break
		}
	}
	rows[0].Labels = []string{shared, shared, shared[:20], shared[:20], "水", "水", "\xff"}
	rows[1].Labels = []string{strings.Repeat("<", 4096), shared, shared}
	got, err := json.Marshal(rows)
	if err != nil {
		panic(err)
	}
	var dynamic any = rows
	want, err := json.Marshal(dynamic)
	if err != nil || string(got) != string(want) {
		panic("record growth")
	}
	fmt.Println(len(got))
}
