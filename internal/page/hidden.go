package page

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// HiddenMark is the attribute on elements of a Page that visitors do not see. For a page from a browser it
// comes from Mark.Hidden, because only a browser knows the stylesheets. Otherwise markHidden sets it, from
// what the HTML itself says.
//
// Its value is HiddenAll for the element with all that is in it, HiddenText for its own text only,
// HiddenAway for an element that is pushed off the screen, HiddenFlat for one that has no height or width and
// cuts off what is in it, and HiddenBelow for one that is hidden only because an element around it is.
const (
	HiddenMark  = "data-scrape-hidden"
	HiddenAll   = "all"
	HiddenText  = "text"
	HiddenAway  = "away"
	HiddenFlat  = "flat"
	HiddenBelow = "below"
)

// markHidden marks what visitors do not see. What they can open stays: closed tabs, answers and slides
// hold real content, such as a product's details or the hours of a shop.
func (p *Page) markHidden(rendered bool) {
	opened := map[string]bool{} // by a button that says whether it is open
	p.doc.Find("[aria-controls][aria-expanded], [aria-controls][role=tab]").Each(func(_ int, s *goquery.Selection) {
		for _, id := range strings.Fields(s.AttrOr("aria-controls", "")) {
			opened[id] = true
		}
	})
	openers := map[*html.Node]bool{} // such buttons, and all that they are in
	p.doc.Find("[aria-expanded]").Each(func(_ int, s *goquery.Selection) {
		for n := s.Get(0); n != nil && !openers[n]; n = n.Parent {
			openers[n] = true
		}
	})
	heading := p.doc.Find("h1").First()
	// A part with the main heading is not hidden text. The page waits for its scripts to show it, or an
	// open dialog has hidden all that is behind it.
	holdsPage := func(n *html.Node) bool {
		s := goquery.NewDocumentFromNode(n)
		return n.DataAtom == atom.Main || s.Find("main, [role=main]").Length() > 0 || heading.Length() > 0 && s.Contains(heading.Get(0))
	}
	// An open dialog tells screen readers to leave out all the rest, which everybody else sees behind it. Only a
	// browser knows that a dialog is open.
	behind := rendered && p.doc.Find("[role=dialog], [role=alertdialog], [aria-modal=true], dialog[open]").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return s.Closest("["+HiddenMark+"], [aria-hidden=true]").Length() == 0 && hasText(0, s)
	}).Length() > 0
	var walk func(n *html.Node, canOpen bool)
	walk = func(n *html.Node, canOpen bool) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			mark := attr(c, HiddenMark)
			if mark == "" {
				if mark = hiddenBy(c, rendered); mark != "" && (holdsPage(c) || behind && c.Parent.DataAtom == atom.Body) {
					mark = ""
				}
			}
			below := canOpen
			if mark != "" && (canBeOpened(c, opened) || mark == HiddenFlat && isBesideOpener(c, openers)) {
				mark, below = "", true
			}
			if mark == HiddenBelow && canOpen || (mark == HiddenAway || mark == HiddenFlat) && isSpokenPrice(c) {
				mark = ""
			}
			setMark(c, mark)
			if mark == "" || mark == HiddenText {
				walk(c, below)
			}
		}
	}
	if body := p.doc.Find("body"); body.Length() > 0 {
		// Many pages hide the body itself until their scripts have run.
		walk(body.Get(0), false)
	}
}

// hiddenBy returns the mark that the HTML of an element calls for.
func hiddenBy(n *html.Node, rendered bool) string {
	for _, a := range n.Attr {
		switch {
		case a.Key == "aria-hidden" && strings.EqualFold(a.Val, "true"):
			return HiddenAll
		case rendered:
			// The browser has looked at the rest.
		case a.Key == "hidden" && !strings.EqualFold(a.Val, "until-found"):
			return HiddenAll
		case a.Key == "style":
			if mark := hiddenByStyle(n, a.Val); mark != "" {
				return mark
			}
		}
	}
	return ""
}

