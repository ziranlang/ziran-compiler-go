package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

func show(w *httptest.ResponseRecorder) {
	h := w.Header()
	fmt.Printf("%d %q %q %q %q %q\n", w.Code, w.Body.String(), h.Get("Allow"), h.Get("Location"), h.Get("Set-Cookie"), h.Get("Content-Range"))
}

func routes() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{name}", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "theme", Value: "dark", Path: "/"})
		fmt.Fprintf(w, "%s %s", r.Pattern, r.PathValue("name"))
	})
	mux.Handle("/old", http.RedirectHandler("/new", http.StatusPermanentRedirect))
	mux.Handle("/files/", http.StripPrefix("/files", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Path)
	})))
	for _, path := range []string{"/items/a%2Fb", "/old", "/files/x", "/missing"} {
		r := httptest.NewRequest("GET", path, nil)
		_, pat := mux.Handler(r)
		fmt.Println(pat)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		show(w)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PUT", "/items/a", nil))
	show(w)
	http.Handle("/missing", http.NotFoundHandler())
	http.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "gone", 410) })
	for _, path := range []string{"/missing", "/gone"} {
		w = httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		show(w)
	}
}

func bodies() {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		fmt.Fprint(w, r.URL.Query().Get("color"), string(body), err)
	})
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/?id=1;color=red", strings.NewReader("abcd"))
	http.AllowQuerySemicolons(http.MaxBytesHandler(h, 2)).ServeHTTP(w, r)
	show(w)
	r = httptest.NewRequest("GET", "/abc", nil)
	r.Header.Set("Range", "bytes=2-4")
	w = httptest.NewRecorder()
	http.ServeContent(w, r, "a.txt", time.Unix(1, 0), strings.NewReader("abcdef"))
	show(w)
	c := http.NewResponseController(w)
	fmt.Println(c.Flush(), w.Flushed, c.EnableFullDuplex(), c.SetReadDeadline(time.Time{}), c.SetWriteDeadline(time.Time{}))
	_, _, err := c.Hijack()
	fmt.Println(err)
	w = httptest.NewRecorder()
	http.Redirect(w, r, "../there", 302)
	show(w)
	w = httptest.NewRecorder()
	http.NotFound(w, r)
	show(w)
}

func origins() {
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "denied", 403) }))
	if err := guard.AddTrustedOrigin("https://trusted.example.org"); err != nil {
		panic(err)
	}
	guard.AddInsecureBypassPattern("POST /public")
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for _, test := range []struct{ path, origin string }{{"/private", "other"}, {"/private", "trusted"}, {"/public", "other"}} {
		r := httptest.NewRequest("POST", test.path, nil)
		r.Header.Set("Origin", "https://"+test.origin+".example.org")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		fmt.Println(guard.Check(r))
		w := httptest.NewRecorder()
		guard.Handler(h).ServeHTTP(w, r)
		show(w)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	show(w)
}

func main() {
	routes()
	bodies()
	origins()
}
