package htmlpage

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/piyush-gambhir/scraping-everything/weburl"
)

// Fonts lists the font families that a source names: those it loads from Google Fonts, those it defines and the first
// of each list that it uses. It may be HTML or CSS. Names that stand for a font of the system are left out.
func Fonts(source string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(name string) {
		if name = Trim(name); name != "" && !seen[name] {
			seen[name] = true
			if !isGeneric(name) {
				out = append(out, name)
			}
		}
	}
	const google = "fonts.googleapis.com/css"
	each(source, google, func(at int) int {
		rest, _ := strings.CutPrefix(source[at:], "2")
		if !strings.HasPrefix(rest, "?") {
			return at
		}
		start := len(source) - len(rest) + 1
		end := start
		for end < len(source) && source[end] != '"' && source[end] != '\'' && source[end] != '>' && spaceAt(source, end) == 0 {
			end++
		}
		if end == start {
			return at
		}
		for _, param := range weburl.ParseQuery(strings.ReplaceAll(source[start:end], "&amp;", "&")) {
			if param.Name == "family" {
				name, _, _ := strings.Cut(param.Value, ":")
				add(strings.ReplaceAll(name, "+", " "))
			}
		}
		return end
	})
	each(source, "@font-face", func(at int) int {
		open := at + spaces(source[at:])
		if open == len(source) || source[open] != '{' {
			return at
		}
		end := len(source)
		if closing := strings.IndexByte(source[open:], '}'); closing >= 0 {
			end = open + closing
		}
		// The last one counts, if it has a name.
		block, last, after := source[open+1:end], "", 0
		each(block, "font-family:", func(at int) int {
			if name, stop := fontName(source, open+1+at, ";\"'}"); name != "" {
				last, after = name, stop
			}
			return at
		})
		if after == 0 {
			return end // whatever starts before the end has none, either
		}
		add(last)
		return after
	})
	each(source, "font-family:", func(at int) int {
		name, stop := fontName(source, at, ",;\"'}")
		if name == "" {
			return at
		}
		add(name)
		return stop
	})
	return out
}

// fontName reads a name that ends at one of the characters in ends.
func fontName(s string, at int, ends string) (name string, stop int) {
	start := at + spaces(s[at:])
	if start < len(s) && (s[start] == '"' || s[start] == '\'') {
		start++
	}
	stop = start
	for stop < len(s) && strings.IndexByte(ends, s[stop]) < 0 {
		stop++
	}
	if stop == start && start > at {
		// White space alone is a name for a pattern that may go back. It says nothing.
		return "", stop
	}
	return s[start:stop], stop
}

func spaces(s string) int {
	n := 0
	for n < len(s) && spaceAt(s, n) > 0 {
		n += spaceAt(s, n)
	}
	return n
}

// each finds a text in any case. found gets the place after it, and returns where to go on.
func each(s, text string, found func(at int) int) {
	low, high := text[0], text[0]
	if low >= 'a' && low <= 'z' {
		high -= 0x20
	}
	// after is the next place of c from i on. A place that is still ahead is not looked for again, because a page
	// can hold many of one letter and none of the other.
	after := func(known, i int, c byte) int {
		if known >= i {
			return known
		}
		if n := strings.IndexByte(s[i:], c); n >= 0 {
			return i + n
		}
		return len(s)
	}
	nextLow, nextHigh := -1, -1
	for i := 0; i+len(text) <= len(s); {
		nextLow, nextHigh = after(nextLow, i, low), after(nextHigh, i, high)
		if i = min(nextLow, nextHigh); i+len(text) > len(s) {
			return
		}
		if strings.EqualFold(s[i:i+len(text)], text) {
			i = found(i + len(text))
		} else {
			i++
		}
	}
}

func isGeneric(name string) bool {
	for _, generic := range []string{"var(", "inherit", "system-ui", "sans-serif", "serif", "-apple-system"} {
		if len(name) >= len(generic) && strings.EqualFold(name[:len(generic)], generic) {
			return true
		}
	}
	return false
}

// Meta returns the content of the first meta element with a name, whether the page calls it name or property. The
// bool is false if there is none or it says nothing.
func (p *Page) Meta(name string) (string, bool) {
	for _, n := range p.kept {
		if n.DataAtom == atom.Meta && (isFold(n, "name", name) || isFold(n, "property", name)) {
			content := Squash(value(n, "content"))
			return content, content != ""
		}
	}
	return "", false
}

func isFold(n *html.Node, attr, want string) bool {
	v, ok := Attr(n, attr)
	return ok && strings.EqualFold(v, want)
}