// styleOf reads a style attribute.
func styleOf(style string) map[string]string {
	rules := map[string]string{}
	if style == "" {
		return rules
	}
	for rule := range strings.SplitSeq(strings.ToLower(style), ";") {
		name, value, _ := strings.Cut(rule, ":")
		value, _, _ = strings.Cut(value, "!")
		rules[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}
	return rules
}

// pixels reads a length in pixels. Zero needs no unit.
func pixels(value string) (length float64, ok bool) {
	value = strings.TrimSpace(value)
	length, err := strconv.ParseFloat(strings.TrimRight(value, "abcdefghijklmnopqrstuvwxyz%"), 64)
	return length, err == nil && (length == 0 || !strings.ContainsAny(value, "abcdefghijklmnopqrstuvwxyz%") || strings.HasSuffix(value, "px"))
}

// isFlat reports whether an element has no height or width, and cuts off what is in it.
func isFlat(rules map[string]string) bool {
	overflow := rules["overflow"] + rules["overflow-x"] + rules["overflow-y"]
	if overflow == "" || strings.Contains(overflow, "visible") {
		return false
	}
	return slices.ContainsFunc([]string{"height", "max-height", "width", "max-width"}, func(name string) bool {
		size, ok := pixels(rules[name])
		return ok && size <= 1
	})
}

// hiddenByStyle does for a style attribute what a browser does for all styles, in internal/browser.
func hiddenByStyle(n *html.Node, style string) string {
	rules := styleOf(style)
	number := func(name string) float64 {
		value, err := strconv.ParseFloat(strings.TrimRight(rules[name], "%abcdefghijklmnopqrstuvwxyz"), 64)
		if err != nil {
			return 100
		}
		return value
	}
	switch {
	case rules["display"] == "none", rules["visibility"] == "hidden", rules["visibility"] == "collapse":
		return HiddenAll
	case number("opacity") == 0 && !movesIn(rules), rules["content-visibility"] == "hidden":
		return HiddenAll
	case shrunk.MatchString(rules["transform"]), shrunk.MatchString("scale(" + strings.ReplaceAll(rules["scale"], " ", ",") + ")"):
		return HiddenAll
	case (rules["position"] == "absolute" || rules["position"] == "fixed") &&
		(min(number("left"), number("top"), number("right"), number("bottom")) <= -999 || clipped.MatchString(rules["clip"])),
		number("text-indent") <= -999, clipped.MatchString(rules["clip-path"]):
		return HiddenAway
	case isFlat(rules):
		return HiddenFlat
	case tiny.MatchString(rules["font-size"]):
		if goquery.NewDocumentFromNode(n).Find("[class], [style]").Length() == 0 {
			return HiddenAll
		}
		return HiddenText // a common way to close gaps. The parts inside have a size of their own
	}
	return ""
}

var (
	// shrunk is a scale of zero, in one direction or in both.
	shrunk  = regexp.MustCompile(`scale(x|y|3d)?\(\s*([^,)]+,\s*)?(0+(\.0*)?|\.0+)%?\s*[,)]`)
	tiny    = regexp.MustCompile(`^([01](\.0*)?|0?\.\d+)(px|pt)?$|^0[a-z%]+$`)
	clipped = regexp.MustCompile(`^(rect\((0|1)(px)?[, ]+(0|1)(px)?[, ]+(0|1)(px)?[, ]+(0|1)(px)?\)|inset\((50|100)%)`)
)

// movesIn reports whether an element is set up to fade or slide in when the reader gets to it.
func movesIn(rules map[string]string) bool {
	for _, name := range []string{"transform", "-webkit-transform", "translate", "scale", "transition", "animation", "will-change", "filter"} {
		if v := rules[name]; v != "" && v != "none" && rules["pointer-events"] != "none" {
			return true
		}
	}
	return false
}

var (
	folded = regexp.MustCompile(`(?i)(accordi|collaps|faq|expand|tab-?(pane|panel|content)|slide|carousel)`)
	copied = regexp.MustCompile(`(?i)(clone|duplicate)`)
)

// canBeOpened reports whether a hidden element is one that a visitor can open.
func canBeOpened(n *html.Node, opened map[string]bool) bool {
	names := attr(n, "id") + " " + attr(n, "class")
	switch attr(n, "role") {
	case "tabpanel", "tooltip":
		return true
	case "region":
		return attr(n, "aria-labelledby") != ""
	case "dialog", "alertdialog", "menu", "navigation":
		return false
	}
	return n.DataAtom != atom.Nav && (opened[attr(n, "id")] || folded.MatchString(names) && !copied.MatchString(names))
}

// isBesideOpener reports whether a button that says whether something is open comes right before the
// element, or before one around it. Many folded answers have nothing else in common.
func isBesideOpener(n *html.Node, openers map[*html.Node]bool) bool {
	for range 3 {
		before := n.PrevSibling
		for i := 0; before != nil && before.Type != html.ElementNode && i < 10; i++ {
			before = before.PrevSibling
		}
		if openers[before] {
			return true
		}
		if n = n.Parent; n == nil {
			return false
		}
	}
	return false
}

// isSpokenPrice finds text for screen readers that stands for what the eye sees next to it. Shops write
// a price once as a whole for the ear, and once in pieces for the eye.
func isSpokenPrice(n *html.Node) bool {
	if size(goquery.NewDocumentFromNode(n).Selection) > 60 {
		return false
	}
	before, after := n.PrevSibling, n.NextSibling
	for before != nil && before.Type != html.ElementNode {
		before = before.PrevSibling
	}
	for after != nil && after.Type != html.ElementNode {
		after = after.NextSibling
	}
	return before != nil && attr(before, "aria-hidden") == "true" || after != nil && attr(after, "aria-hidden") == "true"
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func setMark(n *html.Node, mark string) {
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return a.Key == HiddenMark })
	if mark != "" {
		n.Attr = append(n.Attr, html.Attribute{Key: HiddenMark, Val: mark})
	}
}

