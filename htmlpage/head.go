package htmlpage

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/piyush-gambhir/scraping-everything/weburl"
)

// Head is what stands between <head> and </head>, if the page writes both and nothing between them ends the head
// early. Browsers move a link that comes later into the head or the body, and search engines do not count it.
type Head struct {
	// Source is the HTML of the head without its two tags.
	Source string
	Links  []HeadLink
}

// HeadLink is a link element that is directly in the head.
type HeadLink struct {
	// Tag is the element as it is written, and Offset is where it starts in the source of the head.
	Tag    string
	Offset int
	Rel    []string // in lower case
	Attr   []html.Attribute
	// Repeated is true when an attribute is written twice. Only the first counts.
	Repeated bool
}

// Get returns an attribute, and whether there is one.
func (l *HeadLink) Get(name string) (string, bool) { return Attr(&html.Node{Attr: l.Attr}, name) }

// Head returns nil when the head is not written out, or ends early.
func (p *Page) Head() *Head {
	z := html.NewTokenizer(strings.NewReader(p.source))
	at, start, inside, templates := 0, 0, false, 0
	raw := false // the next text is that of a title, a script and so on
	var out Head
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return nil
		}
		from := at
		at += len(z.Raw())
		if kind == html.CommentToken || kind == html.DoctypeToken {
			continue
		}
		if kind == html.TextToken {
			// Reading the text changes it, so it is taken from the source.
			if templates == 0 && !raw && !blank(p.source[from:at]) && !blank(z.Token().Data) {
				return nil
			}
			raw = false
			continue
		}
		raw = false
		name, more := z.TagName()
		tag := atom.Lookup(name)
		if !inside {
			switch {
			case kind == html.EndTagToken:
				if tag == atom.Head || tag == atom.Body || tag == atom.Html || tag == atom.Br {
					return nil
				}
			case tag == atom.Html:
			case tag == atom.Head:
				inside, start = true, at
			default:
				return nil
			}
			continue
		}
		if kind == html.EndTagToken {
			switch {
			case tag == atom.Template:
				templates = max(0, templates-1)
			case templates > 0:
			case tag == atom.Head:
				out.Source = p.source[start:from]
				return &out
			case tag == atom.Body || tag == atom.Html || tag == atom.Br:
				return nil
			}
			continue
		}
		switch tag {
		case atom.Template:
			templates++
		case atom.Base, atom.Basefont, atom.Bgsound, atom.Meta, atom.Html, atom.Head:
		case atom.Title, atom.Noframes, atom.Noscript, atom.Style, atom.Script:
			raw = true
		case atom.Link:
			if templates > 0 {
				continue
			}
			link := HeadLink{Tag: p.source[from:at], Offset: from - start}
			for more {
				var key, val []byte
				key, val, more = z.TagAttr()
				if _, ok := link.Get(string(key)); !ok {
					link.Attr = append(link.Attr, html.Attribute{Key: string(key), Val: string(val)})
				}
			}
			rel, _ := link.Get("rel")
			link.Rel = Fields(strings.ToLower(rel))
			link.Repeated = repeats(link.Tag)
			out.Links = append(out.Links, link)
		default:
			if templates == 0 {
				return nil
			}
		}
	}
}

func blank(s string) bool { return strings.Trim(s, " \t\r\n\f") == "" }

// repeats reports whether a tag names an attribute twice.
func repeats(tag string) bool {
	seen := map[string]bool{}
	for i := 0; i < len(tag); {
		n := spaceAt(tag, i)
		if n == 0 {
			i++
			continue
		}
		start := i + n
		end := start
		for end < len(tag) && spaceAt(tag, end) == 0 && strings.IndexByte("=/>", tag[end]) < 0 {
			end++
		}
		if end == start {
			i++
			continue
		}
		name := strings.ToLower(tag[start:end])
		if seen[name] {
			return true
		}
		seen[name] = true
		i = pastValue(tag, end)
	}
	return false
}

// pastValue is where the value of an attribute ends, or i if it has none.
func pastValue(tag string, i int) int {
	at := i
	skip := func() {
		for at < len(tag) && spaceAt(tag, at) > 0 {
			at += spaceAt(tag, at)
		}
	}
	if skip(); at == len(tag) || tag[at] != '=' {
		return i
	}
	at++
	if skip(); at == len(tag) || tag[at] == '>' {
		return i
	}
	if q := tag[at]; q == '"' || q == '\'' {
		if end := strings.IndexByte(tag[at+1:], q); end >= 0 {
			return at + 1 + end + 1
		}
	}
	for at < len(tag) && tag[at] != '>' && spaceAt(tag, at) == 0 {
		at++
	}
	return at
}

// Canonical is the address that the head names as the real one of the page. It is nil if there is none, more
// than one, or one that cannot be read.
func (p *Page) Canonical(head *Head) *weburl.URL {
	if head == nil {
		return nil
	}
	var found *HeadLink
	for i, l := range head.Links {
		for _, rel := range l.Rel {
			if rel == "canonical" {
				if found != nil {
					return nil
				}
				found = &head.Links[i]
				break
			}
		}
	}
	if found == nil || found.Repeated {
		return nil
	}
	href, _ := found.Get("href")
	if href = Trim(href); href == "" {
		return nil
	}
	u, err := p.url.Parse(href)
	if err != nil {
		return nil
	}
	return u
}
