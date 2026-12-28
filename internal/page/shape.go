package page

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// Shape is what the page looks like from a distance. It is enough to tell a real page from an empty
// shell, a login form or a refusal.
type Shape struct {
	Title    string
	Heading  string // the first h1 that a reader would see
	Text     string // everything a reader would see, on one line
	Running  int    // the characters of Text outside links, menus, headers and footers
	Hidden   int    // the characters that a reader would not see
	Links    int
	Images   int
	Scripts  int
	NoScript string // what readers without scripts are told
	// EmptyRoot is true when the element that a script framework fills in is still empty.
	EmptyRoot bool
	// Skeletons are the grey boxes that keep the place of what a script will bring.
	Skeletons int
	// OwnKinds is how many kinds of elements of the site's own there are, such as <shop-card>.
	OwnKinds int
	// Frames are those that a reader may see, and whose page is not in the HTML.
	Frames   int
	Password bool
	// SignIn is true when a reader sees a password field in the page itself, and not only in its header or
	// a dialog. SignInForm is where its form goes.
	SignIn     bool
	SignInForm string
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
	s.Hidden = max(0, size(p.doc.Find("body"))-utf8.RuneCountInString(s.Text))
	s.Skeletons = p.doc.Find(`[class*="skeleton" i], [class*="shimmer" i], [class*="placeholder" i]`).FilterFunction(func(_ int, e *goquery.Selection) bool {
		const others = "img, picture, video, svg, iframe, input, textarea" // a placeholder of a picture or a field
		return !hasText(0, e) && !e.Is(others) && (e.Find(others).Length() == 0 || !strings.Contains(strings.ToLower(e.AttrOr("class", "")), "placeholder"))
	}).Length()
	p.doc.Find("iframe[src], iframe[data-src], frame[src]").Each(func(_ int, e *goquery.Selection) {
		at, err := url.Parse(p.absolute(e.AttrOr("src", "")))
		if err != nil || !strings.HasPrefix(at.Scheme, "http") {
			at, err = url.Parse(p.absolute(e.AttrOr("data-src", "")))
		}
		small := func(name string) bool { n, err := strconv.Atoi(e.AttrOr(name, "")); return err == nil && n < 50 }
		if err == nil && strings.HasPrefix(at.Scheme, "http") && !small("width") && !small("height") &&
			e.Closest("["+HiddenMark+"], [hidden]").Length() == 0 && OwnFrame(p.base, at, "") {
			s.Frames++
		}
	})
	own := map[string]bool{}
	for n := range p.doc.Get(0).Descendants() {
		if n.Type == html.ElementNode && strings.Contains(n.Data, "-") {
			own[n.Data] = true
		}
	}
	s.OwnKinds = len(own)
	s.Running = utf8.RuneCountInString(runningText(p.doc.Find("body")))
	p.doc.Find("h1").EachWithBreak(func(_ int, e *goquery.Selection) bool {
		if e.Closest("["+HiddenMark+"]").Length() == 0 {
			s.Heading = headingText(e)
		}
		return s.Heading == ""
	})
	p.doc.Find("input[type=password]").EachWithBreak(func(_ int, e *goquery.Selection) bool {
		if e.Closest("["+HiddenMark+"], header, nav, footer, aside, dialog, [role=dialog]").Length() == 0 {
			s.SignIn, s.SignInForm = true, e.Closest("form").AttrOr("action", "")
		}
		return !s.SignIn
	})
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