// removeHidden takes the marked parts out, and counts those that have text.
func removeHidden(body *goquery.Selection) (parts int) {
	body.Find("[" + HiddenMark + "]").Each(func(_ int, s *goquery.Selection) {
		n := s.Get(0)
		if attr(n, HiddenMark) != HiddenText {
			if hasText(0, s) {
				parts++
			}
			s.Remove()
			return
		}
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.TextNode && strings.TrimSpace(c.Data) != "" {
				parts++
				n.RemoveChild(c)
			}
			c = next
		}
	})
	return parts
}

// maxStreamed is far above the parts of a real page.
const maxStreamed = 1000

var streamed = regexp.MustCompile(`\$R([CSR])\("([^"]+)","([^"]+)"`)

// placeStreamed puts the parts that React sent late in their places, as its script would do. They come
// at the end of the page in hidden elements, and can be all there is to read.
func (p *Page) placeStreamed() {
	var pairs [][2]string // a place and what belongs there
	paired := map[string]bool{}
	scripts := p.doc.Find("script[src]").Length() > 0
	p.doc.Find("script").Each(func(_ int, s *goquery.Selection) {
		if s.Get(0).FirstChild == nil {
			return
		}
		for _, m := range streamed.FindAllStringSubmatch(s.Get(0).FirstChild.Data, -1) {
			if m[1] == "S" {
				m[2], m[3] = m[3], m[2]
			}
			pairs = append(pairs, [2]string{m[2], m[3]})
			paired[m[3]] = true
		}
	})
	named := map[string]*html.Node{}
	p.doc.Find("template[id], [hidden][id]").Each(func(_ int, s *goquery.Selection) {
		id := s.AttrOr("id", "")
		named[id] = s.Get(0)
		// The script may be in a file of its own. The numbers are usually the same.
		if number, ok := strings.CutPrefix(id, "S:"); ok && !paired[id] && scripts {
			pairs = append(pairs, [2]string{"B:" + number, id})
		}
	})
	for _, pair := range pairs[:min(len(pairs), maxStreamed)] {
		place, part := named[pair[0]], named[pair[1]]
		if place == nil || part == nil || place.Parent == nil || part.Parent == nil || place.DataAtom != atom.Template {
			continue
		}
		inside, depth := false, 0
		for n := place.Parent; n != nil; n = n.Parent {
			inside = inside || n == part
			depth++
		}
		if inside || depth > 100 { // no page of React's nests its parts like this
			continue
		}
		part.Parent.RemoveChild(part)
		for end := endOfWaiting(place); end != nil && place.NextSibling != end; {
			place.Parent.RemoveChild(place.NextSibling)
		}
		moveChildren(part, place.Parent, place)
		place.Parent.RemoveChild(place)
	}
}

