package page

import (
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Web components keep their content in a shadow root, and frames hold a page of their own. Visitors see it
// all as one page, so compose makes it one: every shadow root takes the place that a browser gives it, and
// every frame whose page is written in the HTML becomes an element with that page in it.
//
// A shadow root is written as <template shadowrootmode>, and the page in a frame as srcdoc. A site may send
// both itself. For a page from a browser, internal/browser writes them.

const (
	// FrameMark is the attribute with the page in a frame that a visitor sees, as a browser shows it. In a
	// page from a browser it counts instead of srcdoc, which is how that page was at first.
	FrameMark = "data-scrape-frame"
	// MaxFrameDepth is how deep frames in frames are followed.
	MaxFrameDepth = 2
)

// composer puts one page together.
type composer struct {
	source string // the attribute with the page in a frame
	added  int    // how much of the frames' own addresses went into those on the page
}

func (p *composer) compose(root *html.Node, base *url.URL, depth int) error {
	defer func() {
		// A page of the old kind has a <frameset> instead of a body.
		for n := range root.Descendants() {
			if n.DataAtom == atom.Frameset {
				n.Data, n.DataAtom = "body", atom.Body
				if n.Parent.DataAtom == atom.Body {
					n.Data, n.DataAtom = "div", atom.Div
				}
			}
		}
	}()
	// The list grows while hosts and frames bring in others.
	for list := []*html.Node{root}; len(list) > 0; {
		n := list[len(list)-1]
		list = list[:len(list)-1]
		if n.Type == html.ElementNode {
			fillFromShadow(n)
			if (n.DataAtom == atom.Iframe || n.DataAtom == atom.Frame) && depth < MaxFrameDepth {
				if err := p.openFrame(n, base, depth); err != nil {
					return err
				}
				continue
			}
		}
		if n.DataAtom == atom.Template {
			continue
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			list = append(list, c)
		}
	}
	return nil
}

// fillFromShadow replaces the children of an element by its shadow root, with those children in its slots.
// A child that no slot takes is not shown, so it goes.
func fillFromShadow(host *html.Node) {
	var shadow *html.Node
	for c := host.FirstChild; c != nil && shadow == nil; c = c.NextSibling {
		if c.DataAtom == atom.Template && slices.Contains([]string{"open", "closed"}, strings.ToLower(attr(c, "shadowrootmode"))) {
			shadow = c
		}
	}
	if shadow == nil {
		return
	}
	host.RemoveChild(shadow)
	given := map[string][]*html.Node{} // by the name of the slot
	for c := host.FirstChild; c != nil; c = host.FirstChild {
		host.RemoveChild(c)
		name := ""
		switch c.Type {
		case html.ElementNode:
			name = attr(c, "slot")
		case html.TextNode:
		default:
			continue
		}
		given[name] = append(given[name], c)
	}
	moveChildren(shadow, host, nil)
	var fill func(n *html.Node)
	fill = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode && c.DataAtom != atom.Template {
				if c.DataAtom == atom.Slot {
					name := attr(c, "name")
					if parts := given[name]; len(parts) > 0 {
						for c.FirstChild != nil {
							c.RemoveChild(c.FirstChild)
						}
						for _, part := range parts {
							// Its slot was that of this host. Now it may be a child of another.
							part.Attr = slices.DeleteFunc(part.Attr, func(a html.Attribute) bool { return a.Key == "slot" })
							c.AppendChild(part)
						}
						delete(given, name)
					} else {
						fill(c)
					}
					c.Attr = slices.DeleteFunc(c.Attr, func(a html.Attribute) bool { return a.Key == "name" })
					if c.Data, c.DataAtom = "span", atom.Span; len(c.Attr) == 0 {
						unwrap(c)
					}
				} else {
					fill(c)
				}
			}
			c = next
		}
	}
	fill(host)
}

// openFrame turns a frame into a part of the page, if the page in it is there.
func (p *composer) openFrame(n *html.Node, base *url.URL, depth int) error {
	source := attr(n, p.source)
	if source == "" {
		return nil
	}
	inner, err := parseHTML(source)
	if err != nil {
		return err
	}
	var body *html.Node
	at := base
	for c := range inner.Descendants() {
		switch {
		case c.DataAtom == atom.Base && at == base:
			if u, err := base.Parse(strings.TrimSpace(attr(c, "href"))); err == nil && u.Host != "" {
				at = u
			}
		case c.DataAtom == atom.Body && body == nil:
			body = c
		}
	}
	if body == nil {
		return nil
	}
	if err := p.compose(body, at, depth+1); err != nil {
		return err
	}
	if at != base {
		if err := p.resolve(body, at); err != nil {
			return err
		}
	}
	for n.FirstChild != nil {
		n.RemoveChild(n.FirstChild)
	}
	n.Data, n.DataAtom = "div", atom.Div
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return a.Key == FrameMark || a.Key == "srcdoc" || a.Key == "src" })
	moveChildren(body, n, nil)
	return nil
}

// resolve writes the addresses in a frame in full, because the frame has a base of its own.
func (p *composer) resolve(body *html.Node, at *url.URL) error {
	for c := range body.Descendants() {
		for i, a := range c.Attr {
			switch a.Key {
			case "href", "src", "action", "data-src":
				u, err := at.Parse(strings.TrimSpace(a.Val))
				if err != nil {
					continue
				}
				c.Attr[i].Val = u.String()
				if p.added += max(0, len(c.Attr[i].Val)-len(a.Val)); p.added > maxAddresses {
					return errTooMuch
				}
			}
		}
	}
	return nil
}
