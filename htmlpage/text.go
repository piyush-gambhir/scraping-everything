package htmlpage

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// IsSpace reports whether a character is white space in JavaScript.
func IsSpace(r rune) bool {
	switch {
	case r <= ' ':
		return r == ' ' || r >= '\t' && r <= '\r'
	case r < 0x1680:
		return r == 0xa0
	}
	return r == 0x1680 || r >= 0x2000 && r <= 0x200a || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000 || r == 0xfeff
}

// spaceAt is how many bytes of white space start at s[i], or 0.
func spaceAt(s string, i int) int {
	switch c := s[i]; {
	case c <= ' ':
		if c == ' ' || c >= '\t' && c <= '\r' {
			return 1
		}
	case c == 0xc2 || c >= 0xe1 && c <= 0xe3 || c == 0xef: // A0, 1680 to 3000, and FEFF
		if r, size := utf8.DecodeRuneInString(s[i:]); IsSpace(r) {
			return size
		}
	}
	return 0
}

// Trim takes white space off both ends.
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// Fields are the words between white space.
func Fields(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// Squash makes every run of white space one space, and takes it off both ends.
func Squash(s string) string {
	var w squasher
	w.write(s)
	return w.String()
}

// squasher is Squash for a text that comes in pieces.
type squasher struct {
	strings.Builder
	space bool
}

func (w *squasher) write(s string) {
	for i := 0; i < len(s); {
		if n := spaceAt(s, i); n > 0 {
			w.space = true
			i += n
			continue
		}
		start := i
		for i++; i < len(s); i++ {
			if c := s[i]; (c <= ' ' || c == 0xc2 || c >= 0xe1 && c <= 0xe3 || c == 0xef) && spaceAt(s, i) > 0 {
				break
			}
		}
		if w.space && w.Len() > 0 {
			w.WriteByte(' ')
		}
		w.space = false
		w.WriteString(s[start:i])
	}
}

// Text is all text in n, as textContent is.
func Text(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if c := n.FirstChild; c != nil && c.NextSibling == nil && c.Type == html.TextNode {
		return c.Data
	}
	var b strings.Builder
	eachText(n, nil, func(s string) { b.WriteString(s) })
	return b.String()
}

// SquashedText is Squash(Text(n)), without what is in elements that skip says. skip may be nil.
func SquashedText(n *html.Node, skip func(*html.Node) bool) string {
	var w squasher
	eachText(n, skip, w.write)
	return w.String()
}

func eachText(n *html.Node, skip func(*html.Node) bool, yield func(string)) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			yield(c.Data)
		case html.ElementNode:
			if skip == nil || !skip(c) {
				eachText(c, skip, yield)
			}
		}
	}
}

// BodyText is the text of the body on one line. Unlike textContent, it does not run the words of two paragraphs or
// table cells into one. Elements that skip says are left out. skip may be nil.
func (p *Page) BodyText(skip func(*html.Node) bool) string {
	if p.body == nil {
		return ""
	}
	var w squasher
	w.Grow(len(p.source) / 8)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				w.write(c.Data)
			case html.ElementNode:
				block := isBlock(c.DataAtom)
				w.space = w.space || block
				if skip == nil || !skip(c) {
					walk(c)
				}
				w.space = w.space || block
			}
		}
	}
	walk(p.body)
	return w.String()
}

func isBlock(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Header, atom.Footer, atom.Main, atom.Aside, atom.Nav,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Li, atom.Blockquote, atom.Br, atom.Hr, atom.Pre,
		atom.Tr, atom.Td, atom.Th:
		return true
	}
	return false
}
