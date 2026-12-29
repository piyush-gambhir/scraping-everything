package main

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Every tool writes Markdown in its own way. Here it becomes what the scorer reads: lines of plain text and
// a list of links. All tools go through this one place, ours too, so that a style of writing costs nobody
// anything.

// written is an answer without its Markdown.
type written struct {
	// text is searched for what a visitor sees.
	text string
	// lines are compared with the page to find what does not belong there. Numbers of lists are missing,
	// because a browser draws them and the reference does not have them.
	lines string
	links []string
}

const (
	code   = '\uE000' // before a line of code, which is taken as it is
	number = '\uE001' // after the number of a list
)

var (
	fence      = regexp.MustCompile("^[\\s>]*(```+|~~~+)")
	before     = regexp.MustCompile(`^(?:\s*>)*\s*(?:#{1,6}(?:\s+|$)|(?:[-*+]\s+)*(?:\[[ xX]\]\s+)?)`)
	numbered   = regexp.MustCompile(`^(\s*\d{1,4}[.)])\s+`)
	drawn      = regexp.MustCompile(`(?m)^\s*\d{1,4}[.)]` + string(number))
	definition = regexp.MustCompile(`^\s{0,3}\[([^\]\n]+)\]:\s*<?([^\s>]+)>?(?:\s+["'(].*)?\s*$`)
	tag        = regexp.MustCompile(`(?s)^(?:<!--.*?-->|</?([a-zA-Z][a-zA-Z0-9-]*)(?:\s[^<>]*)?/?>)`)
	address    = regexp.MustCompile(`^<(https?://[^\s<>]+)>`)
	href       = regexp.MustCompile(`(?i)\shref\s*=\s*["']?([^"'\s>]+)`)
	inner      = regexp.MustCompile(`^(?i:a|abbr|b|bdi|bdo|cite|code|em|font|i|kbd|mark|q|s|small|span|strong|sub|sup|time|u|var|wbr|img)$`)
)

type reader struct {
	base  *url.URL
	refs  map[string]string
	links []string
}

// plainMarkdown reads the Markdown of the page at an address.
func plainMarkdown(markdown, base string) written {
	r := &reader{refs: map[string]string{}}
	r.base, _ = url.Parse(base)
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(markdown, "\r\n", "\n"), "\u00a0", " "), "\n")
	end := ""
	for i, line := range lines {
		if m := fence.FindStringSubmatch(line); m != nil {
			mark := m[1]
			if end == "" && closed(lines[i+1:], mark) {
				end, lines[i] = mark, ""
				continue
			}
			if end != "" && strings.HasPrefix(mark, end) {
				end, lines[i] = "", ""
				continue
			}
		}
		if end != "" {
			lines[i] = string(code) + line
			continue
		}
		if m := definition.FindStringSubmatch(line); m != nil {
			r.refs[strings.ToLower(m[1])], lines[i] = m[2], ""
			continue
		}
		line = line[len(before.FindString(line)):]
		lines[i] = numbered.ReplaceAllString(line, "$1"+string(number)+" ")
	}
	var b strings.Builder
	r.inline(&b, strings.Join(lines, "\n"), 0)
	out := html.UnescapeString(b.String())
	return written{
		text:  strings.ReplaceAll(out, string(number), ""),
		lines: strings.ReplaceAll(drawn.ReplaceAllString(out, ""), string(number), ""),
		links: r.links,
	}
}

func closed(lines []string, mark string) bool {
	for _, line := range lines {
		if m := fence.FindStringSubmatch(line); m != nil && strings.HasPrefix(m[1], mark) {
			return true
		}
	}
	return false
}

func (r *reader) link(to string) {
	to = html.UnescapeString(to)
	if u, err := url.Parse(to); err == nil {
		if r.base != nil {
			u = r.base.ResolveReference(u)
		}
		r.links = append(r.links, u.String())
	}
}

