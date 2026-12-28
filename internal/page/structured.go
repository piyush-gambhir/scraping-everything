package page

import (
	"encoding/json"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// StructuredData returns what the page publishes for search engines, as a flat list of JSON-LD
// objects. Microdata is written the same way.
func (p *Page) StructuredData() []any {
	items := []any{}
	p.doc.Find(`script[type="application/ld+json" i]`).Each(func(_ int, s *goquery.Selection) {
		items = append(items, parseJSONLD(s.Text())...)
	})
	p.doc.Find("[itemscope]:not([itemprop])").Each(func(_ int, s *goquery.Selection) {
		if item := p.microdata(s, 0); len(item) > 1 {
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
	if json.Unmarshal([]byte(text), &value) != nil {
		// Many sites leave raw line breaks inside strings, which JSON does not allow.
		clean := strings.Map(func(r rune) rune {
			if r < ' ' {
				return ' '
			}
			return r
		}, text)
		if json.Unmarshal([]byte(clean), &value) != nil {
			return nil
		}
	}
	return flatten(value)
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

func (p *Page) microdata(s *goquery.Selection, depth int) map[string]any {
	item := map[string]any{}
	if kind := s.AttrOr("itemtype", ""); kind != "" {
		item["@type"] = kind[strings.LastIndexAny(kind, "/#")+1:]
	}
	if depth > 10 {
		return item
	}
	s.Find("[itemprop]").Each(func(_ int, prop *goquery.Selection) {
		if owner := prop.Parent().Closest("[itemscope]"); owner.Length() == 0 || owner.Get(0) != s.Get(0) {
			return
		}
		var value any = p.propertyValue(prop)
		if _, ok := prop.Attr("itemscope"); ok {
			value = p.microdata(prop, depth+1)
		}
		for _, name := range strings.Fields(prop.AttrOr("itemprop", "")) {
			switch old := item[name].(type) {
			case nil:
				item[name] = value
			case []any:
				item[name] = append(old, value)
			default:
				item[name] = []any{old, value}
			}
		}
	})
	return item
}

func (p *Page) propertyValue(s *goquery.Selection) string {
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
	return textOf(s)
}
