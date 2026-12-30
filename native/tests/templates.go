package main

import (
	"html/template"
	"os"
)

type User struct{ Name string }
type Profile struct{ *User }

func render(body string, x any) error {
	t := template.Must(template.New("page").Parse(body))
	return t.Execute(os.Stdout, x)
}

func main() {
	for _, test := range []struct {
		body string
		data any
	}{
		{`<b>{{.Name}}</b>`, Profile{&User{`<Sam & Jo>`}}},
		{`{{range slice . 1 3 4}}[{{.}}]{{end}}`, []int{55, 22, 33, 44}},
		{`{{range .}}{{.}}{{end}}`, 3},
		{`{{range $i,$v := .}}{{$i}}={{$v}}{{end}}`, func(yield func(int, string) bool) { yield(7, "&") }},
	} {
		if err := render(test.body, test.data); err != nil {
			panic(err)
		}
	}
	if render(`{{.Name}}`, Profile{}) == nil {
		panic("nil embedded pointer accepted")
	}
}