// endOfWaiting returns the comment after what readers see while a part is on its way, or nil.
func endOfWaiting(place *html.Node) *html.Node {
	if place.PrevSibling == nil || place.PrevSibling.Type != html.CommentNode || place.PrevSibling.Data != "$?" {
		return nil
	}
	open := 0
	for n := place.NextSibling; n != nil; n = n.NextSibling {
		switch {
		case n.Type != html.CommentNode:
		case strings.HasPrefix(n.Data, "$"):
			open++
		case n.Data == "/$" && open == 0:
			return n
		case n.Data == "/$":
			open--
		}
	}
	return nil
}

var smuggled = regexp.MustCompile(`\x{1F3F4}[\x{E0030}-\x{E0039}\x{E0061}-\x{E007A}]{3,6}\x{E007F}|[\x{E0000}-\x{E007F}]+|[\x{200B}-\x{200D}\x{2060}-\x{2064}\x{FEFF}\x{180E}]{2,}|[\x{FE00}-\x{FE0F}\x{E0100}-\x{E01EF}]{2,}`)

// CleanText drops characters that nobody sees and a program reads: tags and runs of characters without a
// width. One such character by itself has a job in Hindi, Persian and emoji, and tags have one in flags.
func CleanText(s string) string {
	if !mayBeSmuggled(s) {
		return s
	}
	return smuggled.ReplaceAllStringFunc(s, func(run string) string {
		first, size := utf8.DecodeRuneInString(run)
		switch {
		case first == 0x1F3F4:
			return run
		case first < 0xE0000 && strings.Count(run, run[:size])*size == len(run):
			return run[:size] // typed twice
		}
		return ""
	})
}

// mayBeSmuggled is a quick look for what smuggled finds: a tag, or two of the other characters in a row. Nearly no
// text has any.
func mayBeSmuggled(s string) bool {
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c < 0xE1:
			i++
		case c == 0xF3: // E0000 and above
			return true
		case !isWidthless(s[i:]):
			i++
		case isWidthless(s[i+3:]):
			return true
		default:
			i += 3
		}
	}
	return false
}

// isWidthless reports whether a text starts with one of the characters of three bytes in smuggled.
func isWidthless(s string) bool {
	if len(s) < 3 {
		return false
	}
	switch s[0] {
	case 0xE1:
		return s[1] == 0xA0 && s[2] == 0x8E // 180E
	case 0xE2:
		return s[1] == 0x80 && s[2] >= 0x8B && s[2] <= 0x8D || s[1] == 0x81 && s[2] >= 0xA0 && s[2] <= 0xA4 // 200B to 200D, and 2060 to 2064
	case 0xEF:
		return s[1] == 0xBB && s[2] == 0xBF || s[1] == 0xB8 && s[2] <= 0x8F // FEFF, and FE00 to FE0F
	}
	return false
}
