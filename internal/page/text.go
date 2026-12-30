package page

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// blocks are the elements that start on a new line. The number is how many line breaks set them
// apart: two for a paragraph, one for a list item.
var blocks = map[atom.Atom]int{
	atom.Address: 2, atom.Article: 2, atom.Aside: 2, atom.Blockquote: 2, atom.Details: 2,
	atom.Dl: 2, atom.Fieldset: 2, atom.Figure: 2, atom.Footer: 2, atom.Form: 2, atom.H1: 2,
	atom.H2: 2, atom.H3: 2, atom.H4: 2, atom.H5: 2, atom.H6: 2, atom.Header: 2, atom.Hr: 2,
	atom.Main: 2, atom.Nav: 2, atom.Ol: 2, atom.P: 2, atom.Pre: 2, atom.Section: 2, atom.Table: 2,
	atom.Ul: 2,

	atom.Body: 1, atom.Button: 1, atom.Caption: 1, atom.Dd: 1, atom.Dialog: 1, atom.Div: 1,
	atom.Dt: 1, atom.Figcaption: 1, atom.Legend: 1, atom.Li: 1, atom.Option: 1, atom.Select: 1,
	atom.Summary: 1, atom.Tbody: 1, atom.Tfoot: 1, atom.Thead: 1, atom.Tr: 1,
}

func invisible(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Head, atom.Svg, atom.Iframe, atom.Textarea, atom.Progress, atom.Meter:
		return true
	}
	return false
}

// visibleText is textOf without the parts that visitors do not see.
func visibleText(s *goquery.Selection) string {
	w := textWriter{visible: true}
	for _, n := range s.Nodes {
		w.node(n)
	}
	return tidy(w.String())
}

// running counts the characters of visibleText without links, menus, headers and footers.
func running(s *goquery.Selection) int {
	w := textWriter{visible: true, running: true}
	for _, n := range s.Nodes {
		w.node(n)
	}
	return tidyLength(w.String())
}

// textOf returns the text of a selection on one line. Unlike goquery's Text it puts a space
// between blocks, and leaves scripts out.
func textOf(s *goquery.Selection) string {
	var w textWriter
	w.all(s)
	return tidy(w.String())
}

var (
	innerSpaces = regexp.MustCompile(`[ \r\f\v\p{Z}\x{200B}\x{FEFF}]+`)
	cellSpaces  = regexp.MustCompile(` *\t[ \t]*`)
	lineEdges   = regexp.MustCompile(`[ \t]*\n[ \t]*`)
	manyLines   = regexp.MustCompile(`\n{3,}`)
)

// plainText returns the text of a tree with a line per block and a tab between table cells.
func plainText(n *html.Node) string {
	text := innerSpaces.ReplaceAllString(roughText(n), " ")
	text = cellSpaces.ReplaceAllString(text, "\t")
	text = lineEdges.ReplaceAllString(text, "\n")
	return strings.TrimSpace(manyLines.ReplaceAllString(text, "\n\n"))
}

// roughText is plainText with white space as it comes, which takes a fraction of the time.
func roughText(n *html.Node) string {
	w := textWriter{contacts: true}
	w.node(n)
	return w.String()
}

type textWriter struct {
	strings.Builder
	// contacts adds phone numbers and mail addresses that are only in a link's address.
	contacts bool
	// visible leaves out the parts with a HiddenMark, and running also links, menus, headers and footers.
	visible, running bool
	// quiet leaves out notices about cookies.
	quiet  bool
	pre    int
	breaks int
}

// breakLine makes sure that the text so far ends with at least n line breaks.
func (w *textWriter) breakLine(n int) {
	for ; w.breaks < n; w.breaks++ {
		w.WriteByte('\n')
	}
}

func (w *textWriter) all(s *goquery.Selection) {
	for _, n := range s.Nodes {
		w.node(n)
		w.breakLine(1)
	}
}

func (w *textWriter) node(n *html.Node) {
	switch {
	case n.Type == html.TextNode:
		w.text(n.Data)
		return
	case n.Type == html.ElementNode && invisible(n):
		return
	case n.DataAtom == atom.Br:
		w.WriteByte('\n')
		w.breaks++
		return
	}
	mark := ""
	if w.visible {
		if mark = attr(n, HiddenMark); mark != "" && mark != HiddenText {
			return
		}
	}
	if w.quiet && n.Type == html.ElementNode && isConsent(n) {
		return
	}
	if w.running {
		switch n.DataAtom {
		case atom.A, atom.Nav, atom.Header, atom.Footer, atom.Aside:
			return
		}
	}
	if n.DataAtom == atom.Pre {
		w.pre++
		defer func() { w.pre-- }()
	}
	lines := blocks[n.DataAtom]
	w.breakLine(lines)
	start := w.Len()
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if mark == "" || c.Type != html.TextNode {
			w.node(c)
		}
	}
	w.breakLine(lines)
	switch {
	case n.DataAtom == atom.Td || n.DataAtom == atom.Th:
		w.WriteByte('\t')
	case w.contacts && n.DataAtom == atom.A:
		if contact := hiddenContact(n, w.String()[start:]); contact != "" {
			w.WriteString(" (" + contact + ")")
		}
	}
}

func (w *textWriter) text(s string) {
	if strings.TrimSpace(s) == "" {
		if w.breaks > 0 {
			return
		}
	} else {
		w.breaks = 0
	}
	if w.pre == 0 {
		// White space in the source is not a line break on the page.
		for i := strings.IndexAny(s, "\n\t\r"); i >= 0; i = strings.IndexAny(s, "\n\t\r") {
			w.WriteString(s[:i])
			w.WriteByte(' ')
			s = s[i+1:]
		}
	}
	w.WriteString(s)
}

// hiddenContact returns the phone number or mail address of a link whose text does not show it.
func hiddenContact(a *html.Node, text string) string {
	for _, attr := range a.Attr {
		if attr.Key != "href" {
			continue
		}
		scheme, value, _ := strings.Cut(strings.TrimSpace(attr.Val), ":")
		value, _, _ = strings.Cut(value, "?")
		switch strings.ToLower(scheme) {
		case "mailto":
			if !strings.Contains(strings.ToLower(text), strings.ToLower(value)) {
				return value
			}
		case "tel":
			if d := digits(value); !strings.HasSuffix(digits(text), d[max(0, len(d)-6):]) {
				return value
			}
		}
	}
	return ""
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
