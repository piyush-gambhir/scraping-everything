// Package body turns the bytes that a server sent into text: it undoes their compression and finds out in which
// character encoding they are.
package body

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/piyush-gambhir/scraping-everything/weburl"
)

// ErrEncoding is returned for a compression that we do not know.
var ErrEncoding = errors.New("unknown content encoding")

// Unpack undoes a Content-Encoding. Many servers name one that they did not use, or that is none, and
// browsers cope with that.
func Unpack(r io.Reader, encodings string) (io.ReadCloser, error) {
	list := strings.Split(strings.ToLower(encodings), ",")
	if len(list) > maxEncodings {
		return nil, ErrEncoding
	}
	var last io.ReadCloser = io.NopCloser(r)
	for _, name := range slices.Backward(list) {
		in := bufio.NewReader(last)
		start, _ := in.Peek(64)
		last = io.NopCloser(in)
		var err error
		switch strings.TrimSpace(name) {
		case "gzip", "x-gzip":
			if bytes.HasPrefix(start, []byte("\x1f\x8b")) {
				last, err = gzip.NewReader(in)
			}
		case "deflate":
			switch {
			case len(start) < 2 || start[0] == '<' || isPlain(start):
			case start[0]&0x0f == 8 && (int(start[0])<<8+int(start[1]))%31 == 0:
				last, err = zlib.NewReader(in)
			default:
				last = flate.NewReader(in) // some servers leave out the header
			}
		case "br":
			if !isPlain(start) {
				last = io.NopCloser(brotli.NewReader(in))
			}
		case "zstd":
			if bytes.HasPrefix(start, []byte("\x28\xb5\x2f\xfd")) {
				var d *zstd.Decoder
				if d, err = zstd.NewReader(in, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(8<<20)); err == nil {
					last = d.IOReadCloser()
				}
			}
		case "compress", "x-compress", "dcb", "dcz":
			err = ErrEncoding
		}
		if err != nil {
			return nil, err
		}
	}
	return last, nil
}

// isPlain reports whether the first bytes of a body are ordinary text. These two compressions have no mark at the start that
// says so, but one of them hardly ever begins with eight letters.
func isPlain(start []byte) bool {
	start = bytes.TrimPrefix(start, []byte("\xef\xbb\xbf"))
	for _, c := range start {
		if c >= 0x7f || c < ' ' && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return len(start) >= 8
}

// maxEncodings is how many times a body may be compressed.
const maxEncodings = 3

// Text returns a page as UTF-8. What counts is, in this order, what the HTML standard says: the byte order mark, the
// charset of the content type, and the page's own meta tag. Two things are different. A text that is UTF-8 is read as
// that, whatever its server or its meta tag calls it, because nothing else looks like it by chance. And a meta tag counts
// after the first 1024 bytes too, as it does in browsers. Without any sign, a page is windows-1252.
func Text(b []byte, contentType string) string {
	enc, name := find(b, contentType)
	if enc == nil {
		return weburl.ValidUTF8(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))
	}
	if name == "gbk" {
		enc = simplifiedchinese.GB18030 // as the standard says, because it holds all of GBK
	}
	text, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return weburl.ValidUTF8(b)
	}
	return strings.TrimPrefix(string(text), "\ufeff")
}

// find returns the encoding of a page, or nil for UTF-8.
func find(b []byte, contentType string) (encoding.Encoding, string) {
	enc, name, certain := charset.DetermineEncoding(b, contentType)
	if !certain {
		if late, lateName := lateCharset(b); late != nil {
			enc, name = late, lateName
		}
		if strings.HasPrefix(name, "utf-16") {
			name = "utf-8" // the tag itself could not be read otherwise
		}
	}
	switch {
	case name == "utf-8", name == "replacement": // the second one is for encodings that browsers refuse, and show nothing of
		return nil, ""
	case strings.HasPrefix(name, "utf-16"), name == "iso-2022-jp": // these can look like UTF-8
		return enc, name
	case looksUTF8(b, name):
		return nil, ""
	}
	return enc, name
}

var metaCharset = regexp.MustCompile(`(?i)<meta[^>]{1,200}?charset\s*=\s*["']?\s*([\w-]+)`)

// lateCharset finds the page's own meta tag when it comes after the first 1024 bytes, where the standard
// wants it. Browsers obey it there too.
func lateCharset(b []byte) (encoding.Encoding, string) {
	if m := metaCharset.FindSubmatch(b[:min(len(b), 64<<10)]); m != nil {
		return charset.Lookup(string(m[1]))
	}
	return nil, ""
}

// looksUTF8 reports whether a text is UTF-8, maybe with a few broken places. name is what else it may be. In
// Chinese, Japanese and Korean encodings, one letter in seven looks like UTF-8 by itself, so there it takes a few.
func looksUTF8(b []byte, name string) bool {
	good, bad := 0, 0
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		switch {
		case r == utf8.RuneError && size == 1:
			bad++
		case size > 1:
			good++
		}
		b = b[size:]
	}
	switch name {
	case "gbk", "gb18030", "big5", "euc-jp", "euc-kr", "shift_jis":
		return good > 4*bad && good > 3 || good+bad == 0
	}
	return good > 4*bad || good+bad == 0
}
