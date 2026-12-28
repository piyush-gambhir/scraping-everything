// Package fetch reads pages with plain HTTP.
package fetch

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/http/httpguts"
	"golang.org/x/net/publicsuffix"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

const maxRedirects = 10

// ErrCutOff is the cause when a server accepted the connection and then dropped it.
var ErrCutOff = errors.New("the server closed the connection")

// Request is one download.
type Request struct {
	URL       *url.URL
	UserAgent string
	// Headers go to the origin of URL only.
	Headers  map[string]string
	MaxBytes int64
	Route    egress.Route
	// Transport may be shared between requests of the same route. A new one is used when nil.
	Transport http.RoundTripper
	// OnRedirect may refuse a redirect by returning an error.
	OnRedirect func(ctx context.Context, to *url.URL) error
	// Accept decides from the content type whether to download the body. Nil accepts everything.
	Accept func(contentType string) error
}

// Response is a finished download. Body is decompressed.
type Response struct {
	URL       *url.URL
	Status    int
	Header    http.Header
	Body      []byte
	Truncated bool
	// Bytes is the size of the body on the wire.
	Bytes int64
}

// CheckHeaders refuses headers that would break the request or pretend to be someone else.
func CheckHeaders(headers map[string]string) error {
	size := 0
	for name, value := range headers {
		size += len(name) + len(value)
		if !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
			return errors.New("a header has a name or value that is not allowed")
		}
		canonical := http.CanonicalHeaderKey(name)
		switch canonical {
		case "Host", "Connection", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
			"Content-Length", "Accept-Encoding", "Expect", "User-Agent":
			return errors.New("the header " + canonical + " cannot be set")
		}
		if strings.HasPrefix(canonical, "Proxy-") {
			return errors.New("the header " + canonical + " cannot be set")
		}
	}
	if size > 32<<10 {
		return errors.New("the headers are too long")
	}
	return nil
}

// SameOrigin reports whether two addresses share scheme, host and port.
func SameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}

// Get downloads a page and follows its redirects. Cookies live for this call only.
func Get(ctx context.Context, r Request) (*Response, error) {
	transport := r.Transport
	if transport == nil {
		t := r.Route.Transport()
		defer t.CloseIdleConnections()
		transport = t
	}
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, err
	}
	at := r.URL
	for range maxRedirects + 1 {
		if err := r.Route.Guard.CheckURL(at); err != nil {
			return nil, err
		}
		resp, err := transport.RoundTrip(r.build(ctx, at, jar))
		if err != nil {
			return nil, classify(ctx, err)
		}
		if resp.StatusCode == http.StatusProxyAuthRequired && r.Route.Upstream != nil {
			resp.Body.Close()
			return nil, fault.New(fault.ProxyFailed, "the proxy answered 407")
		}
		jar.SetCookies(at, resp.Cookies())
		next := redirect(at, resp)
		if next == nil {
			defer resp.Body.Close()
			return r.read(ctx, at, resp)
		}
		resp.Body.Close()
		if r.OnRedirect != nil {
			if err := r.OnRedirect(ctx, next); err != nil {
				return nil, err
			}
		}
		at = next
	}
	return nil, fault.New(fault.TooManyRedirects, "the page redirected more than %d times", maxRedirects)
}

