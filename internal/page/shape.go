package page

import (
	"net/url"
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
	// Gaps are the empty places that a script may fill.
	Gaps Gaps
	// Frames are those that a reader may see, and whose page is not in the HTML.
	Frames   int
	Password bool
	// SignIn is true when a reader sees a password field in the page itself, and not only in its header or
	// a dialog. SignInForm is where its form goes.
	SignIn     bool
	SignInForm string
	// Beside are the characters of Running outside that form.
	Beside int
	// Sources are the addresses of scripts, frames and form targets.
	Sources []string
}

// isFrameworkRoot reports whether an element is one that script frameworks fill in.
func isFrameworkRoot(n *html.Node) bool {
	if n.Data == "app-root" {
		return true
	}
	for _, a := range n.Attr {
		switch a.Key {
		case "ng-app", "data-reactroot":
			return true
		case "id":
			switch a.Val {
			case "root", "app", "__next", "__nuxt", "___gatsby", "svelte", "app-root", "react-root", "main-app":
				return true
			}
		}
	}
	return false
}

// isSkeleton reports whether an element is an empty box that keeps the place of something.
func isSkeleton(n *html.Node) bool {
	class := strings.ToLower(attr(n, "class"))
	placeholder := strings.Contains(class, "placeholder")
	if !placeholder && !strings.Contains(class, "skeleton") && !strings.Contains(class, "shimmer") {
		return false
	}
	const others = "img, picture, video, svg, iframe, input, textarea" // a placeholder of a picture or a field
	e := goquery.NewDocumentFromNode(n).Selection
	return !hasText(0, e) && !e.Is(others) && (!placeholder || e.Find(others).Length() == 0)
}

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
	p.doc.Find("iframe[src], iframe[data-src], frame[src]").Each(func(_ int, e *goquery.Selection) {
		at, err := url.Parse(p.absolute(e.AttrOr("src", "")))
		if err != nil || !strings.HasPrefix(at.Scheme, "http") {
			at, err = url.Parse(p.absolute(e.AttrOr("data-src", "")))
		}
		if err == nil && strings.HasPrefix(at.Scheme, "http") && !smallFrame(e.Get(0)) &&
			e.Closest("["+HiddenMark+"], [hidden]").Length() == 0 && OwnFrame(p.base, at, "") {
			s.Frames++
		}
	})
	own := map[string]bool{}
	for n := range p.doc.Get(0).Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if strings.Contains(n.Data, "-") {
			own[n.Data] = true
		}
		if isSkeleton(n) {
			s.Skeletons++
		}
		if !s.EmptyRoot && isFrameworkRoot(n) {
			s.EmptyRoot = len(textOf(goquery.NewDocumentFromNode(n).Selection)) < 40
		}
	}
	s.OwnKinds = len(own)
	s.Gaps = p.Gaps()
	s.Running = running(p.doc.Find("body"))
	s.Heading = p.heading()
	p.doc.Find("input[type=password]").EachWithBreak(func(_ int, e *goquery.Selection) bool {
		if e.Closest("["+HiddenMark+"], header, nav, footer, aside, dialog, [role=dialog]").Length() == 0 {
			form := e.Closest("form")
			s.SignIn, s.SignInForm = true, form.AttrOr("action", "")
			s.Beside = s.Running - running(form)
		}
		return !s.SignIn
	})
	p.doc.Find("script").Each(func(_ int, e *goquery.Selection) {
		kind := strings.ToLower(e.AttrOr("type", ""))
		if kind == "" || kind == "module" || strings.Contains(kind, "javascript") {
			s.Scripts++
		}
	})
	p.doc.Find("script[src], iframe[src], form[action]").Each(func(_ int, e *goquery.Selection) {
		s.Sources = append(s.Sources, strings.ToLower(e.AttrOr("src", e.AttrOr("action", ""))))
	})
	return s
}
