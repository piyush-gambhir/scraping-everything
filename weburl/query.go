package weburl

import (
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Param is one name and value of a query.
type Param struct{ Name, Value string }

// Params reads the query as a form writes it, in its order.
func (u *URL) Params() []Param {
	if u.Query == "" {
		return nil
	}
	return ParseQuery(u.Query)
}

// ParseQuery reads a query without its "?".
func ParseQuery(query string) []Param {
	var out []Param
	for part := range strings.SplitSeq(query, "&") {
		if part == "" {
			continue
		}
		name, value, _ := strings.Cut(part, "=")
		out = append(out, Param{unform(name), unform(value)})
	}
	return out
}

func unform(s string) string {
	if strings.IndexByte(s, '+') >= 0 {
		s = strings.ReplaceAll(s, "+", " ")
	}
	return ValidUTF8([]byte(Unescape(s)))
}

// SetParams writes the query. Without any parameters, the address has none.
func (u *URL) SetParams(params []Param) {
	var b strings.Builder
	for i, p := range params {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(form(p.Name))
		b.WriteByte('=')
		b.WriteString(form(p.Value))
	}
	u.Query, u.HasQuery = b.String(), len(params) > 0
}

func form(s string) string {
	if strings.IndexByte(s, ' ') < 0 {
		return encode(s, inForm)
	}
	return strings.ReplaceAll(encode(s, inForm), "%20", "+")
}

// SortParams sorts by name. Those with the same name keep their order.
func SortParams(params []Param) {
	slices.SortStableFunc(params, func(a, b Param) int { return CompareUTF16(a.Name, b.Name) })
}

// CompareUTF16 compares as JavaScript does, which is another order than that of the bytes for a few characters.
func CompareUTF16(a, b string) int {
	for a != "" && b != "" {
		if a[0] < 0x80 && b[0] < 0x80 {
			if a[0] != b[0] {
				return int(a[0]) - int(b[0])
			}
			a, b = a[1:], b[1:]
			continue
		}
		x, n := utf8.DecodeRuneInString(a)
		y, m := utf8.DecodeRuneInString(b)
		if x != y {
			if x > 0xffff && y > 0xffff {
				return int(x) - int(y)
			}
			return first(x) - first(y)
		}
		a, b = a[n:], b[m:]
	}
	return len(a) - len(b)
}

func first(r rune) int {
	if r > 0xffff {
		high, _ := utf16.EncodeRune(r)
		return int(high)
	}
	return int(r)
}

// ValidUTF8 decodes bytes as browsers do: what is not UTF-8 becomes U+FFFD, one for each start of a character
// that was broken off. strings.ToValidUTF8 writes one for all of them together.
func ValidUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var out strings.Builder
	out.Grow(len(b) + len(b)/8)
	for i := 0; i < len(b); {
		start := i
		for i < len(b) && b[i] < 0x80 {
			i++
		}
		out.Write(b[start:i])
		if i == len(b) {
			break
		}
		if r, size := utf8.DecodeRune(b[i:]); r != utf8.RuneError || size > 1 {
			out.Write(b[i : i+size])
			i += size
			continue
		}
		out.WriteString("\uFFFD")
		i += brokenOff(b[i:])
	}
	return out.String()
}

// brokenOff is how many bytes belong to a character that is not complete.
func brokenOff(b []byte) int {
	need, low, high := 0, byte(0x80), byte(0xbf)
	switch c := b[0]; {
	case c >= 0xc2 && c <= 0xdf:
		need = 1
	case c == 0xe0:
		need, low = 2, 0xa0
	case c == 0xed:
		need, high = 2, 0x9f
	case c >= 0xe1 && c <= 0xef:
		need = 2
	case c == 0xf0:
		need, low = 3, 0x90
	case c == 0xf4:
		need, high = 3, 0x8f
	case c >= 0xf1 && c <= 0xf3:
		need = 3
	}
	n := 1
	for n <= need && n < len(b) && b[n] >= low && b[n] <= high {
		n++
		low, high = 0x80, 0xbf
	}
	return n
}
