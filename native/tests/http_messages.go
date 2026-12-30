package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func headers() {
	h := http.Header{}
	h.Add("x-test", "one")
	h.Add("X-Test", "two")
	h.Set("content-type", "text/plain")
	clone := h.Clone()
	clone.Del("x-test")
	fmt.Println(http.CanonicalHeaderKey("x-test"), h.Get("Content-Type"), h.Values("X-Test"), clone.Get("X-Test"))
	var buf bytes.Buffer
	must(h.Write(&buf))
	must(h.WriteSubset(&buf, map[string]bool{"X-Test": true}))
	fmt.Print(buf.String())
	fmt.Println(http.StatusText(418), http.StatusText(999), http.DetectContentType([]byte("<html>")))
	fmt.Println(http.ParseHTTPVersion("HTTP/1.1"))
	fmt.Println(http.ParseTime("Sun, 06 Nov 1994 08:49:37 GMT"))
	var p http.Protocols
	p.SetHTTP1(true)
	p.SetHTTP2(true)
	p.SetUnencryptedHTTP2(false)
	fmt.Println(p.String(), p.HTTP1(), p.HTTP2(), p.UnencryptedHTTP2(), http.StateActive.String())
	e := http.ProtocolError{ErrorString: "bad header"}
	fmt.Println(e.Error(), e.Is(http.ErrNotSupported))
	fmt.Println((&http.MaxBytesError{Limit: 1}).Error())
}

func cookies() {
	c, err := http.ParseSetCookie("theme=dark; Path=/; Secure; HttpOnly; SameSite=Lax")
	must(err)
	fmt.Println(c.Valid(), c.String())
	fmt.Println(http.ParseCookie("a=1; theme=light"))
	r, err := http.NewRequest("GET", "https://example.org/", nil)
	must(err)
	r.AddCookie(c)
	r.AddCookie(&http.Cookie{Name: "theme", Value: "blue"})
	fmt.Println(r.Cookie("theme"))
	fmt.Println(r.Cookies(), r.CookiesNamed("theme"))
}

func request() {
	ctx := context.Background()
	r, err := http.NewRequestWithContext(ctx, "POST", "https://example.org/search?q=a", strings.NewReader("q=b&lang=en"))
	must(err)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("User-Agent", "go-test")
	r.Header.Set("Referer", "https://example.org/")
	r.SetBasicAuth("user", "pass")
	fmt.Println(r.BasicAuth())
	fmt.Println(r.UserAgent(), r.Referer(), r.ProtoAtLeast(1, 1))
	clone := r.Clone(ctx)
	clone.SetPathValue("key", "new")
	fmt.Println(r.PathValue("key"), clone.PathValue("key"), r.WithContext(ctx).Context() == ctx)
	var buf bytes.Buffer
	must(r.Write(&buf))
	fmt.Print(buf.String())
	parsed, err := http.ReadRequest(bufio.NewReader(&buf))
	must(err)
	must(parsed.ParseForm())
	fmt.Println(parsed.FormValue("q"), parsed.PostFormValue("lang"), parsed.Form["q"])
	proxy, err := http.NewRequest("GET", "http://example.org/hello", nil)
	must(err)
	must(proxy.WriteProxy(&buf))
	fmt.Print(buf.String())
	res, err := http.ReadResponse(bufio.NewReader(strings.NewReader("HTTP/1.1 302 Found\r\nLocation: /next\r\nSet-Cookie: id=3\r\nContent-Length: 2\r\n\r\nok")), proxy)
	must(err)
	fmt.Println(res.Cookies(), res.ProtoAtLeast(1, 1))
	fmt.Println(res.Location())
	buf.Reset()
	must(res.Write(&buf))
	fmt.Print(buf.String())
	must(res.Body.Close())
	body := http.MaxBytesReader(nil, io.NopCloser(strings.NewReader("abc")), 2)
	fmt.Println(io.ReadAll(body))
	must(body.Close())
}

func main() {
	headers()
	cookies()
	request()
}
