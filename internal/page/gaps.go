package page

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Gaps are the empty places of a page: boxes with nothing to read or look at. Every page has some, for lines, menus
// that are closed or things that show up later. What the HTML says about a few of them makes it likely that a script brings
// a part of the page there. The rules were made on 213 public pages, by looking at what the same box held in a browser.
type Gaps struct {
	// Sure are those that are likely to be filled.
	Sure int
	// Maybe are others that may be.
	Maybe int
}

var (
	// asides are boxes that are empty for most visitors, or for good, and those of adverts and newsletters.
	asides = regexp.MustCompile(`(?i)modal|pop-?(up|over)|overlay|toast|alert|dialog|tooltip|backdrop|curtain|portal|notif|message|error|cookie|consent|onetrust|captcha|chat|login|cart|paywall|subscri` +
		`|advert|adsense|banner|sponsor|taboola|outbrain|revcontent|mgid|criteo|newsletter|klaviyo|mailchimp|mc4wp|sign-?up` +
		`|(^|[-_ ])(ads?|gpt|dfp|prebid|guard|bg|fb-root)([-_ ]|$)|spacer|separator|divider|border|shadow|background|mask|arrow|icon|clear|sentinel|anchor|progress|load(er|ing)|pagination|scrollbar` +
		`|button|btn|close|toggle|burger|filter|autocomplete|suggest|history|recent|print|breadcrumb|video|player|ima?ge?|photo|picture|media|logo|avatar|cos_wrapper|shopify-section`)
	hides = regexp.MustCompile(`(?i)(^|[-_ ])(hidden|hide|d-none|invisible|sr-only|mobile|empty)([-_ ]|$)`)
)

// parts are words in the id of a box that holds a part of the page, or where a script puts one.
var parts = map[string]bool{}

func init() {
	for word := range strings.FieldsSeq(`result list listing product course review rating story headline new feed article grid recommendation recommend recommended
		related popular schedule price pricing content catalog catalogue ranking header footer toc nav navbar navigation menu submenu
		mount app root react vue`) {
		parts[word], parts[word+"s"] = true, true
	}
	parts["stories"] = true
}

var wordsInName = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+`)

// namesPart reports whether an id has one of those words. "newscast" and "contentment" do not.
func namesPart(id string) bool {
	return slices.ContainsFunc(wordsInName.FindAllString(id, -1), func(word string) bool { return parts[strings.ToLower(word)] })
}

const (
	// manyBoxes in one box without a word are the frame of something that is still to come.
	manyBoxes = 20
	someBoxes = 10
	// reserved is how many pixels a box has to keep free for what comes.
	reserved = 100
)

type gap struct {
	n     *html.Node
	boxes int // the elements in it
}

// Gaps finds them. They say something about a page that no browser has opened.
func (p *Page) Gaps() Gaps {
	var found []gap
	filled := map[atom.Atom]bool{} // the landmarks that hold something
	busy := 0
	// visit reports whether there is something in n, and how many elements. A gap in a gap counts as one.
	var visit func(n *html.Node, seen bool) (something bool, boxes int)
	visit = func(n *html.Node, seen bool) (something bool, boxes int) {
		seen = seen && attr(n, HiddenMark) == "" && n.DataAtom != atom.Dialog
		if seen && attr(n, "aria-busy") == "true" {
			busy++
		}
		something = strings.Contains(attr(n, "style"), "url(") // a picture
		start := len(found)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				something = something || tidy(c.Data) != ""
			case c.Type != html.ElementNode:
			case shows(c):
				something = true
			case !invisible(c):
				in, more := visit(c, seen)
				something = something || in
				boxes += 1 + more
			}
		}
		switch {
		case something:
			filled[n.DataAtom] = true
		case seen && isBox(n):
			found = append(found[:start], gap{n, boxes})
		}
		return something, boxes
	}
	if body := p.doc.Find("body"); body.Length() > 0 {
		visit(body.Get(0), true)
	}
	out := Gaps{Sure: busy}
	lists := 0
	for _, g := range found {
		id, class := attr(g.n, "id"), attr(g.n, "class")
		counts := &out.Maybe
		switch {
		case g.boxes >= manyBoxes, isLandmark(g.n) && !filled[g.n.DataAtom], keepsRoom(g.n), namesPart(id):
			counts = &out.Sure
		case g.n.DataAtom == atom.Ul || g.n.DataAtom == atom.Ol || g.n.DataAtom == atom.Table:
			counts = &lists
		case g.boxes < someBoxes:
			continue
		}
		// These take the most time, and most boxes do not get here.
		if !asides.MatchString(id+" "+class) && !hides.MatchString(class) {
			*counts++
		}
	}
	// One empty list is nothing special.
	if lists >= 3 {
		out.Sure += lists
	}
	return out
}

// shows reports whether an element is something to see without any text.
func shows(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Img, atom.Picture, atom.Video, atom.Audio, atom.Svg, atom.Canvas, atom.Iframe, atom.Object, atom.Embed, atom.Input, atom.Textarea, atom.Select, atom.Button:
		return true
	}
	return false
}

// keepsRoom reports whether a box keeps room for what comes.
func keepsRoom(n *html.Node) bool {
	style := attr(n, "style")
	if !strings.Contains(style, "min-height") {
		return false
	}
	least, _ := pixels(styleOf(style)["min-height"])
	return least >= reserved
}

func isLandmark(n *html.Node) bool {
	return slices.Contains([]atom.Atom{atom.Header, atom.Footer, atom.Main, atom.Nav}, n.DataAtom)
}

func isBox(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Div, atom.Section, atom.Article, atom.Aside, atom.Ul, atom.Ol, atom.Table:
		return true
	}
	return isLandmark(n)
}
