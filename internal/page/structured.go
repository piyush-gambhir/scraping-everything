package page

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// StructuredData returns what the page publishes for search engines, as a flat list of JSON-LD
// objects. Microdata is written the same way, without what is in parts that visitors do not see.
func (p *Page) StructuredData() []any { return p.structuredData(true) }

func (p *Page) structuredData(seen bool) []any {
	items := []any{}
	p.doc.Find(`script[type="application/ld+json" i]`).Each(func(_ int, s *goquery.Selection) {
		items = append(items, parseJSONLD(s.Text())...)
	})
	m := microdata{p, maxMicrodata, seen}
	p.doc.Find("[itemscope]:not([itemprop])").Each(func(_ int, s *goquery.Selection) {
		if seen && s.Closest("["+HiddenMark+"]:not(["+HiddenMark+"="+HiddenText+"])").Length() > 0 {
			return
		}
		if item, _ := m.item(s.Get(0), 0); len(item) > 1 {
			items = append(items, item)
		}
	})
	return items
}

func parseJSONLD(text string) []any {
	text = strings.TrimSpace(text)
	for _, wrap := range [][2]string{{"<!--", "-->"}, {"//<![CDATA[", "//]]>"}, {"/*<![CDATA[*/", "/*]]>*/"}} {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, wrap[0]), wrap[1]))
	}
	text = strings.TrimSuffix(text, ";")
	var value any
	if decode(text, &value) != nil {
		// Many sites leave raw line breaks inside strings, which JSON does not allow.
		clean := strings.Map(func(r rune) rune {
			if r < ' ' {
				return ' '
			}
			return r
		}, text)
		if decode(clean, &value) != nil {
			return nil
		}
	}
	return flatten(value)
}

// decode is json.Unmarshal, but numbers stay as they are written. An article number can have more
// digits than a float64.
func decode(text string, value *any) error {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if err := d.Decode(value); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("there is something after the JSON value")
	}
	return nil
}

func flatten(value any) []any {
	switch v := value.(type) {
	case []any:
		var out []any
		for _, item := range v {
			out = append(out, flatten(item)...)
		}
		return out
	case map[string]any:
		if graph, ok := v["@graph"].([]any); ok && v["@type"] == nil {
			return flatten(graph)
		}
		return []any{v}
	}
	return nil
}

// microdata reads the items of a page.
type microdata struct {
	page *Page
	left int  // how much text they may still hold
	seen bool // leaves out what visitors do not see
}

func (m *microdata) item(scope *html.Node, depth int) (item map[string]any, size int) {
	item = map[string]any{}
	if kind := attribute(scope, "itemtype"); kind != "" {
		item["@type"] = kind[strings.LastIndexAny(kind, "/#")+1:]
	}
	if depth > 10 {
		return item, size
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			// No browser shows a meta or a link, but they are how microdata says what is not in the text.
			if mark := attr(c, HiddenMark); m.seen && mark != "" && mark != HiddenText && c.DataAtom != atom.Meta && c.DataAtom != atom.Link {
				continue
			}
			names, isItem := strings.Fields(attribute(c, "itemprop")), hasAttribute(c, "itemscope")
			if len(names) > 0 && m.left > 0 {
				var value any
				var length int
				if isItem {
					value, length = m.item(c, depth+1)
				} else {
					text := m.property(goquery.NewDocumentFromNode(c).Selection)
					value, length = text, len(text)
				}
				for _, name := range names {
					cost := length + len(name)
					if cost > m.left {
						break
					}
					m.left -= cost
					size += cost
					addProperty(item, name, value)
				}
			}
			if !isItem {
				walk(c)
			}
		}
	}
	walk(scope)
	return item, size
}

func addProperty(item map[string]any, name string, value any) {
	switch old := item[name].(type) {
	case nil:
		item[name] = value
	case []any:
		item[name] = append(old, value)
	default:
		item[name] = []any{old, value}
	}
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttribute(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
}

func (m *microdata) property(s *goquery.Selection) string {
	p := m.page
	if content, ok := s.Attr("content"); ok {
		return tidy(content)
	}
	switch goquery.NodeName(s) {
	case "a", "link", "area":
		u := p.absolute(s.AttrOr("href", ""))
		return strings.TrimPrefix(strings.TrimPrefix(u, "tel:"), "mailto:")
	case "img", "audio", "video", "source", "iframe", "embed":
		return p.absolute(s.AttrOr("src", ""))
	case "time":
		if t, ok := s.Attr("datetime"); ok {
			return t
		}
	case "data", "meter":
		return s.AttrOr("value", "")
	}
	if m.seen {
		return visibleText(s)
	}
	return textOf(s)
}
