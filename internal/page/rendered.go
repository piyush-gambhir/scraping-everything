package page

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A page from a browser carries what only the browser knows: what is hidden, and what is in frames and shadow
// roots. internal/browser writes it into a copy of the page, as attributes whose names start with a Mark.
// Nothing in the page ever sees the copy or the name, so nothing in it can write, change or remove one.

// Mark is the start of those names. It is another one for every read. The empty one stands for a page
// that did not come from a browser.
type Mark string

// Hidden is on elements that visitors do not see, with one of the values of HiddenMark.
func (m Mark) Hidden() string { return string(m) + "-hidden" }

// Frame is on a frame that a visitor sees, with the page in it. Such a page is written the same way.
func (m Mark) Frame() string { return string(m) + "-frame" }

// Root is on a template that stands for a shadow root. A page can have others that only look like one.
func (m Mark) Root() string { return string(m) + "-root" }

// Clean returns a page as it was before the browser marked it. The pages in its frames are srcdoc then,
// which every reader of HTML knows.
func (m Mark) Clean(source string) string {
	pairs := []string{" " + m.Frame() + "=", " srcdoc="}
	// In a frame, and in a frame in it, quotes are escaped.
	for _, quote := range []string{`"`, "&quot;", "&amp;quot;"} {
		pairs = append(pairs, " "+m.Root()+"="+quote+quote, "")
		for _, value := range []string{HiddenAll, HiddenText, HiddenAway, HiddenFlat, HiddenBelow} {
			pairs = append(pairs, " "+m.Hidden()+"="+quote+value+quote, "")
		}
	}
	return strings.NewReplacer(pairs...).Replace(source)
}

// maxDepth is how deep elements may be in each other. The parser has the same limit.
const maxDepth = 512

// empty are the elements that are written without an end.
var empty = map[atom.Atom]bool{
	atom.Area: true, atom.Base: true, atom.Basefont: true, atom.Bgsound: true, atom.Br: true, atom.Col: true, atom.Embed: true,
	atom.Frame: true, atom.Hr: true, atom.Img: true, atom.Input: true, atom.Keygen: true, atom.Link: true, atom.Meta: true,
	atom.Param: true, atom.Source: true, atom.Track: true, atom.Wbr: true,
}

// readTree reads HTML that a browser wrote, tag by tag. parseHTML would put it right first: it moves a
// paragraph out of another one, and text out of a table. A script can build such a page, and its hidden
// text would get away from the mark around it.
func readTree(source string) (*html.Node, error) {
	root := &html.Node{Type: html.DocumentNode}
	open := []*html.Node{root}
	nodes := 0
	for z := html.NewTokenizer(strings.NewReader(source)); ; {
		kind := z.Next()
		if kind == html.ErrorToken {
			return root, nil // the end. Reading from memory has no other error
		}
		t := z.Token()
		n := &html.Node{Data: t.Data, DataAtom: t.DataAtom, Attr: t.Attr}
		top := open[len(open)-1]
		switch kind {
		case html.TextToken:
			n.Type = html.TextNode
		case html.CommentToken:
			n.Type = html.CommentNode
		case html.DoctypeToken:
			n.Type = html.DoctypeNode
		case html.EndTagToken:
			if len(open) > 1 && top.Data == t.Data {
				open = open[:len(open)-1]
			}
			continue
		default:
			n.Type = html.ElementNode
			n.Namespace = namespaceIn(top, t.DataAtom)
		}
		if nodes++; nodes > maxNodes || len(open) > maxDepth {
			return nil, errTooMuch
		}
		top.AppendChild(n)
		if n.Type == html.ElementNode && !empty[n.DataAtom] {
			open = append(open, n)
		}
	}
}

// namespaceIn is the namespace of an element in another one.
func namespaceIn(parent *html.Node, name atom.Atom) string {
	switch {
	case name == atom.Svg:
		return "svg"
	case name == atom.Math:
		return "math"
	case parent.DataAtom == atom.Foreignobject, parent.DataAtom == atom.ForeignObject, parent.DataAtom == atom.AnnotationXml:
		return ""
	case parent.DataAtom == atom.Desc && parent.Namespace == "svg", parent.DataAtom == atom.Title && parent.Namespace == "svg":
		return ""
	}
	return parent.Namespace
}
