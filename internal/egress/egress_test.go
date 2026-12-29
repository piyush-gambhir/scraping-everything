package egress_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

func upstreamURL(t *testing.T, scheme, addr string) *url.URL {
	t.Helper()
	u, err := egress.ParseUpstream(scheme + "://me:s3cret@" + addr)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func open(t *testing.T, route egress.Route, maxBytes int64) (*egress.Proxy, *egress.Session) {
	t.Helper()
	p, err := egress.Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	s := p.Open(t.Context(), route, maxBytes)
	t.Cleanup(s.Close)
	return p, s
}

// ask sends one raw request to the proxy, as a browser would, and returns the answer.
func ask(t *testing.T, p *egress.Proxy, s *egress.Session, request string) (*http.Response, net.Conn, *bufio.Reader, error) {
	t.Helper()
	conn, err := net.Dial("tcp", p.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	auth := ""
	if s != nil {
		auth = "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(s.User+":"+s.Password)) + "\r\n"
	}
	fmt.Fprintf(conn, "%s\r\nHost: x\r\n%s\r\n", request, auth)
	br := bufio.NewReader(conn)
	req := &http.Request{Method: strings.Fields(request)[0]}
	resp, err := http.ReadResponse(br, req)
	return resp, conn, br, err
}

func TestProxyNeedsALiveSession(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "site.example", testnet.Page("hello"))
	p, s := open(t, egress.Route{Guard: n.Guard}, 1<<20)

	const get = "GET http://site.example/ HTTP/1.1"
	resp, _, _, err := ask(t, p, nil, get)
	if err != nil || resp.StatusCode != 407 {
		t.Fatalf("without a password: %v %v", resp, err)
	}
	wrong := &egress.Session{User: s.User, Password: "guess"}
	if resp, _, _, _ := ask(t, p, wrong, get); resp.StatusCode != 407 {
		t.Errorf("with a wrong password: %d", resp.StatusCode)
	}
	if resp, _, _, _ := ask(t, p, s, get); resp.StatusCode != 200 {
		t.Errorf("with the password: %d", resp.StatusCode)
	}
	s.Close()
	if resp, _, _, _ := ask(t, p, s, get); resp.StatusCode != 407 {
		t.Errorf("after the session: %d", resp.StatusCode)
	}
}

func TestProxyRefusesPrivateTargets(t *testing.T) {
	n := testnet.New(t)
	n.Name("intranet.example", "10.0.0.8")
	n.Serve(t, "site.example", testnet.Page("hello"))
	p, s := open(t, egress.Route{Guard: n.Guard}, 1<<20)

	for _, target := range []string{"127.0.0.1", "169.254.169.254", "intranet.example", "[::1]", "localhost.example"} {
		host := strings.Trim(target, "[]")
		want := fault.AddressNotAllowed
		if host == "localhost.example" {
			want = fault.DNSFailed
		}
		if resp, _, _, err := ask(t, p, s, "GET http://"+target+"/ HTTP/1.1"); err == nil {
			t.Errorf("GET %s answered %d instead of hanging up", target, resp.StatusCode)
		}
		if f := s.Failure(host); f == nil || f.Code != want {
			t.Errorf("GET %s: failure %v", target, f)
		}
		if resp, _, _, err := ask(t, p, s, "CONNECT "+target+":443 HTTP/1.1"); err != nil || resp.StatusCode != 502 {
			t.Errorf("CONNECT %s: %v %v", target, resp, err)
		}
	}
	for _, port := range []string{"22", "25", "6379", "8443", "0", "99999"} {
		if resp, _, _, err := ask(t, p, s, "CONNECT site.example:"+port+" HTTP/1.1"); err == nil && resp.StatusCode == 200 {
			t.Errorf("CONNECT to port %s was allowed", port)
		}
	}
	if resp, _, _, err := ask(t, p, s, "GET http://site.example:22/ HTTP/1.1"); err == nil {
		t.Errorf("GET on port 22 answered %d", resp.StatusCode)
	}
	if got := n.Dialled(); len(got) != 0 {
		t.Errorf("connected to %v", got)
	}
}

func TestProxyStripsItsOwnHeaders(t *testing.T) {
	n := testnet.New(t)
	seen := make(chan http.Header, 1)
	n.Serve(t, "site.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen <- r.Header }))
	p, s := open(t, egress.Route{Guard: n.Guard}, 1<<20)
	ask(t, p, s, "GET http://site.example/ HTTP/1.1\r\nConnection: X-Hop\r\nX-Hop: 1\r\nX-Keep: 1")
	h := <-seen
	if h.Get("Proxy-Authorization") != "" || h.Get("X-Hop") != "" || h.Get("X-Keep") != "1" {
		t.Errorf("the site saw %v", h)
	}
}

func TestTunnelEndsWithTheSession(t *testing.T) {
	n := testnet.New(t)
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	closed := make(chan struct{})
	go func() {
		conn, err := echo.Accept()
		if err != nil {
			return
		}
		io.Copy(conn, conn)
		close(closed)
	}()
	n.Listen("ws.example", 443, echo.Addr().String())
	p, s := open(t, egress.Route{Guard: n.Guard}, 1<<20)
	resp, conn, br, err := ask(t, p, s, "CONNECT ws.example:443 HTTP/1.1")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%v %v", resp, err)
	}
	before := s.Bytes()
	io.WriteString(conn, "ping\n")
	if line, err := br.ReadString('\n'); line != "ping\n" {
		t.Fatalf("got %q, %v", line, err)
	}
	if s.Bytes()-before != 10 {
		t.Errorf("counted %d bytes, want 5 in each direction", s.Bytes())
	}
	s.Close()
	if _, err := br.ReadByte(); err == nil {
		t.Error("the tunnel outlived its session")
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Error("the far side was left open")
	}
}

func TestProxyByteLimit(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "big.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := make([]byte, 32<<10)
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	p, s := open(t, egress.Route{Guard: n.Guard}, 1<<20)
	resp, _, _, err := ask(t, p, s, "GET http://big.example/ HTTP/1.1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.Copy(io.Discard, resp.Body); err == nil || got > 2<<20 {
		t.Errorf("read %d bytes, err %v", got, err)
	}
	if !s.Full() {
		t.Error("the session does not know that it is full")
	}
}

// TestUploadsCount sends far more than the limit through a tunnel and as the body of a request.
func TestUploadsCount(t *testing.T) {
	n := testnet.New(t)
	var got atomic.Pointer[atomic.Int64] // of the case that runs, as the one before may still arrive
	got.Store(new(atomic.Int64))
	sink, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	go func() {
		for {
			conn, err := sink.Accept()
			if err != nil {
				return
			}
			count := got.Load()
			go func() {
				defer conn.Close()
				for buf := make([]byte, 32<<10); ; {
					k, err := conn.Read(buf)
					count.Add(int64(k))
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	n.Listen("sink.example", 80, sink.Addr().String())
	const limit = 1 << 20
	chunk := make([]byte, 64<<10)
	for name, request := range map[string]string{
		"tunnel": "CONNECT sink.example:80 HTTP/1.1", "body": "POST http://sink.example/ HTTP/1.1\r\nContent-Length: 300000000",
	} {
		count := new(atomic.Int64)
		got.Store(count)
		p, s := open(t, egress.Route{Guard: n.Guard}, limit)
		conn, err := net.Dial("tcp", p.Addr())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "%s\r\nHost: x\r\nProxy-Authorization: Basic %s\r\n\r\n", request, base64.StdEncoding.EncodeToString([]byte(s.User+":"+s.Password)))
		if name == "tunnel" {
			http.ReadResponse(bufio.NewReader(conn), nil)
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		for range 1000 {
			if _, err := conn.Write(chunk); err != nil {
				break
			}
		}
		conn.Close()
		if !s.Full() || count.Load() > 2*limit {
			t.Errorf("%s: %d bytes went out, and %d were counted", name, count.Load(), s.Bytes())
		}
	}
}

func TestUpstream(t *testing.T) {
	for _, scheme := range []string{"http", "socks5"} {
		t.Run(scheme, func(t *testing.T) {
			n := testnet.New(t)
			n.Name("intranet.example", "192.168.1.5")
			n.Serve(t, "site.example", testnet.Page("hello"))
			start := n.HTTPProxy
			if scheme == "socks5" {
				start = n.SOCKSProxy
			}
			up := start(t, "me", "s3cret")
			var bytes atomic.Int64
			route := egress.Route{Guard: n.Guard, Upstream: upstreamURL(t, scheme, up.Addr), Bytes: &bytes}
			p, s := open(t, route, 1<<20)

			resp, _, _, err := ask(t, p, s, "GET http://site.example/ HTTP/1.1")
			if err != nil {
				t.Fatal(err)
			}
			if body, _ := io.ReadAll(resp.Body); string(body) != "hello" {
				t.Errorf("got %q", body)
			}
			if resp, _, _, err := ask(t, p, s, "CONNECT site.example:443 HTTP/1.1"); err != nil || resp.StatusCode != 200 {
				t.Errorf("CONNECT: %v %v", resp, err)
			}
			if bytes.Load() == 0 {
				t.Error("no proxy bytes were counted")
			}
			// The target is checked here, before the proxy hears about it.
			for _, target := range []string{"intranet.example", "127.0.0.1", "169.254.169.254"} {
				if _, _, _, err := ask(t, p, s, "GET http://"+target+"/ HTTP/1.1"); err == nil {
					t.Errorf("GET %s was answered", target)
				}
				if resp, _, _, _ := ask(t, p, s, "CONNECT "+target+":443 HTTP/1.1"); resp.StatusCode != 502 {
					t.Errorf("CONNECT %s: %d", target, resp.StatusCode)
				}
			}
			want := []string{"site.example:80", "site.example:443"}
			if got := up.Hosts(); !slices.Equal(got, want) {
				t.Errorf("the proxy was asked for %v, want %v", got, want)
			}

			route.Upstream.User = url.UserPassword("me", "wrong-pw")
			_, err = route.Tunnel(t.Context(), "site.example:443")
			if f := fault.From(err, fault.Internal); f.Code != fault.ProxyFailed || strings.Contains(err.Error(), "wrong-pw") {
				t.Errorf("wrong password: %v", err)
			}
		})
	}
}

func TestTunnelStopsWhenCancelled(t *testing.T) {
	n := testnet.New(t)
	n.Name("site.example", "93.184.215.1")
	silent, _ := net.Listen("tcp", "127.0.0.1:0")
	defer silent.Close()
	for _, scheme := range []string{"http", "socks5"} {
		route := egress.Route{Guard: n.Guard, Upstream: upstreamURL(t, scheme, silent.Addr().String())}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		start := time.Now()
		if _, err := route.Tunnel(ctx, "site.example:443"); err == nil || time.Since(start) > 3*time.Second {
			t.Errorf("%s: err %v after %v", scheme, err, time.Since(start))
		}
		cancel()
	}
}

func TestParseUpstream(t *testing.T) {
	for _, raw := range []string{"", "proxy.example:80", "ftp://me:s3cret@proxy.example", "http://me:s3cret@", "http://me:s3cret@pro xy"} {
		if _, err := egress.ParseUpstream(raw); err == nil {
			t.Errorf("%q was accepted", raw)
		} else if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("the error shows the password: %v", err)
		}
	}
	if u, err := egress.ParseUpstream("socks5://proxy.example"); err != nil || u.Host != "proxy.example:1080" {
		t.Errorf("got %v, %v", u, err)
	}
}

// TestHeadersAndAddressesCount asks again and again for a page, with much more around it than in it.
func TestHeadersAndAddressesCount(t *testing.T) {
	const limit = 1 << 20
	long := strings.Repeat("a", 100<<10)
	for name, tc := range map[string]struct{ request, answer string }{
		"header":        {request: "GET http://site.example/ HTTP/1.1\r\nX-Long: " + long},
		"address":       {request: "GET http://site.example/" + long + " HTTP/1.1"},
		"answer":        {request: "GET http://site.example/ HTTP/1.1", answer: long},
		"no connection": {request: "CONNECT site.example:443 HTTP/1.1\r\nX-Long: " + long},
	} {
		t.Run(name, func(t *testing.T) {
			n := testnet.New(t)
			var asked atomic.Int64
			n.Serve(t, "site.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				if tc.answer != "" {
					w.Header().Set("X-Long", tc.answer)
				}
			}))
			p, s := open(t, egress.Route{Guard: n.Guard}, limit)
			for range 60 {
				if _, conn, _, err := ask(t, p, s, tc.request); err == nil {
					conn.Close()
				}
			}
			if !s.Full() || asked.Load() > 40 || s.Bytes() > 2*limit {
				t.Errorf("%d requests got through, and %d bytes were counted", asked.Load(), s.Bytes())
			}
		})
	}
}
