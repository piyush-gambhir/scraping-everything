// Package htmlpage reads facts from HTML that you already have: its links as they are written, its forms,
// pictures, prices, fonts and files, whether it needs scripts to show anything, what nobody meant to publish, and
// what an assistant cannot make out. It opens no connections.
//
// It keeps to what the HTML says. Nothing is left out because a stylesheet or a script would hide it, and what is
// in frames is not looked at. White space means what it means in JavaScript, and addresses are read as browsers
// read them, so the results are the same as those of a script in the page.
//
// The work is done in the caller's process. A program that reads pages from strangers has to be able to end it.
package htmlpage

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/markup"
	"github.com/piyush-gambhir/scraping-everything/weburl"
)

const (
	// maxTags and maxCopies are far above what real pages need. See Parse.
	maxTags   = 1_000_000
	maxCopies = 4_000_000
)

// ErrTooMuch is returned for a page with a million tags, or one with elements more than 512 levels deep.
var ErrTooMuch error = fault.New(fault.TooLarge, "the page has more parts, or deeper ones, than we take on")

// Element is one element of the page.
type Element struct {
	*html.Node
	// Inert is true for what is in a template. No visitor sees it before a script uses it.
	Inert bool
}

// Page is a parsed page.
type Page struct {
	source string
	root   *html.Node
	body   *html.Node
	url    *weburl.URL
	base   *weburl.URL
	all    []Element
	kept   []*html.Node
	styles map[*html.Node]map[string]string
	read   *Reading
	counts Scripts
}

// Parse reads a page. The address is where it came from, and links are read against it. The parser repairs what
// is wrong in the HTML as a browser does, with scripts on, so what is in a noscript is text and not elements.
func Parse(source, address string) (*Page, error) { return ParseWith(source, address, Options{}) }

// Options change how a page is parsed.
type Options struct {
	// OnlyOptions reads a select element as browsers did before 2025: tags in it that are not options, groups of
	// options or lines are dropped, and their text stays. Turn it on to compare with a parser that still does so.
	OnlyOptions bool
}

// ParseWith is Parse with options.
func ParseWith(source, address string, options Options) (*Page, error) {
	u, err := weburl.Parse(address)
	if err != nil {
		return nil, fault.New(fault.InvalidURL, "the address of the page cannot be read")
	}
	tags := strings.Count(source, "<")
	if tags > maxTags || tags*(1+openFormatting(source)) > maxCopies*8 || markup.ManyMerges(source) {
		return nil, ErrTooMuch
	}
	parsed := plainDoctype(source)
	if options.OnlyOptions {
		parsed = onlyOptions(parsed)
	}
	root, err := html.Parse(strings.NewReader(parsed))
	if err != nil {
		return nil, ErrTooMuch // more than 512 levels, which is all that the parser refuses
	}
	p := &Page{source: source, root: root, url: u, base: u, styles: map[*html.Node]map[string]string{}}
	p.all = make([]Element, 0, tags/2)
	p.collect(root, false)
	for _, e := range p.all {
		if href, ok := Attr(e.Node, "href"); ok && e.DataAtom == atom.Base && e.Namespace == "" && !e.Inert {
			if base, err := u.Parse(href); err == nil && (base.Scheme == "http" || base.Scheme == "https") {
				p.base = base
			}
			break
		}
	}
	p.count()
	p.kept = make([]*html.Node, 0, len(p.all))
	p.strip(root)
	return p, nil
}

// plainDoctype writes the name in <!DOCTYPE HTML> in lower case. The parser takes any other for the mark of a page
// from the nineties, in which a table can be part of a paragraph. Browsers do not.
func plainDoctype(source string) string {
	const start = "<!doctype"
	i := 0
	for {
		i += len(source[i:]) - len(strings.TrimLeft(source[i:], " \t\r\n\f\ufeff"))
		if !strings.HasPrefix(source[i:], "<!--") {
			break
		}
		end := strings.Index(source[i:], "-->")
		if end < 0 {
			return source
		}
		i += end + len("-->")
	}
	if len(source) < i+len(start) || !strings.EqualFold(source[i:i+len(start)], start) {
		return source
	}
	i += len(start)
	i += len(source[i:]) - len(strings.TrimLeft(source[i:], " \t\r\n\f"))
	const name = "html"
	if len(source) < i+len(name) || source[i:i+len(name)] == name || !strings.EqualFold(source[i:i+len(name)], name) {
		return source
	}
	return source[:i] + name + source[i+len(name):]
}

