package testnet

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
)

// Upstream is an operator's proxy that connects to the pretend internet by name.
type Upstream struct {
	Addr string

	mu    sync.Mutex
	hosts []string
}

// Hosts lists the "host:port" targets that the proxy was asked for.
func (u *Upstream) Hosts() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.hosts...)
}

func (u *Upstream) add(host string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.hosts = append(u.hosts, host)
}

func (n *Net) listen(t testing.TB, serve func(*Upstream, net.Conn)) *Upstream {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	u := &Upstream{Addr: l.Addr().String()}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				serve(u, conn)
			}()
		}
	}()
	return u
}

func join(a net.Conn, ar io.Reader, b net.Conn) {
	go func() {
		io.Copy(b, ar)
		b.Close()
	}()
	io.Copy(a, b)
	a.Close()
}

// HTTPProxy starts an HTTP proxy with a user name and password.
func (n *Net) HTTPProxy(t testing.TB, user, password string) *Upstream {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
	return n.listen(t, func(u *Upstream, conn net.Conn) {
		br := bufio.NewReader(conn)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		if req.Header.Get("Proxy-Authorization") != want {
			io.WriteString(conn, "HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic\r\nContent-Length: 0\r\n\r\n")
			return
		}
		host := req.Host
		if _, _, err := net.SplitHostPort(host); err != nil {
			host = net.JoinHostPort(host, "80")
		}
		u.add(host)
		far, err := n.Guard.DialContext(req.Context(), "tcp", host)
		if err != nil {
			io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
			return
		}
		defer far.Close()
		if req.Method == http.MethodConnect {
			io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
			join(conn, br, far)
			return
		}
		req.Header.Del("Proxy-Authorization")
		req.Close = true
		req.Write(far)
		io.Copy(conn, far)
	})
}

// SOCKSProxy starts a SOCKS5 proxy with a user name and password.
func (n *Net) SOCKSProxy(t testing.TB, user, password string) *Upstream {
	return n.listen(t, func(u *Upstream, conn net.Conn) {
		br := bufio.NewReader(conn)
		read := func(count int) []byte {
			b := make([]byte, count)
			if _, err := io.ReadFull(br, b); err != nil {
				return make([]byte, count)
			}
			return b
		}
		read(int(read(2)[1]))
		conn.Write([]byte{5, 2}) // user name and password, please
		gotUser := string(read(int(read(2)[1])))
		if gotUser != user || string(read(int(read(1)[0]))) != password {
			conn.Write([]byte{1, 1})
			return
		}
		conn.Write([]byte{1, 0})
		var host string
		switch read(4)[3] {
		case 1:
			host = net.IP(read(4)).String()
		case 3:
			host = string(read(int(read(1)[0])))
		case 4:
			host = net.IP(read(16)).String()
		}
		target := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(read(2)))))
		u.add(target)
		far, err := n.Guard.DialContext(t.Context(), "tcp", target)
		if err != nil {
			conn.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
			return
		}
		defer far.Close()
		conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		join(conn, br, far)
	})
}
