package egress

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

// Proxy is the loopback HTTP proxy that browsers must use. Each read opens a Session and gives the
// browser that session's password, so the proxy knows which read a connection belongs to. Without
// a live session it does nothing.
type Proxy struct {
	listener net.Listener
	server   *http.Server

	mu       sync.Mutex
	sessions map[string]*Session
}

// Listen starts the proxy on a free loopback port.
func Listen() (*Proxy, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &Proxy{listener: l, sessions: map[string]*Session{}}
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	go p.server.Serve(l)
	return p, nil
}

// Addr is the "host:port" to give to a browser.
func (p *Proxy) Addr() string { return p.listener.Addr().String() }

// Close stops the proxy and every session.
func (p *Proxy) Close() error {
	p.mu.Lock()
	open := make([]*Session, 0, len(p.sessions))
	for _, s := range p.sessions {
		open = append(open, s)
	}
	p.mu.Unlock()
	for _, s := range open {
		s.Close()
	}
	return p.server.Close()
}

// Session is the way out for one page in one browser.
type Session struct {
	User, Password string

	proxy     *Proxy
	route     Route
	transport *http.Transport
	ctx       context.Context
	cancel    context.CancelFunc
	maxBytes  int64
	bytes     atomic.Int64

	mu       sync.Mutex
	failures map[string]*fault.Error
}

// Open starts a session. After maxBytes its connections are cut. Close ends it.
func (p *Proxy) Open(ctx context.Context, route Route, maxBytes int64) *Session {
	s := &Session{
		User: rand.Text(), Password: rand.Text(),
		proxy: p, route: route, transport: route.Transport(), maxBytes: maxBytes,
		failures: map[string]*fault.Error{},
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	p.mu.Lock()
	p.sessions[s.User] = s
	p.mu.Unlock()
	return s
}

// Close cuts every connection of the session.
func (s *Session) Close() {
	s.proxy.mu.Lock()
	delete(s.proxy.sessions, s.User)
	s.proxy.mu.Unlock()
	s.cancel()
	s.transport.CloseIdleConnections()
}

// Bytes is what the page has downloaded and sent, with addresses and headers.
func (s *Session) Bytes() int64 { return s.bytes.Load() }

// Full reports whether the byte limit cut the session short.
func (s *Session) Full() bool { return s.bytes.Load() >= s.maxBytes }

// count adds to the bytes of the session, and reports whether there may be more.
func (s *Session) count(n int) bool { return s.bytes.Add(int64(n)) < s.maxBytes }

// headerSize is how long the first line and the headers of a message are, but for the address.
func headerSize(h http.Header) int {
	size := len(" HTTP/1.1\r\n\r\n")
	for name, values := range h {
		for _, value := range values {
			size += len(name) + len(value) + len(": \r\n")
		}
	}
	return size
}

// Failure returns why the last connection to a host failed, or nil.
func (s *Session) Failure(host string) *fault.Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failures[strings.ToLower(host)]
}

func (s *Session) fail(host string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A page chooses how many hosts it tries, so the list is bounded.
	if len(s.failures) < 1000 {
		s.failures[strings.ToLower(host)] = fault.From(err, fault.ConnectFailed)
	}
}

func (p *Proxy) session(r *http.Request) *Session {
	user, password, ok := (&http.Request{Header: http.Header{"Authorization": r.Header["Proxy-Authorization"]}}).BasicAuth()
	if !ok {
		return nil
	}
	p.mu.Lock()
	s := p.sessions[user]
	p.mu.Unlock()
	if s == nil || subtle.ConstantTimeCompare([]byte(password), []byte(s.Password)) != 1 {
		return nil
	}
	return s
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s := p.session(r)
	if s == nil {
		w.Header().Set("Proxy-Authenticate", `Basic realm="scrape"`)
		w.WriteHeader(http.StatusProxyAuthRequired)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()
	r = r.WithContext(ctx)
	switch {
	// A page chooses its addresses and headers too, so they count before anything is sent.
	case s.Full() || !s.count(len(r.Method)+len(r.RequestURI)+headerSize(r.Header)):
		w.WriteHeader(http.StatusBadGateway)
	case r.Method == http.MethodConnect:
		s.tunnel(w, r)
	case r.URL.Scheme == "http" && r.URL.Host != "":
		s.forward(w, r)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

// tunnel serves https and WebSockets.
func (s *Session) tunnel(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	far, err := s.route.Tunnel(r.Context(), r.Host)
	if err != nil {
		s.fail(host, err)
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer far.Close()
	near, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer near.Close()
	// Hijacking ends the server's own watch on the request, so the session cuts the connections.
	defer context.AfterFunc(s.ctx, func() { near.Close(); far.Close() })()
	near.SetDeadline(time.Time{})
	if _, err := io.WriteString(near, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		io.Copy(far, &meter{s: s, r: buffered})
		far.Close()
	}()
	io.Copy(near, &meter{s: s, r: far})
	near.Close()
	<-done
}

// forward serves plain http.
func (s *Session) forward(w http.ResponseWriter, r *http.Request) {
	out := r.Clone(r.Context())
	out.RequestURI = ""
	out.Close = false
	dropHopHeaders(out.Header)
	if _, ok := out.Header["User-Agent"]; !ok {
		out.Header.Set("User-Agent", "")
	}
	if r.ContentLength != 0 {
		out.Body = io.NopCloser(&meter{s: s, r: r.Body})
	}
	target := &url.URL{Scheme: "http", Host: r.URL.Host}
	if err := s.route.Guard.CheckURL(target); err != nil {
		s.fail(r.URL.Hostname(), err)
		hangUp()
	}
	resp, err := s.transport.RoundTrip(out)
	if err != nil {
		s.fail(r.URL.Hostname(), err)
		hangUp()
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusProxyAuthRequired {
		// It would make the browser ask us for the operator's password.
		s.fail(r.URL.Hostname(), fault.New(fault.ProxyFailed, "the proxy answered 407"))
		hangUp()
	}
	if !s.count(headerSize(resp.Header)) {
		hangUp()
	}
	dropHopHeaders(resp.Header)
	for name, values := range resp.Header {
		w.Header()[name] = values
	}
	w.WriteHeader(resp.StatusCode)
	flush := http.NewResponseController(w)
	buf := make([]byte, 32<<10)
	body := &meter{s: s, r: resp.Body}
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return
			}
			flush.Flush()
		}
		if err == io.EOF {
			return
		}
		if err != nil {
			hangUp()
		}
	}
}

// hangUp closes the connection without an answer. An error page would look like the site's own.
func hangUp() { panic(http.ErrAbortHandler) }

func dropHopHeaders(h http.Header) {
	for _, line := range h["Connection"] {
		for name := range strings.SplitSeq(line, ",") {
			h.Del(strings.TrimSpace(name))
		}
	}
	for _, name := range []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade",
	} {
		h.Del(name)
	}
}

// meter counts a download or an upload against the session and stops it at the limit.
type meter struct {
	s *Session
	r io.Reader
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	if !m.s.count(n) && err == nil {
		err = errFull
	}
	return n, err
}

var errFull = fault.New(fault.TooLarge, "the page downloads too much")

func portText(port uint16) string { return strconv.Itoa(int(port)) }
