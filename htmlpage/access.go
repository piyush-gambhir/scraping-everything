package htmlpage

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Access says what stands in the way of somebody who uses the page without seeing it: an assistant that works in a browser,
// or a person with a screen reader. Both go by the names and roles in the HTML.
//
// It counts more than a browser would: elements that are hidden, fields that only have a title, and buttons and links whose
// only name is the aria-label of an svg in them.
type Access struct {
	UnnamedFields  int `json:"unnamed_fields" jsonschema:"Inputs, selects and textareas without a label. A placeholder is none"`
	UnnamedButtons int `json:"unnamed_buttons" jsonschema:"Buttons without a text, label or image description"`
	UnnamedLinks   int `json:"unnamed_links"`
	WrongStates    int `json:"wrong_states" jsonschema:"Buttons that call themselves selected or invalid, which a plain button cannot be"`
	ClickableBoxes int `json:"clickable_boxes" jsonschema:"div and span elements that do something when clicked, but do not say so with a role and tabindex"`

	Tools []Tool `json:"tools" jsonschema:"The forms that the page offers to assistants, by the WebMCP attributes toolname and tooldescription"`
}

// Tool is a form that assistants can use as a tool.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Usable      bool   `json:"usable" jsonschema:"It has a description, and a name that WebMCP allows and no form before it has"`
	// Repeated is true when a form before it has the same name.
	Repeated bool `json:"-"`

	Node *html.Node `json:"-"`
}

// Access works it out.
func (p *Page) Access() Access {
	labels := map[string]bool{}
	for _, n := range p.kept {
		if n.DataAtom == atom.Label {
			labels[Trim(value(n, "for"))] = true
		}
	}
	out := Access{Tools: []Tool{}}
	seen := map[string]bool{}
	for _, n := range p.kept {
		switch n.DataAtom {
		case atom.Input, atom.Select, atom.Textarea:
			if n.DataAtom == atom.Input {
				switch strings.ToLower(Trim(value(n, "type"))) {
				case "hidden", "submit", "button", "reset", "image":
					continue
				}
			}
			if id := Trim(value(n, "id")); (id == "" || !labels[id]) && !filled(value(n, "aria-label")) && !filled(value(n, "aria-labelledby")) &&
				Closest(n, is(atom.Label)) == nil {
				out.UnnamedFields++
			}
		case atom.Button:
			if !named(n) {
				out.UnnamedButtons++
			}
			if !filled(value(n, "role")) && (Has(n, "aria-invalid") || Has(n, "aria-selected")) {
				out.WrongStates++
			}
		case atom.A:
			if Has(n, "href") && !named(n) {
				out.UnnamedLinks++
			}
		case atom.Div, atom.Span:
			if Has(n, "onclick") && !(filled(value(n, "role")) && filled(value(n, "tabindex"))) {
				out.ClickableBoxes++
			}
		case atom.Form:
			if !Has(n, "toolname") && !Has(n, "tooldescription") {
				continue
			}
			tool := Tool{Name: Trim(value(n, "toolname")), Description: Trim(value(n, "tooldescription")), Node: n}
			tool.Repeated = seen[tool.Name]
			seen[tool.Name] = true
			tool.Usable = isToolName(tool.Name) && tool.Description != "" && !tool.Repeated
			out.Tools = append(out.Tools, tool)
		}
	}
	return out
}

// isToolName has the rule of WebMCP: 1 to 128 letters, digits, "_", "-" and ".".
func isToolName(s string) bool {
	return s != "" && len(s) <= 128 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-.") == ""
}

// named reports whether a button or link has a name that is read out.
func named(n *html.Node) bool {
	return filled(value(n, "aria-label")) || filled(value(n, "aria-labelledby")) || filled(value(n, "title")) || saysSomething(n) ||
		first(n, nil, func(c *html.Node) bool { return c.DataAtom == atom.Img && filled(value(c, "alt")) }) != nil
}

func saysSomething(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode && filled(c.Data) || c.Type == html.ElementNode && saysSomething(c) {
			return true
		}
	}
	return false
}

func filled(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !IsSpace(r) }) >= 0
}
