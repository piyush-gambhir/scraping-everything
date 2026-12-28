package fetch_test

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// raw answers every connection with the same bytes and closes it.
func raw(t *testing.T, n *testnet.Net, host, answer string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				conn.Read(make([]byte, 4096))
				io.WriteString(conn, answer)
				conn.Close()
			}()
		}
	}()
	n.Listen(host, 80, l.Addr().String())
}

// TestPartialTransfers has servers that stop in the middle, or that count wrong. A reader gets what
// came, as from a browser, and is told that it is not all.
func TestPartialTransfers(t *testing.T) {
	n := testnet.New(t)
	var long strings.Builder
	for i := range 80_000 { // enough for more than one compressed block
		long.WriteString(strconv.Itoa(i*i) + " ")
	}
	page := long.String()
	whole := map[string]string{"": page}
	for _, encoding := range []string{"gzip", "br", "zstd"} {
		whole[encoding] = string(compress(t, encoding, strings.NewReader(page)))
	}
	i := 0
	for encoding, body := range whole {
		for how, answer := range map[string]string{
			"length":  fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body[:len(body)*2/3]),
			"chunked": fmt.Sprintf("Transfer-Encoding: chunked\r\n\r\n%x\r\n%s\r\n", len(body)*2/3, body[:len(body)*2/3]),
			"closed":  "\r\n" + body[:len(body)*2/3],
		} {
			if encoding == "" && how == "closed" {
				continue // nobody can tell
			}
			i++
			host := fmt.Sprintf("s%d.example", i)
			raw(t, n, host, "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Encoding: "+encoding+"\r\nConnection: close\r\n"+answer)
			resp, err := fetch.Get(t.Context(), request(n, "http://"+host+"/"))
			if err != nil {
				t.Errorf("%s, %s: %v", encoding, how, err)
			} else if !resp.Truncated || len(resp.Body) < 1000 || !strings.HasPrefix(page, string(resp.Body)) {
				t.Errorf("%s, %s: truncated %v, %d bytes", encoding, how, resp.Truncated, len(resp.Body))
			}
		}
	}
	raw(t, n, "nothing.example", "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n")
	_, err := fetch.Get(t.Context(), request(n, "http://nothing.example/"))
	wantCode(t, err, fault.ConnectFailed)
}

// TestWrongEncodings has servers whose Content-Encoding is not what they send.
func TestWrongEncodings(t *testing.T) {
	const page = "<p>Fresh bread"
	var deflated, bare bytes.Buffer
	z := zlib.NewWriter(&deflated)
	io.WriteString(z, page)
	z.Close()
	f, _ := flate.NewWriter(&bare, 5)
	io.WriteString(f, page)
	f.Close()
	gzipped := compress(t, "gzip", strings.NewReader(page))
	n := testnet.New(t)
	i := 0
	for name, tc := range map[string]struct {
		encoding string
		body     []byte
	}{
		"plain as gzip":  {"gzip", []byte(page)},
		"a charset":      {"utf-8", []byte(page)},
		"none":           {"none", []byte(page)},
		"deflate":        {"deflate", deflated.Bytes()},
		"bare deflate":   {"deflate", bare.Bytes()},
		"twice":          {"gzip, gzip", compress(t, "gzip", bytes.NewReader(gzipped))},
		"once, says two": {"gzip, gzip", gzipped},
	} {
		i++
		host := fmt.Sprintf("s%d.example", i)
		n.Serve(t, host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", tc.encoding)
			w.Write(tc.body)
		}))
		resp, err := fetch.Get(t.Context(), request(n, "http://"+host+"/"))
		if err != nil || string(resp.Body) != page || resp.Truncated {
			t.Errorf("%s: %+v, %v", name, resp, err)
		}
	}
}

func TestLateCharset(t *testing.T) {
	late := "<html><head><script>" + strings.Repeat("var a = 1; ", 200) + `</script><meta http-equiv="Content-Type" content="text/html; charset=windows-1251"></head>` + "\xcf\xf0\xe8\xe2\xe5\xf2"
	if got := text("text/html", late); !strings.HasSuffix(got, "Привет") {
		t.Errorf("got %q", got[len(got)-20:])
	}
	// One bad byte does not make a page in UTF-8 something else.
	if got := text("text/html", strings.Repeat("Grüße aus Köln. ", 20)+"\xff"); !strings.HasPrefix(got, "Grüße aus Köln") {
		t.Errorf("got %q", got[:20])
	}
	if got := text("text/html; charset=nonsense", "Grüße"); got != "Grüße" {
		t.Errorf("got %q", got)
	}
}

func text(contentType, body string) string {
	r := fetch.Response{Header: http.Header{"Content-Type": {contentType}}, Body: []byte(body)}
	return r.Text()
}

func TestHTTP2(t *testing.T) {
	n := testnet.New(t)
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.Proto) }))
	s.EnableHTTP2 = true
	s.StartTLS()
	defer s.Close()
	n.Listen("example.com", 443, s.Listener.Addr().String())
	r := request(n, "https://example.com/")
	transport := r.Route.Transport()
	pool := x509.NewCertPool()
	pool.AddCert(s.Certificate())
	transport.TLSClientConfig = &tls.Config{RootCAs: pool}
	r.Transport = transport
	resp, err := fetch.Get(t.Context(), r)
	if err != nil || string(resp.Body) != "HTTP/2.0" {
		t.Errorf("%+v, %v", resp, err)
	}
}
