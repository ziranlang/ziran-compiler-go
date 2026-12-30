package main

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func contents(f io.ReadCloser) string {
	data, err := io.ReadAll(f)
	must(err)
	must(f.Close())
	return string(data)
}

func upload() *http.Request {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	must(writer.WriteField("tag", "test"))
	f, err := writer.CreateFormFile("data", "note.txt")
	must(err)
	_, err = io.WriteString(f, "hello")
	must(err)
	must(writer.Close())
	r := httptest.NewRequest("POST", "/", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	return r
}

func forms() {
	r := upload()
	must(r.ParseMultipartForm(1024))
	f, h, err := r.FormFile("data")
	must(err)
	fmt.Println(r.FormValue("tag"), h.Filename, h.Size, contents(f))
	must(r.MultipartForm.RemoveAll())
	reader, err := upload().MultipartReader()
	must(err)
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		must(err)
		fmt.Println(part.FormName(), part.FileName(), contents(part))
	}
}

func files(dir string) {
	name := filepath.Join(dir, "note.txt")
	must(os.WriteFile(name, []byte("hello"), 0600))
	d := http.Dir(dir)
	fs := os.DirFS(dir)
	f, err := d.Open("/note.txt")
	must(err)
	fmt.Println(contents(f))
	for _, handler := range []http.Handler{
		http.FileServer(http.FS(fs)), http.FileServerFS(fs),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, name) }),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, fs, "note.txt") }),
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/note.txt", nil))
		fmt.Println(w.Code, w.Body.String())
	}
	registered := &http.Transport{}
	registered.RegisterProtocol("file", http.NewFileTransportFS(fs))
	for _, transport := range []http.RoundTripper{registered, http.NewFileTransport(d), http.NewFileTransportFS(fs)} {
		r, err := http.NewRequest("GET", "file:///note.txt", nil)
		must(err)
		res, err := transport.RoundTrip(r)
		must(err)
		fmt.Println(res.StatusCode, contents(res.Body))
	}
}

func main() {
	forms()
	dir, err := os.MkdirTemp(".", "http-files-")
	must(err)
	defer os.RemoveAll(dir)
	files(dir)
}