// collect lists all elements, and gives each attribute one value as a browser does.
func (p *Page) collect(n *html.Node, inert bool) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if c.Namespace != "" {
			oneValueEach(c)
		}
		if c.DataAtom == atom.Body && p.body == nil && c.Namespace == "" {
			p.body = c
		}
		p.all = append(p.all, Element{c, inert})
		p.collect(c, inert || c.DataAtom == atom.Template || c.DataAtom == atom.Noscript)
	}
}

// oneValueEach merges href and xlink:href, which scripts see under one name.
func oneValueEach(n *html.Node) {
	if len(n.Attr) < 2 {
		return
	}
	places := make(map[string]int, len(n.Attr))
	kept := n.Attr[:0]
	for _, a := range n.Attr {
		if i, ok := places[a.Key]; ok {
			kept[i].Val = a.Val
			continue
		}
		places[a.Key] = len(kept)
		kept = append(kept, a)
	}
	n.Attr = kept
}

func (p *Page) strip(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.ElementNode {
			switch c.DataAtom {
			case atom.Script, atom.Style, atom.Noscript, atom.Template:
				n.RemoveChild(c)
			default:
				p.kept = append(p.kept, c)
				p.strip(c)
			}
		}
		c = next
	}
}

// openFormatting is about how many formatting elements can be open at once. The parser opens those again in
// every paragraph after them, as the standard says, so hundreds of them make hundreds of copies.
func openFormatting(source string) int {
	open, total, most := map[string]int{}, 0, 0
	for rest := source; ; {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			return most
		}
		rest = rest[start+1:]
		end := strings.HasPrefix(rest, "/")
		if end {
			rest = rest[1:]
		}
		n := 0
		for n < len(rest) && n < 7 && rest[n]|0x20 >= 'a' && rest[n]|0x20 <= 'z' {
			n++
		}
		if n == 0 || n == len(rest) || strings.IndexByte("\t\n\f\r />", rest[n]) < 0 {
			continue
		}
		name := rest[:n]
		if !formatting[name] {
			if name = strings.ToLower(name); !formatting[name] {
				continue
			}
		}
		switch {
		case !end:
			open[name]++
			total++
			most = max(most, total)
		case open[name] > 0:
			open[name]--
			total--
		}
	}
}

var formatting = map[string]bool{
	"b": true, "big": true, "code": true, "em": true, "font": true, "i": true, "nobr": true, "s": true,
	"small": true, "strike": true, "strong": true, "tt": true, "u": true,
}

// Root is the document without its scripts, styles, templates and noscript parts.
func (p *Page) Root() *html.Node { return p.root }

// Body is the body of the page, or nil if it has none.
func (p *Page) Body() *html.Node { return p.body }

// Elements lists what Root holds, in the order of the page.
func (p *Page) Elements() []*html.Node { return p.kept }

// All lists every element of the page as it was read, also scripts and what is in templates.
func (p *Page) All() []Element { return p.all }

// URL is the address of the page.
func (p *Page) URL() *weburl.URL { return p.url }

// Base is what relative addresses are read against: the first base element if it has a usable address, or else
// the address of the page.
func (p *Page) Base() *weburl.URL { return p.base }

// Attr returns an attribute, and whether there is one.
func Attr(n *html.Node, name string) (value string, ok bool) {
	for i := range n.Attr {
		if n.Attr[i].Key == name {
			return n.Attr[i].Val, true
		}
	}
	return "", false
}

// Has reports whether there is an attribute.
func Has(n *html.Node, name string) bool { _, ok := Attr(n, name); return ok }

func value(n *html.Node, name string) string { v, _ := Attr(n, name); return v }

// Closest returns the nearest element that fits, from n upwards, or nil.
func Closest(n *html.Node, fits func(*html.Node) bool) *html.Node {
	for ; n != nil && n.Type == html.ElementNode; n = n.Parent {
		if fits(n) {
			return n
		}
	}
	return nil
}

func isHidden(n *html.Node) bool { return Has(n, "hidden") }

func (p *Page) inBody(n *html.Node) bool {
	for n = n.Parent; n != nil; n = n.Parent {
		if n == p.body {
			return true
		}
	}
	return false
}

// find lists the elements in n that fit, in the order of the page.
func find(n *html.Node, fits func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode {
				if fits(c) {
					out = append(out, c)
				}
				walk(c)
			}
		}
	}
	walk(n)
	return out
}

func is(names ...atom.Atom) func(*html.Node) bool {
	return func(n *html.Node) bool { return slices.Contains(names, n.DataAtom) }
}
