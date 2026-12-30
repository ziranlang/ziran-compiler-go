// Exercise the HTTP client and server across a local Unix socket. Every
// request goes to this listener, including redirects and package-level calls.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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

func requests() {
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
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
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

// Use an ephemeral Ed25519 certificate and the standard Go TLS handshake.
// The file-backed server uses a private temporary directory.
func credentials() (tls.Certificate, *x509.CertPool) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	must(err)
	now := time.Now()
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{"localhost"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	raw, err := x509.CreateCertificate(rand.Reader, leaf, leaf, pub, key)
	must(err)
	parsed, err := x509.ParseCertificate(raw)
	must(err)
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key, Leaf: parsed}, roots
}

func secure(fromFiles bool) {
	cert, roots := credentials()
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix"})
	must(err)
	listener.SetUnlinkOnClose(false)
	addr := listener.Addr().String()
	var serverLog bytes.Buffer
	server := &http.Server{
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}},
		ErrorLog:  log.New(&serverLog, "", 0),
		Handler: http.TimeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, r.TLS.ServerName, " ", r.URL.Path)
		}), 10*time.Second, "expired"),
	}
	stopped := make(chan error, 1)
	if fromFiles {
		dir, err := os.MkdirTemp("", "go-https-")
		must(err)
		defer os.RemoveAll(dir)
		crt, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
		der, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
		must(err)
		must(os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0600))
		must(os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600))
		go func() { stopped <- http.ServeTLS(listener, server.Handler, crt, key) }()
	} else {
		go func() { stopped <- server.ServeTLS(listener, "", "") }()
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", addr)
		},
		TLSClientConfig: &tls.Config{RootCAs: roots},
	}
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second}
	resp, err := client.Get("https://localhost/secure")
	must(err)
	body, err := io.ReadAll(resp.Body)
	must(err)
	must(resp.Body.Close())
	fmt.Println(resp.StatusCode, string(body), resp.TLS.Version == tls.VersionTLS13, len(resp.TLS.VerifiedChains))
	if fromFiles {
		client.CloseIdleConnections()
		must(listener.Close())
		fmt.Println(errors.Is(<-stopped, net.ErrClosed))
		return
	}
	_, err = client.Get("https://127.0.0.1/reject")
	var mismatch x509.HostnameError
	if !errors.As(err, &mismatch) {
		panic(fmt.Sprint("expected hostname rejection, got ", err))
	}
	fmt.Println(mismatch.Host)
	client.CloseIdleConnections()
	must(server.Close())
	fmt.Println(<-stopped == http.ErrServerClosed)
}

// Exercise the package-level server and route a request through a configured
// proxy on the same local socket. The server returns the absolute request URI.
func proxy() {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix"})
	must(err)
	l.SetUnlinkOnClose(false)
	addr := l.Addr().String()
	stopped := make(chan error, 1)
	go func() {
		stopped <- http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, r.RequestURI)
		}))
	}()
	u, err := url.Parse(endpoint)
	must(err)
	t := &http.Transport{Proxy: http.ProxyURL(u), DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", addr)
	}}
	req := request("/proxy")
	local, err := http.ProxyFromEnvironment(req)
	must(err)
	fmt.Println(local == nil)
	read(t.RoundTrip(req))
	t.CloseIdleConnections()
	must(l.Close())
	fmt.Println(errors.Is(<-stopped, net.ErrClosed))
}

func main() {
	requests()
	proxy()
	secure(false)
	secure(true)
}
