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
	"unicode"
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
// that, whatever its server or its meta tag calls it: see isUTF8. And a meta tag counts after the first 1024 bytes too, as it
// does in browsers. Without any sign, a page is windows-1252.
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
	if bytes.HasPrefix(b, []byte("\xff\xfe")) || bytes.HasPrefix(b, []byte("\xfe\xff")) {
		enc, name, _ := charset.DetermineEncoding(b, contentType)
		return enc, name
	}
	enc, name, named := charset.DetermineEncoding(b, contentType)
	if !named {
		if late, lateName := lateCharset(b); late != nil {
			enc, name, named = late, lateName, true
		}
		if strings.HasPrefix(name, "utf-16") {
			name = "utf-8" // the tag itself could not be read otherwise
		}
	}
	// "replacement" is for encodings that browsers refuse, and show nothing of.
	if name == "utf-8" || name == "replacement" || isUTF8(b, enc, name, named) {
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

// isUTF8 reports whether a text is UTF-8 although it is called something else, or nothing. Hardly any text in another
// encoding looks like UTF-8, but a very short one can: "模式" in GBK is "ģʽ" in UTF-8. So it counts whether the letters make sense.
func isUTF8(b []byte, enc encoding.Encoding, name string, named bool) bool {
	good, bad := 0, 0
	for rest := b; len(rest) > 0; {
		r, size := utf8.DecodeRune(rest)
		switch {
		case r == utf8.RuneError && size == 1:
			bad++
		case size > 1:
			good++
		}
		rest = rest[size:]
	}
	switch name {
	case "utf-16le", "utf-16be":
		return bad == 0 && bytes.IndexByte(b, 0) < 0 // its marks and spaces are half zeros
	case "iso-2022-jp":
		return good > 0 && bad == 0 || good+bad == 0 && bytes.IndexByte(b, 0x1b) < 0 // it has only ASCII, and escapes
	case "gbk", "gb18030", "big5", "euc-jp", "euc-kr", "shift_jis", "windows-874":
		// One letter in seven looks like UTF-8 by itself.
		if bad > 0 {
			return good > 3 && good > 4*bad && sensible(string(b), true)
		}
		return good == 0 || !readable(b, enc) || sensible(string(b), name != "windows-874")
	}
	if good == 0 {
		return bad == 0
	}
	if bad > 0 && (!named || name == "windows-1252") {
		// Many servers call everything that. A few broken bytes must not cost the good letters.
		return good > bad && sensible(string(b), true)
	}
	return good > 4*bad
}

// readable reports whether a text can be all in this encoding.
func readable(b []byte, enc encoding.Encoding) bool {
	text, err := enc.NewDecoder().Bytes(b)
	return err == nil && !bytes.ContainsRune(text, utf8.RuneError)
}

// sensible reports whether most letters beyond ASCII are where they would be in a text of people: signs anywhere, a Latin
// letter with an accent beside another Latin one, and other scripts in words. single allows words of one accented letter.
func sensible(text string, single bool) bool {
	letters := []rune(text)
	latin := func(i int) bool { return i >= 0 && i < len(letters) && unicode.Is(unicode.Latin, letters[i]) }
	fits := func(i int, r rune) bool {
		switch {
		case r == 'ˆ', r == '˜':
			return true // these are in windows-1252
		case unicode.Is(unicode.Lm, r):
			return false
		case r <= 0xff && !latin(i), unicode.Is(unicode.Greek, r), r >= 0x800:
			return true // signs, units and formulas, and three bytes that fit are no accident
		case latin(i):
			ipa := r >= 0x250 && r < 0x2b0
			return !ipa && (latin(i-1) || latin(i+1) || single && strings.ContainsRune("àèéìòóùáíúýåæøöâêôûÀÈÉÒÓÅÆØÖÁÍÚÂ", r))
		case unicode.IsMark(r):
			return i > 0 && unicode.IsLetter(letters[i-1])
		}
		return sameScript(letters, i, i-1) || sameScript(letters, i, i+1)
	}
	good, all := 0, 0
	for i, r := range letters {
		if r < 0x80 || r == utf8.RuneError {
			continue
		}
		all++
		if fits(i, r) {
			good++
		}
	}
	return good*2 > all || all == 0
}

func sameScript(letters []rune, i, j int) bool {
	if j < 0 || j >= len(letters) {
		return false
	}
	for _, script := range []*unicode.RangeTable{unicode.Cyrillic, unicode.Hebrew, unicode.Arabic, unicode.Armenian} {
		if unicode.Is(script, letters[i]) {
			return unicode.Is(script, letters[j])
		}
	}
	return false
}
