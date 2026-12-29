// Package page turns HTML into content: metadata, links, tables, Markdown and so on.
package page

import (
	"iter"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"

	"github.com/piyush-gambhir/scraping-everything/internal/robots"
)

// Page is a parsed HTML document.
type Page struct {
	Truncated bool
	doc       *goquery.Document
	base      *url.URL
}

// Metadata describes a page.
type Metadata struct {
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Canonical   string            `json:"canonical,omitempty"`
	Language    string            `json:"language,omitempty"`
	Robots      string            `json:"robots,omitempty" jsonschema:"The page's robots meta tag"`
	NoIndex     bool              `json:"noindex" jsonschema:"The page asks search engines not to list it"`
	Author      string            `json:"author,omitempty"`
	PublishedAt string            `json:"published_at,omitempty" jsonschema:"As the page writes it"`
	ModifiedAt  string            `json:"modified_at,omitempty" jsonschema:"As the page writes it"`
	SiteName    string            `json:"site_name,omitempty"`
	Image       string            `json:"image,omitempty"`
	Favicon     string            `json:"favicon,omitempty"`
	OpenGraph   map[string]string `json:"open_graph,omitempty" jsonschema:"og: tags without the prefix"`
	Twitter     map[string]string `json:"twitter,omitempty" jsonschema:"twitter: tags without the prefix"`
	Alternates  []Alternate       `json:"alternates,omitempty" jsonschema:"Other languages and feeds"`
	Headings    []Heading         `json:"headings,omitempty"`
}

// Alternate is another version of the page.
type Alternate struct {
	URL      string `json:"url"`
	Language string `json:"language,omitempty"`
	Type     string `json:"type,omitempty"`
}

// Heading is an h1 to h6.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
}

// Link is one address on the page. Mail and phone links are included.
type Link struct {
	URL  string `json:"url"`
	Text string `json:"text"`
	Rel  string `json:"rel,omitempty"`
}

// Image is one picture on the page.
type Image struct {
	URL    string `json:"url"`
	Alt    string `json:"alt"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// Form is a form and its visible fields.
type Form struct {
	Action string  `json:"action"`
	Method string  `json:"method"`
	Name   string  `json:"name,omitempty"`
	Fields []Field `json:"fields"`
}

// Field is one input of a form.
type Field struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Label    string   `json:"label,omitempty"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

// Table is a data table.
type Table struct {
	Caption string     `json:"caption,omitempty"`
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

// Parse reads HTML. It accepts anything a browser would, except a page that would take too much work.
// That is a too_large error.
func Parse(source string, at *url.URL) (*Page, error) { return ParseRendered(source, at, "") }

// ParseRendered is Parse for a page from a browser that wrote its marks into it.
func ParseRendered(source string, at *url.URL, mark Mark) (*Page, error) {
	return parsePage(source, at, mark, 0)
}

// ParseWithoutFrames is ParseRendered for a page of which nobody wants what is in its frames.
func ParseWithoutFrames(source string, at *url.URL, mark Mark) (*Page, error) {
	return parsePage(source, at, mark, MaxFrameDepth)
}

// parsePage opens frames up to MaxFrameDepth, counted from depth.
func parsePage(source string, at *url.URL, mark Mark, depth int) (*Page, error) {
	parts := composer{mark: mark}
	root, err := parts.parse(source)
	if err != nil {
		return nil, err
	}
	p := &Page{doc: goquery.NewDocumentFromNode(root), base: at}
	if mark == "" {
		p.placeStreamed() // in a browser, the scripts have done it
	}
	if href, ok := p.doc.Find("base[href]").First().Attr("href"); ok {
		if base, err := at.Parse(strings.TrimSpace(href)); err == nil && base.Host != "" {
			p.base = base
		}
	}
	if err := parts.compose(root, p.base, depth); err != nil {
		return nil, err
	}
	p.Truncated = parts.cut
	// Menus often have no white space between links, only styles that keep them apart.
	p.doc.Find("a + a, a + button, button + a, button + button, label + label").Each(func(_ int, s *goquery.Selection) {
		if n := s.Get(0); n.PrevSibling != nil && n.PrevSibling.Type == html.ElementNode {
			n.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: " "}, n)
		}
	})
	if err := limit(root, p.base); err != nil {
		return nil, err
	}
	for n := range root.Descendants() {
		if n.Type == html.TextNode {
			n.Data = CleanText(n.Data)
		}
		// The page has none of ours.
		n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return a.Key == HiddenMark })
		for i, a := range n.Attr {
			switch a.Key {
			case mark.Hidden():
				if mark != "" {
					n.Attr[i].Key = HiddenMark
				}
			case "alt", "title", "content", "aria-label":
				n.Attr[i].Val = CleanText(a.Val)
			}
		}
	}
	p.markHidden(mark != "")
	return p, nil
}