// inline writes the text of a part of the Markdown and notes its links.
func (r *reader) inline(b *strings.Builder, s string, depth int) {
	for i := 0; i < len(s); {
		rest := s[i:]
		switch c := s[i]; {
		case strings.HasPrefix(rest, string(code)):
			line, _, _ := strings.Cut(rest[len(string(code)):], "\n")
			b.WriteString(strings.ReplaceAll(line, "&", "&amp;"))
			i += len(string(code)) + len(line)
		case c == '\\' && len(rest) > 1 && strings.IndexByte("\n!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", rest[1]) >= 0:
			if rest[1] == '&' {
				b.WriteString("&amp;")
			} else {
				b.WriteByte(rest[1])
			}
			i += 2
		case c == '!' && len(rest) > 1 && rest[1] == '[':
			// Nobody sees the description of a picture, and only some tools write it down.
			if _, _, size := r.target(rest[1:]); size > 0 {
				i += 1 + size
				continue
			}
			b.WriteByte(c)
			i++
		case c == '[' && depth < 5:
			label, to, size := r.target(rest)
			if size == 0 {
				b.WriteByte(c)
				i++
				continue
			}
			r.link(to)
			r.inline(b, label, depth+1)
			i += size
		case c == '<':
			if m := address.FindStringSubmatch(rest); m != nil {
				r.link(m[1])
				b.WriteString(strings.ReplaceAll(m[1], "&", "&amp;"))
				i += len(m[0])
				continue
			}
			m := tag.FindStringSubmatch(rest)
			if m == nil {
				b.WriteByte(c)
				i++
				continue
			}
			if h := href.FindStringSubmatch(m[0]); h != nil && strings.EqualFold(m[1], "a") {
				r.link(h[1])
			}
			if m[1] != "" && !inner.MatchString(m[1]) {
				b.WriteByte('\n')
			}
			i += len(m[0])
		case c == '`':
			ticks := rest[:len(rest)-len(strings.TrimLeft(rest, "`"))]
			i += len(ticks)
			text, _, ok := strings.Cut(rest[len(ticks):], ticks)
			if ok && !strings.Contains(text, "\n\n") {
				b.WriteString(strings.ReplaceAll(text, "&", "&amp;"))
				i += len(text) + len(ticks)
			}
		case strings.HasPrefix(rest, "**"), strings.HasPrefix(rest, "__"), strings.HasPrefix(rest, "~~"):
			i += 2
		case c == '|':
			// The cells of a table are blocks of their own on a page.
			b.WriteByte('\n')
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
}

// target takes a link apart that begins with "[". The size is 0 if it is none.
func (r *reader) target(s string) (label, to string, size int) {
	end := pair(s, '[', ']')
	if end < 0 {
		return "", "", 0
	}
	label = s[1:end]
	after := s[end+1:]
	switch {
	case strings.HasPrefix(after, "("):
		in := strings.TrimLeft(after[1:], " \n")
		skipped := len(after) - len(in)
		if strings.HasPrefix(in, "<") {
			if n := strings.IndexAny(in, ">\n"); n > 0 && in[n] == '>' {
				to = in[1:n]
				in, skipped = in[n+1:], skipped+n+1
			}
		} else {
			n, open := 0, 0
			for ; n < len(in); n++ {
				if in[n] == '\\' && n+1 < len(in) {
					n++
				} else if in[n] == '(' {
					open++
				} else if in[n] == ')' {
					if open == 0 {
						break
					}
					open--
				} else if in[n] == ' ' || in[n] == '\n' {
					break
				}
			}
			n = min(n, len(in))
			to = strings.ReplaceAll(strings.ReplaceAll(in[:n], `\(`, "("), `\)`, ")")
			in, skipped = in[n:], skipped+n
		}
		// What follows is a title in quotes, or nothing.
		title := strings.TrimLeft(in, " \n")
		skipped += len(in) - len(title)
		if title != "" && (title[0] == '"' || title[0] == '\'') {
			n := 1
			for n < len(title) && title[n] != title[0] {
				if title[n] == '\\' {
					n++
				}
				n++
			}
			if n >= len(title) {
				return "", "", 0
			}
			title, skipped = title[n+1:], skipped+n+1
		}
		n := strings.IndexByte(title, ')')
		if n < 0 || strings.Contains(title[:n], "\n") {
			return "", "", 0
		}
		return label, to, end + 1 + skipped + n + 1
	case strings.HasPrefix(after, "["):
		if n := strings.IndexByte(after, ']'); n > 0 {
			name := after[1:n]
			if name == "" {
				name = label
			}
			if to, ok := r.refs[strings.ToLower(name)]; ok {
				return label, to, end + 1 + n + 1
			}
		}
	}
	if to, ok := r.refs[strings.ToLower(label)]; ok {
		return label, to, end + 1
	}
	return "", "", 0
}

// pair finds the bracket that closes the first one. It looks at the size of a large card on a page, no more.
func pair(s string, open, shut byte) int {
	depth := 0
	for i := 0; i < min(len(s), 20000); i++ {
		switch s[i] {
		case '\\':
			i++
		case open:
			depth++
		case shut:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}
