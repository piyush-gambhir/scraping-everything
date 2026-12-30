package htmlpage

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Form is a form with the fields that a person could fill in.
type Form struct {
	Name   string  `json:"name,omitempty" jsonschema:"Its aria-label, or else its name or id"`
	Action string  `json:"action,omitempty" jsonschema:"The whole address that it goes to. Missing if the page gives none"`
	Method string  `json:"method" jsonschema:"get or post, or what else the page writes, in lower case"`
	Submit string  `json:"submit,omitempty" jsonschema:"The text of its button"`
	Fields []Field `json:"fields"`

	Node *html.Node `json:"-"`
}

// Field is one input, select or textarea.
type Field struct {
	Name        string   `json:"name,omitempty"`
	Type        string   `json:"type" jsonschema:"The type of an input, or else select or textarea"`
	Label       string   `json:"label,omitempty" jsonschema:"What a person reads beside it, without a star or colon at the end"`
	Placeholder string   `json:"placeholder,omitempty"`
	Required    bool     `json:"required" jsonschema:"By its attributes, or by a star in its label or placeholder"`
	Hidden      bool     `json:"hidden,omitempty" jsonschema:"The HTML itself hides it. Such a field is often a trap for robots"`
	Options     []Option `json:"options,omitempty"`
	// Asks is filled in by Details. See Purpose.
	Asks Ask `json:"asks,omitempty" jsonschema:"What it seems to ask for, by its type or by English words beside it: email, phone, website, message, name of a person, consent, one_time_code, or private for passwords and the numbers of cards, accounts and identity documents"`

	ID string `json:"-"`
	// Must is Required without the stars.
	Must bool       `json:"-"`
	Node *html.Node `json:"-"`
}

// Option is one choice of a select.
type Option struct {
	Text  string  `json:"text"`
	Value *string `json:"value,omitempty" jsonschema:"Missing if the page gives none, and then it is the text"`
}

// maxOptions is how many choices of one field are read. Lists of countries have about 250.
const maxOptions = 1000

// Forms lists the forms in the order of the page.
func (p *Page) Forms() []Form {
	forms := []Form{}
	around := map[*html.Node]string{}
	for _, n := range p.kept {
		if n.DataAtom == atom.Form {
			forms = append(forms, p.form(n, around))
		}
	}
	return forms
}

func (p *Page) form(n *html.Node, around map[*html.Node]string) Form {
	form := Form{Node: n, Name: CleanLabel(value(n, "aria-label")), Method: strings.ToLower(value(n, "method")), Fields: []Field{}}
	if form.Name == "" {
		form.Name = value(n, "name")
	}
	if form.Name == "" {
		form.Name = value(n, "id")
	}
	if form.Method == "" {
		form.Method = "get"
	}
	if action := Trim(value(n, "action")); action != "" {
		if u, err := p.base.Parse(action); err == nil {
			form.Action = u.String()
		}
	}
	labels := map[string]*html.Node{}
	var controls []*html.Node
	var button *html.Node
	for _, c := range find(n, is(atom.Label, atom.Input, atom.Select, atom.Textarea, atom.Button)) {
		switch kind, typed := Attr(c, "type"); c.DataAtom {
		case atom.Label:
			if id, ok := Attr(c, "for"); ok && labels[id] == nil {
				labels[id] = c
			}
			continue
		case atom.Button:
			if button == nil && (!typed || strings.EqualFold(kind, "submit")) {
				button = c
			}
			continue
		case atom.Input:
			if button == nil && strings.EqualFold(kind, "submit") {
				button = c
			}
		}
		controls = append(controls, c)
	}
	if button != nil {
		if button.DataAtom == atom.Input {
			form.Submit = CleanLabel(value(button, "value"))
		} else {
			form.Submit = CleanLabel(Text(button))
		}
	}
	for _, c := range controls {
		if field, ok := field(c, labels, around); ok {
			form.Fields = append(form.Fields, field)
		}
	}
	return form
}

func field(n *html.Node, labels map[string]*html.Node, around map[*html.Node]string) (Field, bool) {
	f := Field{Node: n, Type: n.Data, Name: Trim(value(n, "name")), ID: Trim(value(n, "id")), Placeholder: Squash(value(n, "placeholder"))}
	if n.DataAtom == atom.Input {
		f.Type = "text"
		if kind, ok := Attr(n, "type"); ok {
			f.Type = Trim(strings.ToLower(kind))
		}
		if f.Type == "" {
			f.Type = "text"
		}
		switch f.Type {
		case "hidden", "submit", "button", "reset", "image":
			return f, false
		}
	}
	f.Hidden = isHidden(n) || hidesItself(value(n, "style")) || Closest(n, isHidden) != nil
	var label string
	if f.ID != "" && labels[f.ID] != nil {
		label = Text(labels[f.ID])
		f.Label = CleanLabel(label)
	}
	if f.Label == "" {
		if wrap := Closest(n, is(atom.Label)); wrap != nil {
			text, ok := around[wrap]
			if !ok {
				text = CleanLabel(SquashedText(wrap, is(atom.Input, atom.Select, atom.Textarea)))
				around[wrap] = text
			}
			f.Label = text
		}
	}
	if f.Label == "" {
		f.Label = CleanLabel(value(n, "aria-label"))
	}
	if f.Label == "" {
		f.Label = CleanLabel(f.Placeholder)
	}
	f.Must = Has(n, "required") || value(n, "aria-required") == "true"
	f.Required = f.Must || strings.Contains(label, "*") || strings.Contains(f.Placeholder, "*")
	if n.DataAtom == atom.Select {
		for _, o := range find(n, is(atom.Option)) {
			if len(f.Options) == maxOptions {
				break
			}
			option := Option{Text: SquashedText(o, nil)}
			if v, ok := Attr(o, "value"); ok {
				option.Value = &v
			}
			f.Options = append(f.Options, option)
		}
	}
	return f, true
}

// CleanLabel is Squash without the stars and colons at the end.
func CleanLabel(s string) string {
	return Squash(strings.TrimRightFunc(s, func(r rune) bool { return r == '*' || r == ':' || IsSpace(r) }))
}

// hidesItself looks for "display: none" or "visibility: hidden" at the start of a declaration.
func hidesItself(style string) bool {
	if style == "" {
		return false
	}
	for declaration := range strings.SplitSeq(strings.ToLower(style), ";") {
		name, value, ok := strings.Cut(declaration, ":")
		if !ok {
			continue
		}
		name, value = Trim(name), Trim(value)
		for _, hides := range [][2]string{{"display", "none"}, {"visibility", "hidden"}} {
			if rest, ok := strings.CutPrefix(value, hides[1]); ok && name == hides[0] && !startsWithWord(rest) {
				return true
			}
		}
	}
	return false
}

func startsWithWord(s string) bool {
	return s != "" && (s[0] == '_' || s[0] >= '0' && s[0] <= '9' || s[0]|0x20 >= 'a' && s[0]|0x20 <= 'z')
}

// MaxLength is the most characters that a field takes, or -1 if the page does not say.
func (f *Field) MaxLength() int {
	raw, ok := Attr(f.Node, "maxlength")
	if n, err := strconv.Atoi(raw); ok && err == nil && n >= 0 && raw[0] != '+' && raw[0] != '-' {
		return n
	}
	return -1
}