func (p *Page) absolute(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := p.base.Parse(ref)
	if err != nil {
		return ""
	}
	return u.String()
}

// tidy joins runs of white space, and drops characters that only look like nothing.
func tidy(s string) string {
	var b strings.Builder
	for word := range words(s) {
		if len(word) == len(s) {
			return s
		}
		if b.Len() == 0 {
			b.Grow(len(s))
		} else {
			b.WriteByte(' ')
		}
		b.WriteString(word)
	}
	return b.String()
}

// tidyLength is how many characters tidy(s) has.
func tidyLength(s string) int {
	n := 0
	for word := range words(s) {
		n += utf8.RuneCountInString(word) + 1
	}
	return max(0, n-1)
}

// words are the parts of a text between white space. Nearly all time goes into text without any, so bytes that
// cannot start a space are passed over without decoding them.
func words(s string) iter.Seq[string] {
	return func(yield func(string) bool) {
		start := -1
		for i := 0; i < len(s); {
			c, size, space := s[i], 1, false
			switch {
			case c <= ' ':
				space = c == ' ' || c >= '\t' && c <= '\r'
			case c == 0xC2 || c >= 0xE1 && c <= 0xE3 || c == 0xEF: // 85 and A0, 1680 to 3000, and FEFF
				var r rune
				r, size = utf8.DecodeRuneInString(s[i:])
				space = IsSpace(r)
			}
			switch {
			case !space && start < 0:
				start = i
			case space && start >= 0:
				if !yield(s[start:i]) {
					return
				}
				start = -1
			}
			i += size
		}
		if start >= 0 {
			yield(s[start:])
		}
	}
}

// IsSpace reports whether a character is white space, or only looks like nothing.
func IsSpace(r rune) bool { return unicode.IsSpace(r) || r == '\u200b' || r == '\ufeff' }

