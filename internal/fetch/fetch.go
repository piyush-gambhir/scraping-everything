// Package fetch reads pages with plain HTTP.
package fetch

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/http/httpguts"
	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/encoding"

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
	// Accept decides from the address and the content type whether to download the body. Nil accepts everything.
	Accept func(at *url.URL, contentType string) error
}

// Response is a finished download. Body is decompressed.
type Response struct {
	URL       *url.URL
	Status    int
	Header    http.Header
	Body      []byte
	Truncated bool
	// Broken is true when it is truncated because the server stopped in the middle. It may not the next time.
	Broken bool
	// Asked is true when Request.Headers went to URL.
	Asked bool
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
		if at = next; !SameOrigin(at, r.URL) {
			r.Headers = nil // also if it leads back, because then somebody else chose the address
		}
	}
	return nil, fault.New(fault.TooManyRedirects, "the page redirected more than %d times", maxRedirects)
}

func (r Request) build(ctx context.Context, at *url.URL, jar http.CookieJar) *http.Request {
	req := (&http.Request{Method: http.MethodGet, URL: at, Host: at.Host, Header: http.Header{}}).WithContext(ctx)
	req.Header.Set("User-Agent", r.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en;q=0.8,*;q=0.5")
	req.Header.Set("Accept-Encoding", "gzip, br, zstd")
	for name, value := range r.Headers {
		req.Header.Set(name, value)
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

var prefixRange = regexp.MustCompile(`(?i)^bytes 0-([0-9]+)/([0-9]+|\*)$`)

// RangeSize returns the full length for a complete 206 range, or zero for one that is cut or does not say.
// We never ask for a part, but some servers send one.
func RangeSize(h http.Header) (int64, error) {
	invalid := fault.New(fault.HTTPError, "the server sent a range that is not the start of a page")
	if h.Get("Content-Range") == "" {
		return 0, nil
	}
	span := prefixRange.FindStringSubmatch(h.Get("Content-Range"))
	if span == nil {
		return 0, invalid
	}
	end, err := strconv.ParseInt(span[1], 10, 64)
	if err != nil {
		return 0, invalid
	}
	if span[2] == "*" {
		return 0, nil
	}
	size, err := strconv.ParseInt(span[2], 10, 64)
	if err != nil || end >= size {
		return 0, invalid
	}
	if end < size-1 {
		return 0, nil
	}
	return size, nil
}

func (r Request) read(ctx context.Context, at *url.URL, resp *http.Response) (*Response, error) {
	out := &Response{URL: at, Status: resp.StatusCode, Header: resp.Header, Asked: len(r.Headers) > 0}
	var size int64
	if out.Status == http.StatusPartialContent {
		var err error
		if size, err = RangeSize(resp.Header); err != nil {
			return out, err
		}
	}
	if r.Accept != nil && resp.StatusCode < 300 {
		if err := r.Accept(at, resp.Header.Get("Content-Type")); err != nil {
			return out, err
		}
	}
	wire := &countingReader{r: io.LimitReader(resp.Body, r.MaxBytes+1)}
	body, err := decode(wire, resp.Header.Get("Content-Encoding"))
	if err == nil {
		out.Body, err = io.ReadAll(io.LimitReader(body, r.MaxBytes+1))
		body.Close()
	}
	if len(out.Body) > 0 && errors.Is(err, io.ErrUnexpectedEOF) && ctx.Err() == nil {
		// The server stopped in the middle, or counted wrong. Browsers show what came too.
		out.Body, out.Truncated, out.Broken, err = trimPartialRune(out.Body), true, true, nil
	}
	out.Bytes = wire.n
	if out.Status == http.StatusPartialContent && (size == 0 || size != wire.n) {
		out.Truncated, out.Broken = true, true
	}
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

// decode undoes a Content-Encoding. Many servers name one that they did not use, or that is none, and
// browsers cope with that.
func decode(r io.Reader, encodings string) (io.ReadCloser, error) {
	list := strings.Split(strings.ToLower(encodings), ",")
	if len(list) > maxEncodings {
		return nil, errEncoding
	}
	var last io.ReadCloser = io.NopCloser(r)
	for _, name := range slices.Backward(list) {
		in := bufio.NewReader(last)
		start, _ := in.Peek(4)
		last = io.NopCloser(in)
		var err error
		switch strings.TrimSpace(name) {
		case "gzip", "x-gzip":
			if bytes.HasPrefix(start, []byte("\x1f\x8b")) {
				last, err = gzip.NewReader(in)
			}
		case "deflate":
			switch {
			case len(start) < 2 || start[0] == '<':
			case start[0]&0x0f == 8 && (int(start[0])<<8+int(start[1]))%31 == 0:
				last, err = zlib.NewReader(in)
			default:
				last = flate.NewReader(in) // some servers leave out the header
			}
		case "br":
			last = io.NopCloser(brotli.NewReader(in))
		case "zstd":
			if bytes.Equal(start, []byte("\x28\xb5\x2f\xfd")) {
				var d *zstd.Decoder
				if d, err = zstd.NewReader(in, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(8<<20)); err == nil {
					last = d.IOReadCloser()
				}
			}
		case "compress", "x-compress", "dcb", "dcz":
			err = errEncoding
		}
		if err != nil {
			return nil, err
		}
	}
	return last, nil
}

// maxEncodings is how many times a body may be compressed.
const maxEncodings = 3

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
	if !certain {
		if utf8.Valid(r.Body) {
			name = "utf-8"
		} else if late, lateName := lateCharset(r.Body); late != nil {
			enc, name = late, lateName
		} else if mostlyUTF8(r.Body) {
			name = "utf-8"
		}
	}
	if name == "utf-8" {
		return strings.ToValidUTF8(string(bytes.TrimPrefix(r.Body, []byte("\xef\xbb\xbf"))), "\uFFFD")
	}
	text, err := enc.NewDecoder().Bytes(r.Body)
	if err != nil {
		return strings.ToValidUTF8(string(r.Body), "\uFFFD")
	}
	return string(text)
}

var metaCharset = regexp.MustCompile(`(?i)<meta[^>]{1,200}?charset\s*=\s*["']?\s*([\w-]+)`)

// lateCharset finds the page's own meta tag when it comes after the first 1024 bytes, where the standard
// wants it. Browsers obey it there too.
func lateCharset(body []byte) (encoding.Encoding, string) {
	if m := metaCharset.FindSubmatch(body[:min(len(body), 64<<10)]); m != nil {
		return charset.Lookup(string(m[1]))
	}
	return nil, ""
}

// mostlyUTF8 reports whether a text is UTF-8 with a few broken places. In any other encoding, its bytes
// hardly ever look like UTF-8.
func mostlyUTF8(body []byte) bool {
	good, bad := 0, 0
	for len(body) > 0 {
		r, size := utf8.DecodeRune(body)
		switch {
		case r == utf8.RuneError && size == 1:
			bad++
		case size > 1:
			good++
		}
		body = body[size:]
	}
	return good > 4*bad
}
