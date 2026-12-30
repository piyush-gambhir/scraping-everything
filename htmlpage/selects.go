package htmlpage

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// onlyOptions takes the tags out of select elements that parsers dropped before 2025, and closes the element where they
// did. Nearly all pages have none, so a quick look comes first.
func onlyOptions(source string) string {
	if !richSelect(source) {
		return source
	}
	var b strings.Builder
	b.Grow(len(source))
	z := html.NewTokenizer(strings.NewReader(source))
	at, inside, templates, tables := 0, false, 0, 0
	const end = "</select>"
	for {
		kind := z.Next()
		from := at
		at += len(z.Raw())
		if kind == html.ErrorToken {
			b.WriteString(source[from:])
			return b.String()
		}
		raw := source[from:at]
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			b.WriteString(raw)
			continue
		}
		name, _ := z.TagName()
		tag, closes := atom.Lookup(name), kind == html.EndTagToken
		if tag == atom.Template && inside {
			if templates++; closes {
				templates = max(0, templates-2)
			}
		}
		if !inside || templates > 0 {
			switch {
			case templates > 0:
			case tag == atom.Select:
				inside, templates = !closes, 0
			case tag == atom.Table && !closes:
				tables++
			case tag == atom.Table:
				tables = max(0, tables-1)
			}
			b.WriteString(raw)
			continue
		}
		switch tag {
		case atom.Option, atom.Optgroup, atom.Hr, atom.Script, atom.Template, atom.Html:
			if tag != atom.Hr && tag != atom.Html || !closes {
				b.WriteString(raw)
			}
		case atom.Select:
			inside = false
			b.WriteString(end) // a second start tag is an end, too
		case atom.Input, atom.Keygen, atom.Textarea:
			if !closes {
				inside = false
				b.WriteString(end + raw)
			}
		case atom.Caption, atom.Table, atom.Tbody, atom.Tfoot, atom.Thead, atom.Tr, atom.Td, atom.Th:
			if tables > 0 {
				inside = false
				b.WriteString(end + raw)
				if tag == atom.Table {
					if tables++; closes {
						tables -= 2
					}
				}
			}
		case atom.Style, atom.Title, atom.Noscript, atom.Iframe, atom.Xmp, atom.Noembed, atom.Noframes, atom.Plaintext:
			// What is in them is no raw text when the tag itself is dropped.
			z = html.NewTokenizer(strings.NewReader(source[at:]))
		}
	}
}

// richSelect reports whether a select element may hold other tags than options.
func richSelect(source string) bool {
	found := false
	each(source, "<select", func(at int) int {
		for !found && at < len(source) {
			next := strings.IndexByte(source[at:], '<')
			if next < 0 {
				return len(source)
			}
			at += next + 1
			rest := source[at:]
			switch {
			case startsWith(rest, "/select"):
				return at
			case rest == "", startsWith(rest, "option"), startsWith(rest, "/option"), startsWith(rest, "optgroup"), startsWith(rest, "/optgroup"),
				startsWith(rest, "hr"), rest[0] == '!' && !startsWith(rest, "!--"):
			case startsWith(rest, "!--"):
				if stop := strings.Index(rest, "-->"); stop >= 0 {
					at += stop
				}
			case rest[0] == '/' || rest[0]|0x20 >= 'a' && rest[0]|0x20 <= 'z':
				found = true
			}
		}
		return at
	})
	return found
}

// startsWith compares a tag name in any case, up to its end.
func startsWith(s, name string) bool {
	if len(s) < len(name) || !strings.EqualFold(s[:len(name)], name) {
		return false
	}
	return name == "!--" || len(s) == len(name) || strings.IndexByte("\t\n\f\r />", s[len(name)]) >= 0
}
