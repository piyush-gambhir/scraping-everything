package htmlpage

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

const (
	knowledgeHeading = 200
	knowledgeLabel   = 80
	knowledgeTable   = 200_000
)

type knowledge struct {
	b strings.Builder
	// tables holds what replaces a table, or "" if it stays.
	tables map[*html.Node]string
	// text is all that is read, on one line, and headings holds where the text of each heading starts and ends in it.
	// Headings can be in each other, so reading each by itself would read the same text hundreds of times.
	text     squasher
	headings map[*html.Node][2]int
}

func (k *knowledge) read(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			k.text.write(c.Data)
		} else if c.Type == html.ElementNode && !notKnowledge(c) {
			start := k.text.Len()
			k.read(c)
			if headingLevel(c) != "" {
				k.headings[c] = [2]int{start, k.text.Len()}
			}
		}
	}
}

func headingLevel(n *html.Node) string {
	switch n.Data {
	case "h2":
		return "## "
	case "h3", "summary", "dt":
		return "### "
	}
	return ""
}

// Knowledge writes the page for a program that answers questions from it: line by line, with headings marked as in
// Markdown, and in a simple table the name of its column before each value. Menus, page headers and footers, forms, cookie
// notices and what the HTML hides are left out, and so is what stands outside the main element or the only article.
func (p *Page) Knowledge() string {
	k := &knowledge{tables: map[*html.Node]string{}, headings: map[*html.Node][2]int{}}
	k.b.Grow(len(p.source) / 8)
	k.text.Grow(len(p.source) / 8)
	k.read(p.root)
	var main, article *html.Node
	articles := 0
	var look func(*html.Node)
	look = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || notKnowledge(c) {
				continue
			}
			if main == nil && (c.Data == "main" || value(c, "role") == "main") {
				main = c
			}
			if c.Data == "article" {
				articles++
				article = c
			}
			if k.heading(c) == "" && (c.Data != "table" || k.table(c) == "") {
				look(c)
			}
		}
	}
	look(p.root)
	root := p.body
	if root == nil || notKnowledge(root) || notKnowledge(root.Parent) {
		return ""
	}
	if main != nil {
		root = main
	} else if articles == 1 {
		root = article
	}
	k.replaced(root)
	return tidy(k.b.String())
}

// notKnowledge reports whether an element is about the site and not the page, or is hidden.
func notKnowledge(n *html.Node) bool {
	switch n.Data {
	case "nav", "footer", "header", "form", "button", "iframe", "svg", "script", "style", "noscript", "template":
		return true
	}
	for _, a := range n.Attr {
		switch a.Key {
		case "hidden":
			return true
		case "aria-hidden":
			if strings.EqualFold(a.Val, "true") {
				return true
			}
		case "role":
			if a.Val == "navigation" || a.Val == "banner" || a.Val == "contentinfo" {
				return true
			}
		case "id":
			if a.Val == "onetrust-banner-sdk" || a.Val == "cookie-banner" {
				return true
			}
		case "class":
			if strings.Contains(a.Val, "cookie") || strings.Contains(a.Val, "breadcrumbs") {
				for _, class := range Fields(a.Val) {
					if class == "cookie-banner" || class == "cookie-consent" || class == "breadcrumbs" {
						return true
					}
				}
			}
		case "style":
			if hides(a.Val) {
				return true
			}
		}
	}
	return false
}

// hides reads a style attribute. An empty value counts here, and takes back what was said before it.
func hides(style string) bool {
	low := strings.ToLower(style)
	if !strings.Contains(low, "none") && !strings.Contains(low, "hidden") {
		return false
	}
	var values [2]string
	var important [2]bool
	eachDeclaration(low, func(name, value string, first bool) {
		i := slices.Index([]string{"display", "visibility"}, name)
		if i >= 0 && (first || !important[i]) {
			values[i], important[i] = value, first
		}
	})
	return values[0] == "none" || values[1] == "hidden"
}