// Metadata collects what the page says about itself. The token is our name in robots directives.
func (p *Page) Metadata(token string) *Metadata {
	m := &Metadata{OpenGraph: map[string]string{}, Twitter: map[string]string{}}
	meta := map[string]string{}
	var directives []string
	p.doc.Find("meta[content]").Each(func(_ int, s *goquery.Selection) {
		content := tidy(s.AttrOr("content", ""))
		for _, attr := range []string{"name", "property", "itemprop"} {
			key := strings.ToLower(strings.TrimSpace(s.AttrOr(attr, "")))
			if key == "" || content == "" {
				continue
			}
			if key == "robots" || key == strings.ToLower(token) {
				directives = append(directives, content)
			}
			if _, ok := meta[key]; !ok {
				meta[key] = content
			}
			if name, ok := strings.CutPrefix(key, "og:"); ok && m.OpenGraph[name] == "" {
				m.OpenGraph[name] = content
			}
			if name, ok := strings.CutPrefix(key, "twitter:"); ok && m.Twitter[name] == "" {
				m.Twitter[name] = content
			}
		}
	})
	first := func(keys ...string) string {
		for _, k := range keys {
			if meta[k] != "" {
				return meta[k]
			}
		}
		return ""
	}

	m.Title = tidy(p.doc.Find("head title").First().Text())
	if m.Title == "" {
		m.Title = first("og:title", "twitter:title")
	}
	if m.Title == "" {
		m.Title = p.heading()
	}
	m.Description = first("description", "og:description", "twitter:description")
	m.Canonical = p.absolute(p.doc.Find(`link[rel~="canonical" i]`).First().AttrOr("href", ""))
	m.Language = strings.TrimSpace(p.doc.Find("html").AttrOr("lang", p.doc.Find("html").AttrOr("xml:lang", "")))
	if m.Language == "" {
		m.Language = first("language", "og:locale")
	}
	m.Robots = first("robots")
	m.NoIndex = robots.NoIndex(directives, token)
	m.Author = first("author", "article:author", "dc.creator")
	m.PublishedAt = first("article:published_time", "datepublished", "date", "dc.date", "pubdate")
	m.ModifiedAt = first("article:modified_time", "datemodified", "og:updated_time", "last-modified")
	m.SiteName = first("og:site_name", "application-name")
	m.Image = p.absolute(first("og:image", "og:image:url", "twitter:image", "image"))
	m.Favicon = p.absolute(p.doc.Find(`link[rel~="icon" i]`).First().AttrOr("href", "/favicon.ico"))
	if !strings.HasPrefix(m.Favicon, "http") {
		m.Favicon = "" // an empty one inside the page
	}
	p.fillFromStructuredData(m)

	p.doc.Find(`link[rel~="alternate" i][href]`).Each(func(_ int, s *goquery.Selection) {
		if u := p.absolute(s.AttrOr("href", "")); u != "" {
			m.Alternates = append(m.Alternates, Alternate{URL: u, Language: s.AttrOr("hreflang", ""), Type: s.AttrOr("type", "")})
		}
	})
	p.doc.Find("h1,h2,h3,h4,h5,h6").Each(func(_ int, s *goquery.Selection) {
		if text := headingText(s); text != "" {
			m.Headings = append(m.Headings, Heading{Level: int(goquery.NodeName(s)[1] - '0'), Text: text})
		}
	})
	return m
}

// heading is the first h1 that a reader sees.
func (p *Page) heading() (text string) {
	p.doc.Find("h1").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if s.Closest("["+HiddenMark+"]").Length() == 0 {
			text = headingText(s)
		}
		return text == ""
	})
	return text
}

// headingText leaves out the "#" link that many sites put next to a heading.
func headingText(s *goquery.Selection) string {
	text := textOf(s)
	if anchor := textOf(s.Find("a").Last()); isAnchorSign(anchor) {
		text = strings.TrimSpace(strings.TrimSuffix(text, anchor))
	}
	return text
}

func isAnchorSign(text string) bool {
	switch text {
	case "#", "¶", "§", "🔗":
		return true
	}
	return false
}

// fillFromStructuredData uses an article's JSON-LD where the meta tags say nothing.
func (p *Page) fillFromStructuredData(m *Metadata) {
	for _, item := range p.structuredData(false) {
		o, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if s, ok := o["datePublished"].(string); ok && m.PublishedAt == "" {
			m.PublishedAt = s
		}
		if s, ok := o["dateModified"].(string); ok && m.ModifiedAt == "" {
			m.ModifiedAt = s
		}
		if m.Author == "" && o["datePublished"] != nil {
			author := o["author"]
			if list, ok := author.([]any); ok && len(list) > 0 {
				author = list[0]
			}
			if a, ok := author.(map[string]any); ok {
				author = a["name"]
			}
			m.Author, _ = author.(string)
		}
	}
}

// Links lists every link once, in page order.
func (p *Page) Links() []Link {
	links := []Link{}
	seen := map[string]int{}
	p.doc.Find("a[href], area[href]").Each(func(_ int, s *goquery.Selection) {
		u := p.absolute(s.AttrOr("href", ""))
		switch scheme, _, _ := strings.Cut(u, ":"); scheme {
		case "http", "https", "mailto", "tel":
		default:
			return
		}
		text := linkText(s)
		if i, ok := seen[u]; ok {
			if links[i].Text == "" {
				links[i].Text = text
			}
			return
		}
		seen[u] = len(links)
		links = append(links, Link{URL: u, Text: text, Rel: s.AttrOr("rel", "")})
	})
	return links
}

func linkText(s *goquery.Selection) string {
	if text := textOf(s); text != "" {
		return text
	}
	for _, name := range []string{"aria-label", "title", "alt"} {
		if text := tidy(s.AttrOr(name, "")); text != "" {
			return text
		}
	}
	return tidy(s.Find("img[alt]").First().AttrOr("alt", ""))
}

