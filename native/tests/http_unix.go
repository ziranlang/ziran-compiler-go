// Exercise the HTTP client and server across a local Unix socket. Every
// request goes to this listener, including redirects and package-level calls.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func read(r *http.Response, err error) {
	must(err)
	body, err := io.ReadAll(r.Body)
	must(err)
	must(r.Body.Close())
	fmt.Printf("%s %d %q\n", r.Proto, r.StatusCode, body)
}

const endpoint = "http://localhost"

func request(path string) *http.Request {
	r, err := http.NewRequest("GET", endpoint+path, nil)
	must(err)
	return r
}

func single(t *http.Transport) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := t.NewClientConn(ctx, "http", "localhost:80")
	must(err)
	must(c.Reserve())
	fmt.Println(c.Available(), c.InFlight(), c.Reserve() != nil)
	released := make(chan bool, 1)
	c.SetStateHook(func(cc *http.ClientConn) {
		if cc.Available() == 1 {
			select {
			case released <- true:
			default:
			}
		}
	})
	c.Release()
	select {
	case <-released:
	case <-ctx.Done():
		panic(ctx.Err())
	}
	c.SetStateHook(nil)
	must(c.Reserve())
	read(c.RoundTrip(request("/single")))
	must(c.Close())
	fmt.Println(c.Err() != nil, c.Available(), c.InFlight(), c.Reserve() != nil)
}

func main() {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix"})
	must(err)
	l.SetUnlinkOnClose(false)
	address := l.Addr().String()
	mux := http.NewServeMux()
	mux.Handle("/old", http.RedirectHandler("/get", http.StatusFound))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		must(err)
		fmt.Fprintf(w, "%s %s %s", r.Method, r.URL.Path, data)
	})
	started := make(chan bool, 1)
	mux.HandleFunc("/cancel", func(w http.ResponseWriter, r *http.Request) {
		started <- true
		<-r.Context().Done()
	})
	server := &http.Server{Handler: mux}
	stopped := make(chan error, 1)
	shutdown := make(chan bool, 1)
	server.RegisterOnShutdown(func() { shutdown <- true })
	go func() { stopped <- server.Serve(l) }()
	t := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "unix", address)
	}}
	client := &http.Client{Transport: t, Timeout: 5 * time.Second}
	read(client.Get(endpoint + "/old"))
	read(client.Head(endpoint + "/head"))
	read(client.Post(endpoint+"/post", "text/plain", strings.NewReader("payload")))
	form := url.Values{"text": {"one two", "&"}}
	read(client.PostForm(endpoint+"/form", form))
	read(client.Do(request("/do")))
	client.CloseIdleConnections()
	single(t)
	clone := t.Clone()
	read(clone.RoundTrip(request("/clone")))
	clone.CloseIdleConnections()
	cancelReq := request("/cancel")
	done := make(chan error, 1)
	go func() { _, err := t.RoundTrip(cancelReq); done <- err }()
	<-started
	t.CancelRequest(cancelReq)
	fmt.Println(<-done != nil)
	server.SetKeepAlivesEnabled(false)
	http.DefaultTransport = t
	read(http.Get(endpoint + "/get"))
	read(http.Head(endpoint + "/head"))
	read(http.Post(endpoint+"/post", "text/plain", strings.NewReader("payload")))
	read(http.PostForm(endpoint+"/form", form))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	must(server.Shutdown(ctx))
	fmt.Println(<-stopped == http.ErrServerClosed, <-shutdown)
	must(server.Close())
}
