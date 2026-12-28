package page

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Shape is what the page looks like from a distance. It is enough to tell a real page from an empty
// shell, a login form or a refusal.
type Shape struct {
	Title    string
	Text     string // everything a reader would see, on one line
	Links    int
	Images   int
	Scripts  int
	NoScript string // what readers without scripts are told
	// EmptyRoot is true when the element that a script framework fills in is still empty.
	EmptyRoot bool
	Password  bool
	// Sources are the addresses of scripts, frames and form targets.
	Sources []string
}

const frameworkRoots = "#root, #app, #__next, #__nuxt, #___gatsby, #svelte, #app-root, #react-root, #main-app, app-root, [ng-app], [data-reactroot]"

// Shape measures the page.
func (p *Page) Shape() Shape {
	s := Shape{
		Title:    tidy(p.doc.Find("head title").First().Text()),
		Text:     visibleText(p.doc.Find("body")),
		Links:    p.doc.Find("a[href]").Length(),
		Images:   p.doc.Find("img").Length(),
		NoScript: tidy(p.doc.Find("noscript").Text()),
		Password: p.doc.Find("input[type=password]").Length() > 0,
	}
	p.doc.Find("script").Each(func(_ int, e *goquery.Selection) {
		kind := strings.ToLower(e.AttrOr("type", ""))
		if kind == "" || kind == "module" || strings.Contains(kind, "javascript") {
			s.Scripts++
		}
	})
	p.doc.Find(frameworkRoots).EachWithBreak(func(_ int, e *goquery.Selection) bool {
		s.EmptyRoot = len(textOf(e)) < 40
		return !s.EmptyRoot
	})
	p.doc.Find("script[src], iframe[src], form[action]").Each(func(_ int, e *goquery.Selection) {
		s.Sources = append(s.Sources, strings.ToLower(e.AttrOr("src", e.AttrOr("action", ""))))
	})
	return s
}
