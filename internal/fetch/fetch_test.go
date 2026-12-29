package fetch_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

func request(n *testnet.Net, raw string) fetch.Request {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return fetch.Request{URL: u, UserAgent: "TestBot/1", MaxBytes: 1 << 20, Route: egress.Route{Guard: n.Guard}}
}

func wantCode(t *testing.T, err error, want fault.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %s", want)
	}
	if got := fault.From(err, fault.Internal).Code; got != want {
		t.Errorf("got %s (%v), want %s", got, err, want)
	}
}

func TestRedirectsAreChecked(t *testing.T) {
	n := testnet.New(t)
	n.Name("intranet.example", "10.0.0.8")
	n.Serve(t, "site.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Query().Get("to"), http.StatusFound)
	}))
	for to, want := range map[string]fault.Code{
		"http://127.0.0.1/":                         fault.AddressNotAllowed,
		"http://169.254.169.254/latest/":            fault.AddressNotAllowed,
		"http://intranet.example/":                  fault.AddressNotAllowed,
		"http://[::ffff:10.0.0.1]/":                 fault.AddressNotAllowed,
		"http://site.example:22/":                   fault.AddressNotAllowed,
		"file:///etc/passwd":                        fault.InvalidURL,
		"http://user:pw@site.example/":              fault.InvalidURL,
		"http://nowhere.example/":                   fault.DNSFailed,
		"http://site.example/?to=http://127.0.0.1/": fault.AddressNotAllowed,
	} {
		_, err := fetch.Get(t.Context(), request(n, "http://site.example/?to="+url.QueryEscape(to)))
		wantCode(t, err, want)
	}
	n.Serve(t, "loop.example", http.RedirectHandler("/again", http.StatusFound))
	_, err := fetch.Get(t.Context(), request(n, "http://loop.example/"))
	wantCode(t, err, fault.TooManyRedirects)
}

func TestHeadersDoNotComeBack(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "http://b.example/", http.StatusFound)
		} else if r.Header.Get("Authorization") != "" {
			t.Error("another site chose the address, and the headers went there")
		}
	}))
	n.Serve(t, "b.example", http.RedirectHandler("http://a.example/delete", http.StatusFound))
	r := request(n, "http://a.example/")
	r.Headers = map[string]string{"Authorization": "Bearer x"}
	if _, err := fetch.Get(t.Context(), r); err != nil {
		t.Error(err)
	}
}

func TestHeadersStayWithTheirOrigin(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer x" || r.Header.Get("User-Agent") != "TestBot/1" {
			t.Errorf("the site saw %v", r.Header)
		}
		http.SetCookie(w, &http.Cookie{Name: "seen", Value: "1"})
		if _, err := r.Cookie("seen"); err != nil {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		http.Redirect(w, r, "http://b.example/", http.StatusFound)
	}))
	n.Serve(t, "b.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Api-Key") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("another origin saw %v", r.Header)
		}
		io.WriteString(w, "ok")
	}))
	r := request(n, "http://a.example/")
	r.Headers = map[string]string{"authorization": "Bearer x", "X-Api-Key": "k"}
	resp, err := fetch.Get(t.Context(), r)
	if err != nil || string(resp.Body) != "ok" || resp.URL.Host != "b.example" {
		t.Errorf("got %+v, %v", resp, err)
	}
}

func TestCheckHeaders(t *testing.T) {
	for _, h := range []map[string]string{
		{"X-A": "1\r\nX-B: 2"}, {"X-A\r\nX-B": "1"}, {"": "1"}, {"X A": "1"}, {"X-A": "\x00"},
		{"host": "evil"}, {"Connection": "close"}, {"Proxy-Authorization": "x"}, {"transfer-encoding": "chunked"},
		{"Content-Length": "5"}, {"Upgrade": "h2c"}, {"User-Agent": "Googlebot"}, {"X-Long": strings.Repeat("a", 40<<10)},
	} {
		if fetch.CheckHeaders(h) == nil {
			t.Errorf("%.60v was accepted", h)
		}
	}
	if err := fetch.CheckHeaders(map[string]string{"Authorization": "Bearer x", "Accept-Language": "de", "Cookie": "a=b"}); err != nil {
		t.Error(err)
	}
}