func (r Request) build(ctx context.Context, at *url.URL, jar http.CookieJar) *http.Request {
	req := (&http.Request{Method: http.MethodGet, URL: at, Host: at.Host, Header: http.Header{}}).WithContext(ctx)
	req.Header.Set("User-Agent", r.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en;q=0.8,*;q=0.5")
	req.Header.Set("Accept-Encoding", "gzip, br, zstd")
	if SameOrigin(at, r.URL) {
		for name, value := range r.Headers {
			req.Header.Set(name, value)
		}
	}
	for _, c := range jar.Cookies(at) {
		req.AddCookie(c)
	}
	return req
}

func redirect(at *url.URL, resp *http.Response) *url.URL {
	switch resp.StatusCode {
	case 301, 302, 303, 307, 308:
	default:
		return nil
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return nil
	}
	next, err := at.Parse(location)
	if err != nil {
		return nil
	}
	if next.Fragment == "" {
		next.Fragment = at.Fragment
	}
	next.RawQuery = escape(next.RawQuery)
	return next
}

// escape writes the bytes of a query that cannot be in an address, as browsers do. url.Parse does that
// for a path only.
func escape(query string) string {
	var b strings.Builder
	for i := range len(query) {
		if c := query[i]; c > ' ' && c < 0x7f {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (r Request) read(ctx context.Context, at *url.URL, resp *http.Response) (*Response, error) {
	out := &Response{URL: at, Status: resp.StatusCode, Header: resp.Header}
	if r.Accept != nil && resp.StatusCode < 300 {
		if err := r.Accept(resp.Header.Get("Content-Type")); err != nil {
			return out, err
		}
	}
	wire := &countingReader{r: io.LimitReader(resp.Body, r.MaxBytes+1)}
	body, err := decode(wire, resp.Header.Get("Content-Encoding"))
	if err == nil {
		out.Body, err = io.ReadAll(io.LimitReader(body, r.MaxBytes+1))
		body.Close()
	}
	out.Bytes = wire.n
	if int64(len(out.Body)) > r.MaxBytes {
		out.Body, out.Truncated, err = trimPartialRune(out.Body[:r.MaxBytes]), true, nil
	}
	if wire.n > r.MaxBytes {
		out.Truncated, err = true, nil
	}
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, errEncoding) {
			return out, fault.Wrap(err, fault.UnsupportedContent, "the page uses an unknown compression")
		}
		return out, classify(ctx, err)
	}
	return out, nil
}

// trimPartialRune drops a character that the size limit cut in half.
func trimPartialRune(b []byte) []byte {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if tail := b[len(b)-i:]; utf8.RuneStart(tail[0]) {
			if !utf8.FullRune(tail) {
				return b[:len(b)-i]
			}
			break
		}
	}
	return b
}

var errEncoding = errors.New("unknown content encoding")

func decode(r io.Reader, encoding string) (io.ReadCloser, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return io.NopCloser(r), nil
	case "gzip", "x-gzip":
		return gzip.NewReader(r)
	case "br":
		return io.NopCloser(brotli.NewReader(r)), nil
	case "zstd":
		d, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(8<<20))
		if err != nil {
			return nil, err
		}
		return d.IOReadCloser(), nil
	}
	return nil, errEncoding
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func classify(ctx context.Context, err error) error {
	if _, ok := errors.AsType[*fault.Error](err); ok {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if op, ok := errors.AsType[*net.OpError](err); ok && strings.HasPrefix(op.Op, "socks") {
		// The cause names the proxy's address, so it is not kept.
		return fault.New(fault.ProxyFailed, "the proxy refused the connection")
	}
	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
		return fault.Wrap(err, fault.Timeout, "the server took too long to answer")
	}
	if isTLS(err) {
		return fault.Wrap(err, fault.TLSFailed, "the site's certificate or encryption is not valid")
	}
	return fault.Wrap(errors.Join(ErrCutOff, err), fault.ConnectFailed, "the server closed the connection")
}

func isTLS(err error) bool {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return true
	}
	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return true
	}
	if _, ok := errors.AsType[tls.AlertError](err); ok {
		return true
	}
	op, ok := errors.AsType[*net.OpError](err)
	return ok && (op.Op == "remote error" || op.Op == "local error")
}

// Text returns the body as UTF-8, using the header, the byte order mark or the page's own meta tag.
func (r *Response) Text() string {
	contentType := r.Header.Get("Content-Type")
	enc, name, certain := charset.DetermineEncoding(r.Body, contentType)
	if name == "utf-8" || (!certain && utf8.Valid(r.Body)) {
		return strings.ToValidUTF8(string(bytes.TrimPrefix(r.Body, []byte("\xef\xbb\xbf"))), "\uFFFD")
	}
	text, err := enc.NewDecoder().Bytes(r.Body)
	if err != nil {
		return strings.ToValidUTF8(string(r.Body), "\uFFFD")
	}
	return string(text)
}