// Images lists every picture once, in page order.
func (p *Page) Images() []Image {
	images := []Image{}
	seen := map[string]bool{}
	p.doc.Find("img").Each(func(_ int, s *goquery.Selection) {
		u := p.absolute(imageSource(s))
		if u == "" || seen[u] || !strings.HasPrefix(u, "http") {
			return
		}
		seen[u] = true
		width, _ := strconv.Atoi(s.AttrOr("width", ""))
		height, _ := strconv.Atoi(s.AttrOr("height", ""))
		images = append(images, Image{URL: u, Alt: tidy(s.AttrOr("alt", "")), Width: width, Height: height})
	})
	return images
}

// imageSource finds the real address of an image that a script would load later.
func imageSource(s *goquery.Selection) string {
	src := strings.TrimSpace(s.AttrOr("src", ""))
	if src != "" && !strings.HasPrefix(src, "data:") {
		return src
	}
	for _, name := range []string{"data-src", "data-lazy-src", "data-original"} {
		if v := strings.TrimSpace(s.AttrOr(name, "")); v != "" {
			return v
		}
	}
	for _, name := range []string{"srcset", "data-srcset"} {
		if fields := strings.Fields(s.AttrOr(name, "")); len(fields) > 0 {
			return strings.TrimSuffix(fields[0], ",")
		}
	}
	return ""
}

// Forms lists the forms and the fields a person would fill in.
func (p *Page) Forms() []Form {
	forms := []Form{}
	labels := map[string]string{}
	p.doc.Find("label[for]").Each(func(_ int, l *goquery.Selection) { labels[l.AttrOr("for", "")] = labelText(l) })
	around := map[*html.Node]string{}
	p.doc.Find("form").Each(func(_ int, s *goquery.Selection) {
		form := Form{
			Action: p.absolute(s.AttrOr("action", "")),
			Method: strings.ToLower(s.AttrOr("method", "get")),
			Name:   s.AttrOr("name", s.AttrOr("id", "")),
			Fields: []Field{},
		}
		if form.Action == "" {
			form.Action = p.base.String()
		}
		s.Find("input, select, textarea").Each(func(_ int, f *goquery.Selection) {
			field := Field{Name: f.AttrOr("name", ""), Type: goquery.NodeName(f), Label: label(f, labels, around)}
			if field.Type == "input" {
				field.Type = strings.ToLower(f.AttrOr("type", "text"))
			}
			switch field.Type {
			case "hidden", "submit", "button", "reset", "image":
				return
			}
			_, field.Required = f.Attr("required")
			f.Find("option").Each(func(_ int, o *goquery.Selection) {
				if text := textOf(o); text != "" {
					field.Options = append(field.Options, text)
				}
			})
			form.Fields = append(form.Fields, field)
		})
		forms = append(forms, form)
	})
	return forms
}

// label finds the text that belongs to a field. around keeps the texts of labels that hold fields,
// because one label can hold all of them.
func label(f *goquery.Selection, labels map[string]string, around map[*html.Node]string) string {
	if text := labels[f.AttrOr("id", "")]; text != "" {
		return text
	}
	if wrap := f.Closest("label"); wrap.Length() > 0 {
		n := wrap.Get(0)
		if _, ok := around[n]; !ok {
			wrap = wrap.Clone()
			wrap.Find("select, textarea").Remove()
			around[n] = labelText(wrap)
		}
		if around[n] != "" {
			return around[n]
		}
	}
	return tidy(f.AttrOr("aria-label", f.AttrOr("placeholder", "")))
}

func labelText(s *goquery.Selection) string {
	text := textOf(s)
	if len(text) > maxLabel {
		text = strings.ToValidUTF8(text[:maxLabel], "")
	}
	return text
}

