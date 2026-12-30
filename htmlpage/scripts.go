package htmlpage

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Scripts says how much of the page depends on scripts. Little text beside scripts that run means that a visitor
// sees more than the HTML holds.
type Scripts struct {
	Elements   int `json:"elements" jsonschema:"All elements of the page"`
	Scripts    int `json:"scripts" jsonschema:"All script elements, also those that hold data"`
	Running    int `json:"running" jsonschema:"Those that a browser runs"`
	Links      int `json:"links" jsonschema:"All a elements"`
	NeedScript int `json:"links_that_need_scripts" jsonschema:"Links with a text that lead nowhere without a script"`
	Characters int `json:"characters" jsonschema:"How much text the body holds without scripts"`
}

// Scripts counts them. Characters is left at zero, because it takes the text of the whole page: see BodyText.
func (p *Page) Scripts() Scripts { return p.counts }

// count has to come before the scripts and styles are taken out, because they can be the text of a link.
func (p *Page) count() {
	s := Scripts{Elements: len(p.all)}
	for _, e := range p.all {
		switch e.DataAtom {
		case atom.Script:
			s.Scripts++
			if !e.Inert && runs(e.Node) {
				s.Running++
			}
		case atom.A:
			s.Links++
			if !e.Inert && p.needsScript(e.Node) {
				s.NeedScript++
			}
		}
	}
	p.counts = s
}

func runs(n *html.Node) bool {
	kind, _, _ := strings.Cut(strings.ToLower(Trim(value(n, "type"))), ";")
	switch kind {
	case "", "module", "text/javascript", "application/javascript", "application/ecmascript", "text/ecmascript",
		"application/x-javascript", "text/jscript", "text/livescript":
		return Trim(value(n, "src")) != "" || Trim(Text(n)) != ""
	}
	return false
}

func (p *Page) needsScript(n *html.Node) bool {
	href := Trim(value(n, "href"))
	if href != "" && href[0] != '#' {
		if u, err := p.base.Parse(href); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			return false
		}
	}
	const javascript = "javascript:"
	calls := len(href) >= len(javascript) && strings.EqualFold(href[:len(javascript)], javascript)
	if !calls && Trim(value(n, "onclick")) == "" && Trim(value(n, "routerlink")) == "" {
		return false
	}
	return Trim(Text(n)) != "" || Trim(value(n, "aria-label")) != ""
}

const (
	maxShapeSource   = 512 << 10
	maxShapeElements = 10_000
	maxShapeDepth    = 128
	maxShape         = 256 << 10
)

// Shape stands for how the body is built: which elements are in which, without their text and attributes. Pages made
// from one template often share it, and it changes when the design does.
type Shape struct {
	Hash     string `json:"hash,omitempty" jsonschema:"The same for two pages whose bodies are built from the same elements in the same way. Missing if the page is too large for it, or has no body"`
	Elements int    `json:"elements" jsonschema:"How many elements were counted"`
	// Reason is why there is no hash.
	Reason string `json:"reason,omitempty" jsonschema:"Why there is no hash: input_byte_limit, element_limit, depth_limit, shape_byte_limit, body_unavailable or body_elements_unavailable"`
}

// Shape works it out.
func (p *Page) Shape() Shape {
	if len(p.source) > maxShapeSource {
		return Shape{Reason: "input_byte_limit"}
	}
	if p.body == nil {
		return Shape{Reason: "body_unavailable"}
	}
	var out Shape
	shape := make([]byte, 0, 32<<10)
	write := func(open, name string) bool {
		if len(shape)+len(open)+len(name)+1 > maxShape {
			out.Reason = "shape_byte_limit"
			return false
		}
		shape = append(append(append(shape, open...), name...), '>')
		return true
	}
	var walk func(n *html.Node, depth int) bool
	walk = func(n *html.Node, depth int) bool {
		out.Elements++
		switch {
		case out.Elements > maxShapeElements:
			out.Reason = "element_limit"
			return false
		case depth > maxShapeDepth:
			out.Reason = "depth_limit"
			return false
		case !write("<", n.Data):
			return false
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && !walk(c, depth+1) {
				return false
			}
		}
		return write("</", n.Data)
	}
	if !walk(p.body, 0) {
		return out
	}
	if out.Elements < 2 {
		out.Reason = "body_elements_unavailable"
		return out
	}
	sum := sha256.Sum256(shape)
	out.Hash = hex.EncodeToString(sum[:])
	return out
}

func characters(s string) int { return utf8.RuneCountInString(s) }

// DataScripts are the texts of the page's JSON-LD, in its order and as they are written.
func (p *Page) DataScripts() []string {
	var out []string
	for _, e := range p.all {
		if e.DataAtom == atom.Script && strings.EqualFold(value(e.Node, "type"), "application/ld+json") {
			out = append(out, Text(e.Node))
		}
	}
	return out
}
