// Package egress decides how a connection leaves the machine: straight, or through the operator's
// proxy. It also runs the loopback proxy that every browser must use. Both check the target with
// netguard first.
package egress

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"golang.org/x/net/proxy"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
)

// Route is one way out. Upstream is the operator's proxy, or nil for a direct connection.
type Route struct {
	Guard    *netguard.Guard
	Upstream *url.URL
	// Bytes counts everything sent and received, when set.
	Bytes *atomic.Int64
}

// ParseUpstream checks an operator's proxy address. Its errors never repeat the address, which
// usually holds a password.
func ParseUpstream(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("the proxy address is not a valid URL")
	}
	switch u.Scheme {
	case "http", "socks5", "socks5h":
	default:
		return nil, errors.New("the proxy address must start with http://, socks5:// or socks5h://")
	}
	if u.Port() == "" {
		port := "1080"
		if u.Scheme == "http" {
			port = "80"
		}
		u.Host = net.JoinHostPort(u.Hostname(), port)
	}
	return u, nil
}

// Transport returns an HTTP transport that uses the route.
func (r Route) Transport() *http.Transport {
	t := &http.Transport{
		DialContext:            r.dialFirstHop,
		ForceAttemptHTTP2:      true,
		DisableCompression:     true,
		TLSHandshakeTimeout:    10 * time.Second,
		MaxResponseHeaderBytes: 256 << 10,
		MaxIdleConns:           100,
		IdleConnTimeout:        30 * time.Second,
	}
	if r.Upstream != nil {
		// The proxy looks the name up again, on its own network. The check here is what stops a
		// page from reaching addresses that are private to us.
		t.Proxy = func(req *http.Request) (*url.URL, error) {
			port, err := netguard.Port(req.URL)
			if err != nil {
				return nil, err
			}
			target := net.JoinHostPort(req.URL.Hostname(), portText(port))
			if _, err := r.Guard.Resolve(req.Context(), target); err != nil {
				return nil, err
			}
			return r.Upstream, nil
		}
		t.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, resp *http.Response) error {
			if resp.StatusCode != http.StatusOK {
				return fault.New(fault.ProxyFailed, "the proxy answered %d", resp.StatusCode)
			}
			return nil
		}
	}
	return t
}

// dialFirstHop connects to the proxy if there is one, and to the checked target if not. With a
// proxy set, http.Transport only ever asks for the proxy's own address.
func (r Route) dialFirstHop(ctx context.Context, network, addr string) (net.Conn, error) {
	if r.Upstream != nil {
		return r.dialUpstream(ctx)
	}
	conn, err := r.Guard.DialContext(ctx, network, addr)
	return r.count(conn, err)
}

func (r Route) dialUpstream(ctx context.Context) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", r.Upstream.Host)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// The cause names the proxy's address, so it is not kept.
		return nil, fault.New(fault.ProxyFailed, "the proxy could not be reached")
	}
	return r.count(conn, nil)
}

func (r Route) count(conn net.Conn, err error) (net.Conn, error) {
	if err != nil || r.Bytes == nil {
		return conn, err
	}
	return &countedConn{Conn: conn, total: r.Bytes}, nil
}

// Tunnel opens a raw connection to "host:port".
func (r Route) Tunnel(ctx context.Context, target string) (net.Conn, error) {
	if r.Upstream == nil {
		return r.dialFirstHop(ctx, "tcp", target)
	}
	if _, err := r.Guard.Resolve(ctx, target); err != nil {
		return nil, err
	}
	conn, err := r.dialUpstream(ctx)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	open := r.connect
	if r.Upstream.Scheme != "http" {
		open = r.socks
	}
	tunnel, err := open(ctx, conn, target)
	if !stop() {
		return nil, ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return tunnel, nil
}

func (r Route) connect(_ context.Context, conn net.Conn, target string) (net.Conn, error) {
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: http.Header{}}
	if r.Upstream.User != nil {
		req.Header.Set("Proxy-Authorization", basicAuth(r.Upstream.User))
	}
	if err := req.Write(conn); err != nil {
		return nil, fault.New(fault.ProxyFailed, "the proxy closed the connection")
	}
	// The target may speak right after the proxy's answer. Those bytes stay in br.
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		return nil, fault.New(fault.ProxyFailed, "the proxy closed the connection")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fault.New(fault.ProxyFailed, "the proxy answered %d", resp.StatusCode)
	}
	return &bufferedConn{Conn: conn, r: br}, nil
}

func (r Route) socks(ctx context.Context, conn net.Conn, target string) (net.Conn, error) {
	var auth *proxy.Auth
	if u := r.Upstream.User; u != nil {
		password, _ := u.Password()
		auth = &proxy.Auth{User: u.Username(), Password: password}
	}
	d, err := proxy.SOCKS5("tcp", r.Upstream.Host, auth, opened{conn})
	if err != nil {
		return nil, fault.New(fault.ProxyFailed, "the proxy settings are not usable")
	}
	tunnel, err := d.(proxy.ContextDialer).DialContext(ctx, "tcp", target)
	if err != nil {
		return nil, fault.New(fault.ProxyFailed, "the proxy refused the connection")
	}
	return tunnel, nil
}

// opened hands the SOCKS client a connection that is already there.
type opened struct{ conn net.Conn }

func (o opened) Dial(string, string) (net.Conn, error) { return o.conn, nil }

func (o opened) DialContext(context.Context, string, string) (net.Conn, error) { return o.conn, nil }

func basicAuth(u *url.Userinfo) string {
	password, _ := u.Password()
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(u.Username()+":"+password))
}

type countedConn struct {
	net.Conn
	total *atomic.Int64
}

func (c *countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.total.Add(int64(n))
	return n, err
}

func (c *countedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.total.Add(int64(n))
	return n, err
}

type bufferedConn struct {
	net.Conn
	r io.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }
