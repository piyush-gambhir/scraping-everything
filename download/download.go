// Package download asks one address one time, for programs that need no more than that. It is guarded like all
// reads of this module: only public addresses are reached, and the address that was checked is the one that is
// dialled. A redirect is an answer like any other, and is not followed.
//
// It takes any type of content and does not look at robots.txt, so that is up to the caller.
//
// Unlike the other reads of this module, it also talks to servers that only know the RSA key exchange of TLS 1.2, which
// has no forward secrecy: who gets the server's key later can read what was recorded. The certificate is checked all the
// same. It is meant for public pages, so do not send secrets with it.
package download

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/piyush-gambhir/scraping-everything/internal/body"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/weburl"
)

const (
	// maxHeaders is the most that the headers of an answer may weigh. Node takes 16 KB, and the most that any of 395 public
	// sites sent was 14 KB.
	maxHeaders = 64 << 10
	// maxInterim is how many answers may come before the real one, such as 103 Early Hints.
	maxInterim = 10
)

// Resolver looks names up. *net.Resolver is one.
type Resolver = netguard.Resolver

// Client says what may be reached. The zero value allows public addresses on ports 80 and 443. It is safe for
// concurrent use.
type Client struct {
	// AnyPort allows every port of a public address.
	AnyPort bool
	// Refuse may refuse addresses that are allowed otherwise. It cannot allow any.
	Refuse func(netip.Addr) bool
	// Resolver and Dial are for tests. Dial gets an address that has passed the check.
	Resolver Resolver
	Dial     func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
	// Roots are the certificate authorities to trust instead of those of the machine.
	Roots *x509.CertPool
}

// Header is one line of a header, with its name as it is written on the wire. The value is UTF-8; on the wire,
// it is Latin-1.
type Header struct{ Name, Value string }

// Request is one question to a server.
type Request struct {
	URL string
	// Method is GET when it is empty.
	Method string
	// Headers are sent as they are and in this order. Host, Connection and Content-Length are added if they are
	// missing, and nothing else. Transfer-Encoding is refused, and so is a Content-Length that is not that of the body,
	// because servers that disagree about where a request ends can be tricked into reading a second one.
	Headers []Header
	Body    []byte
	// MaxBytes is how much of the body is read. 0 is none.
	MaxBytes int64
	// Want may look at the status and headers and say that nobody needs the body.
	Want func(status int, headers []Header) bool
}

// Response is what the server said. The body is as it came, also if it is compressed.
type Response struct {
	URL     string
	Status  int
	Headers []Header
	Body    []byte
	// Truncated is true when the body was longer than MaxBytes.
	Truncated bool
}

// Get returns the first header with a name, in any case.
func (r *Response) Get(name string) string {
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// Content is the body without the compression that its Content-Encoding names. Some servers compress although nobody asked
// for it. A name that is wrong or none is passed over, as browsers do. No more than limit bytes come back. cut is true if
// that is not all, or if Body itself is only the start. The error is for a body that is not what its Content-Encoding says, or
// breaks off although Body is whole. What came before that point can be nonsense, so use Body then.
func (r *Response) Content(limit int64) (content []byte, cut bool, err error) {
	var encodings []string
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, "Content-Encoding") {
			encodings = append(encodings, h.Value)
		}
	}
	unpacked, err := body.Unpack(bytes.NewReader(r.Body), strings.Join(encodings, ","))
	if err != nil {
		return nil, false, fault.Wrap(err, fault.UnsupportedContent, "the body cannot be unpacked")
	}
	defer unpacked.Close()
	content, err = io.ReadAll(io.LimitReader(unpacked, limit+1))
	switch {
	case int64(len(content)) > limit:
		return content[:limit], true, nil
	case err == nil, errors.Is(err, gzip.ErrHeader) && len(content) > 0: // the second one has something after its end
		return content, r.Truncated, nil
	case r.Truncated && errors.Is(err, io.ErrUnexpectedEOF) && len(content) > 0:
		return content, true, nil
	}
	return nil, false, fault.Wrap(err, fault.UnsupportedContent, "the body cannot be unpacked")
}

// Text returns a page as UTF-8, without a byte order mark. The encoding is what the HTML standard says: that of the byte
// order mark, or else of the content type, or else of the page's own meta tag, or else windows-1252. Only a text that is
// UTF-8 is read as that whatever it is called, also if a few of its bytes are broken; those become U+FFFD.
func Text(content []byte, contentType string) string { return body.Text(content, contentType) }

// InvalidHeaderError says that a header cannot be sent.
type InvalidHeaderError struct {
	Name string
	// Value is true when the name is fine and the value is not.
	Value bool
}

func (e *InvalidHeaderError) Error() string {
	if e.Value {
		return "the header " + strconv.Quote(e.Name) + " has a value that is not allowed"
	}
	return strconv.Quote(e.Name) + " is not the name of a header"
}

// ErrAborted is returned when the server stopped in the middle of the body.
var ErrAborted = errors.New("the server stopped in the middle of its answer")

// Code is the code of an error of this module, such as "address_not_allowed", or "".
func Code(err error) string {
	if e, ok := errors.AsType[*fault.Error](err); ok {
		return string(e.Code)
	}
	return ""
}

func (c *Client) guard() *netguard.Guard {
	return &netguard.Guard{AnyPort: c.AnyPort, Patient: true, Refuse: c.Refuse, Resolver: c.Resolver, Dial: c.Dial}
}

// Allowed reports whether an address may be reached.
func (c *Client) Allowed(addr netip.Addr) bool { return c.guard().Allowed(addr) }

// Do asks and reads the answer. The context limits the whole time.
func (c *Client) Do(ctx context.Context, r Request) (*Response, error) {
	u, err := weburl.Parse(r.URL)
	if err != nil {
		return nil, fault.New(fault.InvalidURL, "the address cannot be read")
	}
	port := u.Port
	switch {
	case u.Scheme == "https" && port == "":
		port = "443"
	case u.Scheme == "http" && port == "":
		port = "80"
	case u.Scheme != "http" && u.Scheme != "https":
		return nil, fault.New(fault.InvalidURL, "the address must start with http:// or https://")
	}
	if u.Username != "" || u.Password != "" {
		return nil, fault.New(fault.InvalidURL, "the address must not hold a user name or password")
	}
	if r.Method == "" {
		r.Method = http.MethodGet
	}
	question, err := r.write(u)
	if err != nil {
		return nil, err
	}
	conn, err := c.guard().DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// Closing is what ends a read or write that waits.
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	response, err := c.talk(ctx, conn, u, r, question)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if response != nil {
		u.HasFragment, u.Fragment = false, ""
		response.URL = u.String()
	}
	return response, err
}

// suites are those that Go uses by itself, and a few older ones without forward secrecy. Some old servers know nothing
// else, and browsers still open them. The certificate is checked all the same.
var suites = func() (out []uint16) {
	for _, s := range tls.CipherSuites() {
		out = append(out, s.ID)
	}
	return append(out, tls.TLS_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_RSA_WITH_AES_256_GCM_SHA384, tls.TLS_RSA_WITH_AES_128_CBC_SHA,
		tls.TLS_RSA_WITH_AES_256_CBC_SHA)
}()

func (c *Client) talk(ctx context.Context, conn net.Conn, u *weburl.URL, r Request, question []byte) (*Response, error) {
	if u.Scheme == "https" {
		secure := tls.Client(conn, &tls.Config{
			ServerName: strings.TrimSuffix(u.Hostname(), "."), NextProtos: []string{"http/1.1"}, MinVersion: tls.VersionTLS12, RootCAs: c.Roots,
			CipherSuites: suites,
		})
		if err := secure.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		conn = secure
	}
	// A server may answer and close before it has read everything. Then the answer counts.
	sent := make(chan error, 1)
	go func() {
		_, err := conn.Write(question)
		sent <- err
	}()
	response, err := r.read(bufio.NewReaderSize(conn, 32<<10))
	if err != nil {
		select {
		case failed := <-sent:
			if failed != nil {
				return nil, errors.Join(failed, err)
			}
		default:
		}
	}
	return response, err
}

func (r Request) write(u *weburl.URL) ([]byte, error) {
	if !httpguts.ValidHeaderFieldName(r.Method) {
		return nil, fault.New(fault.InvalidURL, "the method is not one")
	}
	target := u.Path
	if u.HasQuery {
		target += "?" + u.Query
	}
	b := []byte(r.Method + " " + target + " HTTP/1.1\r\n")
	has := map[string]bool{}
	for _, h := range r.Headers {
		if !httpguts.ValidHeaderFieldName(h.Name) {
			return nil, &InvalidHeaderError{Name: h.Name}
		}
		name := strings.ToLower(h.Name)
		if name == "transfer-encoding" || name == "content-length" && (has[name] || h.Value != strconv.Itoa(len(r.Body))) {
			return nil, &InvalidHeaderError{Name: h.Name, Value: true}
		}
		has[name] = true
		b = append(b, h.Name+": "...)
		for _, c := range h.Value {
			if c > 0xff || c == 0x7f || c < ' ' && c != '\t' {
				return nil, &InvalidHeaderError{Name: h.Name, Value: true}
			}
			b = append(b, byte(c))
		}
		b = append(b, "\r\n"...)
	}
	if !has["host"] {
		b = append(b, "Host: "+u.HostPort()+"\r\n"...)
	}
	if !has["connection"] {
		b = append(b, "Connection: close\r\n"...)
	}
	if (len(r.Body) > 0 || r.Method == http.MethodPost) && !has["content-length"] {
		b = append(b, "Content-Length: "+strconv.Itoa(len(r.Body))+"\r\n"...)
	}
	return append(append(b, "\r\n"...), r.Body...), nil
}

func (r Request) read(in *bufio.Reader) (*Response, error) {
	for range maxInterim {
		head, headers, err := readHead(in)
		if err != nil {
			return nil, err
		}
		// "HTTP/1.1 103 Early Hints" is not the answer yet.
		if _, status, _ := strings.Cut(string(head[:min(len(head), 16)]), " "); strings.HasPrefix(status, "1") {
			if strings.HasPrefix(status, "101") {
				return nil, fault.New(fault.UnsupportedContent, "the server wants to speak another protocol")
			}
			continue
		}
		resp, err := http.ReadResponse(bufio.NewReader(io.MultiReader(bytes.NewReader(head), in)), &http.Request{Method: r.Method})
		if err != nil {
			return nil, err
		}
		out := &Response{Status: resp.StatusCode, Headers: headers}
		if r.Want != nil && !r.Want(out.Status, out.Headers) {
			return out, nil
		}
		out.Body, err = io.ReadAll(io.LimitReader(resp.Body, r.MaxBytes+1))
		if int64(len(out.Body)) > r.MaxBytes {
			out.Body, out.Truncated = out.Body[:r.MaxBytes], true
			return out, nil
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrAborted
		}
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, fault.New(fault.HTTPError, "the server never came to its answer")
}

// readHead reads the first lines of an answer up to the empty one. net/http forgets their order.
func readHead(in *bufio.Reader) (head []byte, headers []Header, err error) {
	for {
		line, err := in.ReadSlice('\n')
		if len(head)+len(line) > maxHeaders {
			return nil, nil, fault.New(fault.HTTPError, "the headers of the answer are too long")
		}
		head = append(head, line...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if len(bytes.TrimRight(line, "\r\n")) == 0 {
			break
		}
	}
	lines := strings.Split(string(head), "\n")
	var folded strings.Builder // the lines that go on with the value of the last header
	unfold := func() {
		if folded.Len() > 0 {
			headers[len(headers)-1].Value += folded.String()
			folded.Reset()
		}
	}
	for _, line := range lines[1:] {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if len(headers) > 0 {
				folded.WriteString(" " + latin1(strings.Trim(line, " \t")))
			}
			continue
		}
		unfold()
		name, value, _ := strings.Cut(line, ":")
		headers = append(headers, Header{name, latin1(strings.Trim(value, " \t"))})
	}
	unfold()
	return head, headers, nil
}

func latin1(s string) string {
	ascii := true
	for i := range len(s) {
		ascii = ascii && s[i] < 0x80
	}
	if ascii {
		return s
	}
	runes := make([]rune, len(s))
	for i := range len(s) {
		runes[i] = rune(s[i])
	}
	return string(runes)
}
