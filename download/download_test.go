package download_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/download"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

func client(n *testnet.Net) *download.Client {
	return &download.Client{Resolver: n.Guard.Resolver, Dial: n.Guard.Dial}
}

// raw answers every connection with the same bytes and keeps what was sent.
func raw(t *testing.T, n *testnet.Net, host, answer string) *string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	n.Listen(host, 80, l.Addr().String())
	sent := new(string)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			b := make([]byte, 64<<10)
			k, _ := c.Read(b)
			*sent = string(b[:k])
			io.WriteString(c, answer)
			c.Close()
		}
	}()
	return sent
}

func TestDo(t *testing.T) {
	n := testnet.New(t)
	sent := raw(t, n, "a.example", "HTTP/1.1 103 Early Hints\r\nLink: x\r\n\r\nHTTP/1.1 302 Found\r\nX-b: 2\r\nSet-Cookie: a\r\nset-cookie: \xe9\r\nLocation: http://127.0.0.1/\r\nContent-Length: 5\r\n\r\nhello")
	r, err := client(n).Do(t.Context(), download.Request{
		URL: "http://a.example/x y?q#f", Method: "POST", Headers: []download.Header{{"x-Own", "é"}, {"Accept", "*/*"}}, Body: []byte("b=1"), MaxBytes: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "POST /x%20y?q HTTP/1.1\r\nx-Own: \xe9\r\nAccept: */*\r\nHost: a.example\r\nConnection: close\r\nContent-Length: 3\r\n\r\nb=1"; *sent != want {
		t.Errorf("sent %q\nwant %q", *sent, want)
	}
	if r.Status != 302 || string(r.Body) != "hell" || !r.Truncated || r.URL != "http://a.example/x%20y?q" || r.Get("LOCATION") != "http://127.0.0.1/" ||
		len(r.Headers) != 5 || r.Headers[0] != (download.Header{Name: "X-b", Value: "2"}) || r.Headers[2] != (download.Header{Name: "set-cookie", Value: "é"}) {
		t.Errorf("%+v", r)
	}
	if len(n.Dialled()) != 1 {
		t.Errorf("a redirect was followed: %v", n.Dialled())
	}
}

func TestBodies(t *testing.T) {
	n := testnet.New(t)
	for host, c := range map[string]struct {
		answer, body string
		cut          bool
		err          error
	}{
		"whole.example":  {"HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\n0123456789", "0123456789", false, nil},
		"longer.example": {"HTTP/1.1 200 OK\r\nContent-Length: 11\r\n\r\n01234567890", "0123456789", true, nil},
		"short.example":  {"HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\n0", "", false, download.ErrAborted},
		"chunks.example": {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nab\r\n0\r\n\r\n", "ab", false, nil},
		"cut.example":    {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nab\r\n", "", false, download.ErrAborted},
		"gzip.example":   {"HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\n\r\n\x1f\x8b", "\x1f\x8b", false, nil},
		"empty.example":  {"HTTP/1.1 204 No Content\r\n\r\n", "", false, nil},
	} {
		raw(t, n, host, c.answer)
		r, err := client(n).Do(t.Context(), download.Request{URL: "http://" + host, MaxBytes: 10})
		if !errors.Is(err, c.err) {
			t.Errorf("%s: %v", host, err)
		} else if err == nil && (string(r.Body) != c.body || r.Truncated != c.cut) {
			t.Errorf("%s: %q, %v", host, r.Body, r.Truncated)
		}
	}
	for host, answer := range map[string]string{
		"nothing.example": "", "nonsense.example": "hello\r\n\r\n", "upgrade.example": "HTTP/1.1 101 Switching Protocols\r\n\r\n",
		"long.example": "HTTP/1.1 200 OK\r\nX: " + strings.Repeat("x", 300<<10), "interim.example": strings.Repeat("HTTP/1.1 103 x\r\n\r\n", 11),
	} {
		raw(t, n, host, answer)
		if r, err := client(n).Do(t.Context(), download.Request{URL: "http://" + host, MaxBytes: 10}); err == nil {
			t.Errorf("%s: %+v", host, r)
		}
	}
}

// TestGuard has addresses that must not be reached. testnet fails if one is.
func TestGuard(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("x"))
	n.Name("mixed.example", "93.184.215.14", "10.0.0.1")
	n.Name("private.example", "::ffff:127.0.0.1")
	n.Name("nat.example", "64:ff9b::7f00:1")
	c := client(n)
	for _, u := range []string{
		"http://127.0.0.1/", "http://2130706433/", "http://0x7f.1/", "http://[::1]/", "http://[::ffff:7f00:1]/", "http://169.254.169.254/",
		"http://mixed.example/", "http://private.example/", "http://nat.example/", "http://a.example:81/", "http://a.example:0/",
		"http://u:p@a.example/", "ftp://a.example/", "a.example", "",
	} {
		if r, err := c.Do(t.Context(), download.Request{URL: u}); err == nil {
			t.Errorf("%s: %+v", u, r)
		} else if code := download.Code(err); code != "address_not_allowed" && code != "invalid_url" {
			t.Errorf("%s: %v", u, err)
		}
	}
	if len(n.Dialled()) > 0 {
		t.Error(n.Dialled())
	}
	c.AnyPort = true
	if _, err := c.Do(t.Context(), download.Request{URL: "http://127.0.0.1:8080/"}); download.Code(err) != "address_not_allowed" {
		t.Error(err)
	}
	c.Refuse = func(a netip.Addr) bool { return a.Is4() }
	if _, err := c.Do(t.Context(), download.Request{URL: "http://a.example/"}); download.Code(err) != "address_not_allowed" {
		t.Error(err)
	}
	c.Refuse = func(netip.Addr) bool { return false }
	if c.Allowed(netip.MustParseAddr("10.0.0.1")) {
		t.Error("Refuse opened a private address")
	}
	// The site's certificate is one that nobody trusts.
	if _, err := client(n).Do(t.Context(), download.Request{URL: "https://a.example/"}); err == nil {
		t.Error("a bad certificate was taken")
	}
}

func TestHeadersAndTime(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(time.Second) }))
	for _, h := range []download.Header{{"a b", "x"}, {"", "x"}, {"a", "x\r\nHost: b"}, {"a", "€"}, {"a\n", "x"},
		{"Transfer-Encoding", "chunked"}, {"transfer-encoding", "identity"}, {"Content-Length", "1"}, {"content-length", "+0"}, {"Content-Length", ""}} {
		_, err := client(n).Do(t.Context(), download.Request{URL: "http://a.example/", Headers: []download.Header{h}})
		if _, ok := errors.AsType[*download.InvalidHeaderError](err); !ok {
			t.Errorf("%q: %v", h, err)
		}
	}
	if _, err := client(n).Do(t.Context(), download.Request{URL: "http://a.example/", Method: "GET / HTTP/1.1\r\nX:"}); err == nil {
		t.Error("a bad method was sent")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := client(n).Do(ctx, download.Request{URL: "http://a.example/"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
}

// TestOldServer has one that knows only a key exchange that Go does not use by itself.
func TestOldServer(t *testing.T) {
	n := testnet.New(t)
	s := httptest.NewUnstartedServer(testnet.Page("old"))
	s.TLS = &tls.Config{MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_128_GCM_SHA256}}
	s.StartTLS()
	defer s.Close()
	n.Listen("example.com", 443, s.Listener.Addr().String())
	c := client(n)
	c.Roots = x509.NewCertPool()
	c.Roots.AddCert(s.Certificate())
	r, err := c.Do(t.Context(), download.Request{URL: "https://example.com/", MaxBytes: 10})
	if err != nil || string(r.Body) != "old" {
		t.Error(r, err)
	}
}

// TestSlowConnect has a server that takes longer to answer than one of several addresses may.
func TestSlowConnect(t *testing.T) {
	n := testnet.New(t)
	raw(t, n, "slow.example", "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
	c := client(n)
	c.Dial = func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
		select {
		case <-time.After(5500 * time.Millisecond):
			return n.Guard.Dial(ctx, addr)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if r, err := c.Do(t.Context(), download.Request{URL: "http://slow.example/", MaxBytes: 10}); err != nil || string(r.Body) != "ok" {
		t.Error(r, err)
	}
}

// TestLengthOfItsOwn sends a length that is right, once.
func TestLengthOfItsOwn(t *testing.T) {
	n := testnet.New(t)
	sent := raw(t, n, "a.example", "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n")
	length := download.Header{Name: "content-length", Value: "3"}
	r := download.Request{URL: "http://a.example/", Method: "POST", Headers: []download.Header{length}, Body: []byte("b=1")}
	if _, err := client(n).Do(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if strings.Count(strings.ToLower(*sent), "content-length") != 1 {
		t.Errorf("sent %q", *sent)
	}
	r.Headers = append(r.Headers, length)
	if _, err := client(n).Do(t.Context(), r); err == nil {
		t.Error("the length was sent twice")
	}
}

func TestFoldedHeaders(t *testing.T) {
	n := testnet.New(t)
	raw(t, n, "a.example", "HTTP/1.1 200 OK\r\nX: a\r\n  b\r\n\tc \r\nY: d\r\nZ:\r\n e\r\nContent-Length: 0\r\n\r\n")
	r, err := client(n).Do(t.Context(), download.Request{URL: "http://a.example/"})
	if err != nil || r.Get("X") != "a b c" || r.Get("Y") != "d" || r.Get("Z") != " e" || len(r.Headers) != 4 {
		t.Errorf("%+v, %v", r, err)
	}
	raw(t, n, "large.example", "HTTP/1.1 200 OK\r\nX: a\r\n"+strings.Repeat(" \n", 30<<10)+"Content-Length: 0\r\n\r\n")
	start := time.Now()
	if _, err := client(n).Do(t.Context(), download.Request{URL: "http://large.example/"}); err != nil || time.Since(start) > time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
	raw(t, n, "larger.example", "HTTP/1.1 200 OK\r\nX: a\r\n"+strings.Repeat(" \n", 130_000)+"Content-Length: 0\r\n\r\n")
	start = time.Now()
	if _, err := client(n).Do(t.Context(), download.Request{URL: "http://larger.example/"}); download.Code(err) != "http_error" || time.Since(start) > time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}

// TestContent has servers that compress although nobody asked for it, some of them badly.
func TestContent(t *testing.T) {
	const page = "<p>Fresh bread"
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	io.WriteString(w, strings.Repeat(page, 100))
	w.Close()
	whole := strings.Repeat(page, 100)
	picture := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00\x01\xfe\xff", 900)
	for name, tc := range map[string]struct {
		encoding, body, want string
		start, cut, fails    bool // start is for a body that is only the start of one
	}{
		"gzip":       {encoding: "gzip", body: packed.String(), want: whole},
		"none":       {body: page, want: page},
		"a lie":      {encoding: "gzip", body: page, want: page},
		"too early":  {encoding: "gzip", body: packed.String()[:packed.Len()-9], fails: true},
		"its start":  {encoding: "gzip", body: packed.String()[:packed.Len()-9], start: true, cut: true},
		"and more":   {encoding: "gzip", body: packed.String() + "\r\n and what a server adds", want: whole},
		"unreadable": {encoding: "compress", body: page, fails: true},
		// These have no mark that says that they are none.
		"data as deflate":       {encoding: "deflate", body: `{"a": "cafe", "b": [1, 2]}`, want: `{"a": "cafe", "b": [1, 2]}`},
		"page as deflate":       {encoding: "deflate", body: "\n" + whole, want: "\n" + whole},
		"word as deflate":       {encoding: "deflate", body: "ready", fails: true},
		"data as brotli":        {encoding: "br", body: `{"a": [1, 2, 3, 4]}`, want: `{"a": [1, 2, 3, 4]}`},
		"marked page as brotli": {encoding: "br", body: "\xef\xbb\xbf" + whole, want: "\xef\xbb\xbf" + whole},
		"picture as deflate":    {encoding: "deflate", body: picture, fails: true},
		"its start as deflate":  {encoding: "deflate", body: picture, start: true, fails: true},
		"picture as brotli":     {encoding: "br", body: picture, fails: true},
	} {
		r := download.Response{Body: []byte(tc.body), Truncated: tc.start}
		if tc.encoding != "" {
			r.Headers = []download.Header{{Name: "content-encoding", Value: tc.encoding}}
		}
		got, cut, err := r.Content(1 << 20)
		if (err != nil) != tc.fails || cut != tc.cut || !tc.cut && string(got) != tc.want || tc.cut && (len(got) == 0 || !strings.HasPrefix(whole, string(got))) {
			t.Errorf("%s: %d bytes, cut %v, %v", name, len(got), cut, err)
		}
	}
	r := download.Response{Headers: []download.Header{{Name: "Content-Encoding", Value: "gzip"}}, Body: packed.Bytes()}
	if got, cut, err := r.Content(20); len(got) != 20 || !cut || err != nil {
		t.Errorf("got %d bytes, cut %v, %v", len(got), cut, err)
	}
	if got := download.Text([]byte("caf\xe9"), "text/html; charset=iso-8859-1"); got != "café" {
		t.Errorf("got %q", got)
	}
}