// Tables lists data tables. Tables that only lay out the page are left out.
func (p *Page) Tables() []Table {
	tables := []Table{}
	p.doc.Find("table").Each(func(_ int, s *goquery.Selection) {
		if isLayout(s) {
			return
		}
		table := Table{Caption: textOf(s.ChildrenFiltered("caption")), Headers: []string{}, Rows: [][]string{}}
		rows(s).Each(func(i int, tr *goquery.Selection) {
			cells := []string{}
			tr.ChildrenFiltered("th, td").Each(func(_ int, c *goquery.Selection) {
				cells = append(cells, textOf(c))
				for span, _ := strconv.Atoi(c.AttrOr("colspan", "1")); span > 1 && len(cells) < 1000; span-- {
					cells = append(cells, "")
				}
			})
			onlyHeaders := tr.ChildrenFiltered("td").Length() == 0
			switch {
			case len(cells) == 0:
			case len(table.Headers) == 0 && len(table.Rows) == 0 && (onlyHeaders || tr.ParentFiltered("thead").Length() > 0):
				table.Headers = cells
			default:
				table.Rows = append(table.Rows, cells)
			}
		})
		if len(table.Rows) > 0 {
			tables = append(tables, table)
		}
	})
	return tables
}

// rows returns the rows of a table without those of tables inside it.
func rows(table *goquery.Selection) *goquery.Selection {
	return table.ChildrenFiltered("tr").AddSelection(table.ChildrenFiltered("thead, tbody, tfoot").ChildrenFiltered("tr"))
}

func isLayout(table *goquery.Selection) bool {
	role := table.AttrOr("role", "")
	return role == "presentation" || role == "none" || table.Find("table").Length() > 0 ||
		(table.Find("th").Length() == 0 && rows(table).ChildrenFiltered("td").Length() <= 1)
}

// CheckSelector reports whether a CSS selector can be used.
func CheckSelector(selector string) error {
	_, err := cascadia.ParseGroup(selector)
	return err
}

// Select returns the text of everything that matches a CSS selector.
func (p *Page) Select(selector string) []string {
	texts := []string{}
	p.doc.Find(selector).Each(func(_ int, s *goquery.Selection) {
		if goquery.NodeName(s) == "meta" {
			texts = append(texts, tidy(s.AttrOr("content", "")))
			return
		}
		texts = append(texts, textOf(s))
	})
	return texts
}

// Lacks returns the texts and selectors that the page does not have, as a reader sees it. Upper and lower
// case are the same. A selector needs an element with something in it, because scripts fill in empty ones.
func (p *Page) Lacks(texts, selectors []string) []string {
	var missing []string
	if len(texts) > 0 {
		missing = TextLacks(visibleText(p.doc.Find("body")), texts)
	}
	for _, selector := range selectors {
		found := p.doc.Find(selector).FilterFunction(func(_ int, s *goquery.Selection) bool {
			const hidden = "[" + HiddenMark + "]:not([" + HiddenMark + "=" + HiddenText + "])"
			if s.Closest(hidden).Length() > 0 {
				return false
			}
			const things = "img, picture, video, iframe, input, select, textarea, meta[content]"
			return s.Is(things) || visibleText(s) != "" || s.Find(things).FilterFunction(func(_ int, child *goquery.Selection) bool {
				return child.Closest(hidden).Length() == 0
			}).Length() > 0
		})
		if found.Length() == 0 {
			missing = append(missing, selector)
		}
	}
	return missing
}

// TextLacks returns those of the texts that are not in text.
func TextLacks(text string, texts []string) []string {
	text = strings.ToLower(tidy(text))
	return slices.DeleteFunc(slices.Clone(texts), func(s string) bool { return strings.Contains(text, strings.ToLower(tidy(s))) })
}

// Refresh returns where the page sends the reader with a meta refresh, or "".
func (p *Page) Refresh() string {
	content := p.doc.Find(`meta[http-equiv="refresh" i]`).First().AttrOr("content", "")
	delay, target, ok := strings.Cut(content, ";")
	seconds, err := strconv.ParseFloat(strings.TrimSpace(delay), 64)
	if !ok || err != nil || seconds > 5 {
		return ""
	}
	target = strings.TrimSpace(target)
	if len(target) > 4 && strings.EqualFold(target[:4], "url=") {
		target = strings.Trim(target[4:], `'" `)
	}
	return p.absolute(target)
}