// heading is what replaces a heading, or "" if n is none or a very long one.
func (k *knowledge) heading(n *html.Node) string {
	at, ok := k.headings[n]
	if !ok || at[1]-at[0] > 3*knowledgeHeading+1 { // no character takes more than three bytes for each of its units
		return ""
	}
	if text := strings.TrimPrefix(k.text.String()[at[0]:at[1]], " "); text != "" && utf16Length(text) <= knowledgeHeading {
		return "\n" + headingLevel(n) + text + "\n"
	}
	return ""
}

// plain is the text in n, with its headings and tables replaced.
func (k *knowledge) plain(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				b.WriteString(c.Data)
			case c.Type != html.ElementNode || notKnowledge(c):
			default:
				if t := k.heading(c); t != "" {
					b.WriteString(t)
				} else if t := k.tables[c]; t != "" {
					b.WriteString(t)
				} else {
					walk(c)
				}
			}
		}
	}
	walk(n)
	return b.String()
}

// table writes a simple table with its headers beside each value, or returns "" if it is not simple.
func (k *knowledge) table(table *html.Node) string {
	if written, ok := k.tables[table]; ok {
		return written
	}
	k.tables[table] = ""
	var rows []*html.Node
	simple := true
	var look func(*html.Node)
	look = func(n *html.Node) {
		for c := n.FirstChild; c != nil && simple; c = c.NextSibling {
			if c.Type != html.ElementNode || notKnowledge(c) || k.heading(c) != "" {
				continue
			}
			if c.Data == "table" || Has(c, "colspan") || Has(c, "rowspan") {
				simple = false
			}
			if c.Data == "tr" {
				rows = append(rows, c)
			}
			look(c)
		}
	}
	if look(table); !simple || len(rows) < 2 {
		return ""
	}
	kept := func(n *html.Node, name string) []*html.Node {
		var out []*html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == name && !notKnowledge(c) {
				out = append(out, c)
			}
		}
		return out
	}
	var labels []string
	for _, th := range kept(rows[0], "th") {
		label := Trim(k.plain(th))
		if label == "" || utf16Length(label) > knowledgeLabel {
			return ""
		}
		labels = append(labels, label)
	}
	if len(labels) == 0 {
		return ""
	}
	var lines []string
	left := knowledgeTable
	for _, row := range rows[1:] {
		cells := kept(row, "td")
		if len(cells) != len(labels) {
			return ""
		}
		parts := make([]string, len(cells))
		for i, td := range cells {
			parts[i] = labels[i] + ": " + Squash(k.plain(td))
		}
		line := strings.Join(parts, " | ")
		if left -= utf16Length(line); left < 0 {
			return ""
		}
		lines = append(lines, line)
	}
	caption := ""
	for _, c := range kept(table, "caption") {
		caption += k.plain(c)
	}
	if caption = Trim(caption); caption != "" {
		caption += "\n"
	}
	k.tables[table] = "\n" + caption + strings.Join(lines, "\n\n") + "\n"
	return k.tables[table]
}

// replaced writes what is in n, or what replaces it.
func (k *knowledge) replaced(n *html.Node) {
	if t := k.heading(n); t != "" {
		k.b.WriteString(t)
	} else if t := k.tables[n]; t != "" {
		k.b.WriteString(t)
	} else {
		k.write(n)
	}
}

func (k *knowledge) write(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			k.b.WriteString(c.Data)
			continue
		}
		if c.Type != html.ElementNode || notKnowledge(c) {
			continue
		}
		if c.Data == "br" {
			k.b.WriteByte('\n')
			continue
		}
		k.replaced(c)
		switch c.Data {
		case "td", "th":
			k.b.WriteString(" | ")
		case "p", "h1", "h2", "h3", "h4", "h5", "h6", "li", "tr", "section", "div":
			k.b.WriteByte('\n')
		}
	}
}

// tidy joins spaces, takes them off the ends of lines, and leaves at most one empty line.
func tidy(s string) string {
	out := make([]byte, 0, len(s))
	space, lines := false, 0
	for i := range len(s) {
		switch c := s[i]; c {
		case ' ', '\t':
			space = true
		case '\n':
			lines++
		default:
			if lines > 0 {
				out = append(out, "\n\n"[:min(lines, 2)]...)
			} else if space {
				out = append(out, ' ')
			}
			space, lines = false, 0
			out = append(out, c)
		}
	}
	return Trim(string(out))
}