func compress(t *testing.T, encoding string, r io.Reader) []byte {
	t.Helper()
	var b bytes.Buffer
	var w io.WriteCloser
	switch encoding {
	case "gzip":
		w = gzip.NewWriter(&b)
	case "br":
		w = brotli.NewWriterLevel(&b, 5)
	case "zstd":
		w, _ = zstd.NewWriter(&b)
	}
	if _, err := io.Copy(w, r); err != nil {
		t.Fatal(err)
	}
	w.Close()
	return b.Bytes()
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestCompression(t *testing.T) {
	n := testnet.New(t)
	bodies := map[string][]byte{}
	for _, encoding := range []string{"gzip", "br", "zstd"} {
		bodies["/ok/"+encoding] = compress(t, encoding, strings.NewReader("grüße"))
		bodies["/bomb/"+encoding] = compress(t, encoding, io.LimitReader(zeros{}, 40<<20))
	}
	n.Serve(t, "site.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		w.Write(bodies[r.URL.Path])
	}))
	for path, body := range bodies {
		resp, err := fetch.Get(t.Context(), request(n, "http://site.example"+path))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if strings.HasPrefix(path, "/ok/") {
			if string(resp.Body) != "grüße" || resp.Truncated || resp.Bytes != int64(len(body)) {
				t.Errorf("%s: got %q, truncated %v, %d bytes", path, resp.Body, resp.Truncated, resp.Bytes)
			}
			continue
		}
		if !resp.Truncated || len(resp.Body) > 1<<20 {
			t.Errorf("%s: unpacked %d bytes, truncated %v", path, len(resp.Body), resp.Truncated)
		}
	}
	_, err := fetch.Get(t.Context(), request(n, "http://site.example/odd/compress"))
	wantCode(t, err, fault.UnsupportedContent)
}

func TestSizeLimit(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "big.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.Copy(w, io.LimitReader(zeros{}, 1<<30))
	}))
	resp, err := fetch.Get(t.Context(), request(n, "http://big.example/"))
	if err != nil || !resp.Truncated || len(resp.Body) != 1<<20 {
		t.Errorf("%v, %+v", err, resp)
	}
}

func TestSlowServer(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "slow.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for {
			if _, err := w.Write([]byte("x")); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := fetch.Get(ctx, request(n, "http://slow.example/"))
	wantCode(t, err, fault.Timeout)
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

func TestConnectionErrors(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "tls.example", testnet.Page("x"))
	_, err := fetch.Get(t.Context(), request(n, "https://tls.example/"))
	wantCode(t, err, fault.TLSFailed)

	n.Name("down.example", "93.184.215.200")
	_, err = fetch.Get(t.Context(), request(n, "http://down.example/"))
	wantCode(t, err, fault.ConnectFailed)

	rude, _ := net.Listen("tcp", "127.0.0.1:0")
	defer rude.Close()
	go func() {
		for {
			conn, err := rude.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	n.Listen("rude.example", 80, rude.Addr().String())
	_, err = fetch.Get(t.Context(), request(n, "http://rude.example/"))
	wantCode(t, err, fault.ConnectFailed)
	if !strings.Contains(err.Error(), "closed") {
		t.Errorf("got %v", err)
	}
}

func TestUpstreamErrors(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "site.example", testnet.Page("hello"))
	n.Name("intranet.example", "10.0.0.8")
	for scheme, start := range map[string]func(testing.TB, string, string) *testnet.Upstream{"http": n.HTTPProxy, "socks5": n.SOCKSProxy} {
		up := start(t, "me", "s3cret")
		r := request(n, "http://site.example/")
		var err error
		if r.Route.Upstream, err = egress.ParseUpstream(scheme + "://me:s3cret@" + up.Addr); err != nil {
			t.Fatal(err)
		}
		resp, err := fetch.Get(t.Context(), r)
		if err != nil || string(resp.Body) != "hello" {
			t.Errorf("%s: %+v, %v", scheme, resp, err)
		}
		r.URL.Host = "intranet.example"
		_, err = fetch.Get(t.Context(), r)
		wantCode(t, err, fault.AddressNotAllowed)
		if got := up.Hosts(); len(got) != 1 {
			t.Errorf("%s: the proxy was asked for %v", scheme, got)
		}

		r.Route.Upstream.User = url.UserPassword("me", "wrong")
		r.URL = &url.URL{Scheme: "https", Host: "site.example"}
		_, err = fetch.Get(t.Context(), r)
		wantCode(t, err, fault.ProxyFailed)
	}
}

func TestText(t *testing.T) {
	for name, tc := range map[string]struct{ contentType, body, want string }{
		"header":         {"text/html; charset=iso-8859-1", "caf\xe9", "café"},
		"meta":           {"text/html", `<meta charset="windows-1251">` + "\xcf\xf0\xe8\xe2\xe5\xf2", `<meta charset="windows-1251">Привет`},
		"shift_jis":      {"text/html; charset=shift_jis", "\x93\xfa\x96\x7b", "日本"},
		"no charset":     {"text/html", "日本", "日本"},
		"byte order":     {"text/html", "\xef\xbb\xbfhi", "hi"},
		"broken utf-8":   {"text/html; charset=utf-8", "a\xffb", "a\uFFFDb"},
		"legacy unnamed": {"text/html", "caf\xe9", "café"},
	} {
		r := fetch.Response{Header: http.Header{"Content-Type": {tc.contentType}}, Body: []byte(tc.body)}
		if got := r.Text(); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
