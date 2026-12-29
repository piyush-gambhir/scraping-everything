package main

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// What the main content of a page is, nobody can say for certain. Here the page says it itself: "main" is what
// its author put in a main element, and "around" is what is in menus, headers and footers. Only pages with
// such marks count, and only blocks that a visitor sees.
type landmarks struct{ main, around []string }

func markedIn(page string, w *wanted) *landmarks {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		return nil
	}
	doc.Find("script, style, noscript").Remove()
	center := doc.Find("main, [role=main]")
	if center.Length() == 0 {
		if center = doc.Find("article"); center.Length() != 1 {
			return nil
		}
	}
	const edges = "nav, [role=navigation], header, [role=banner], footer, [role=contentinfo]"
	around := doc.Find(edges).FilterFunction(func(_ int, s *goquery.Selection) bool {
		return s.ParentsFiltered("main, [role=main], article").Length() == 0
	})
	// A menu inside the main element is neither.
	inside := textOf(words(center.Nodes))
	outside := textOf(words(around.Nodes))
	l := &landmarks{}
	for _, block := range w.blocks {
		in, out := inside.has(block, w.words[block]), outside.has(block, w.words[block])
		if in && !out {
			l.main = append(l.main, block)
		} else if out && !in {
			l.around = append(l.around, block)
		}
	}
	if len(l.main) < readable {
		return nil
	}
	return l
}

// words is the text of some elements, each piece on a line.
func words(nodes []*html.Node) string {
	var b strings.Builder
	for _, top := range nodes {
		for n := range top.Descendants() {
			if n.Type == html.TextNode {
				b.WriteString(n.Data)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

// shares says how much of the main content and of what is around it came back.
func (l *landmarks) shares(s string, w *wanted) (main, around float64) {
	t := textOf(s)
	count := func(blocks []string) float64 {
		there := 0
		for _, block := range blocks {
			if t.has(block, w.words[block]) {
				there++
			}
		}
		return share(there, len(blocks))
	}
	return count(l.main), count(l.around)
}
