package htmlpage

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Kinds of a mistake.
const (
	TemplateToken        = "template_token"
	PlaceholderCopy      = "placeholder_copy"
	TruncatedDescription = "truncated_description"
	BrokenCell           = "broken_cell"
)

// Mistake is a text that nobody meant to publish, as far as we can guess. A page about templates can mean it.
type Mistake struct {
	Kind string `json:"kind" jsonschema:"template_token for a name that a template should have filled in, placeholder_copy, truncated_description, or broken_cell for a table cell with only a comma"`
	Text string `json:"text"`
}

const (
	loremIpsum = "lorem ipsum dolor sit amet"
	// minDescription is how long a description is before dots at its end mean that it was cut off.
	minDescription = 40
)

var (
	templateToken = regexp.MustCompile(`\$\{[a-zA-Z_$][\w$.]*\}|\{\{[a-zA-Z_][\w.]*\}\}`)
	isCode        = is(atom.Code, atom.Pre, atom.Kbd, atom.Samp)
	isCell        = is(atom.Td, atom.Th)
)

// Mistakes finds them in the text of the body, without examples of code. Text that is hidden counts too, and a name with
// spaces beside it, as in {{ first_name }}, is not found. The description is the one to check for a cut
// end, such as Meta("description"). Placeholders are phrases to look for besides "lorem ipsum dolor sit amet", in any case.
func (p *Page) Mistakes(description string, placeholders ...string) []Mistake {
	mistakes := []Mistake{}
	seen := map[Mistake]bool{}
	add := func(kind, text string) {
		if m := (Mistake{kind, text}); !seen[m] {
			seen[m] = true
			mistakes = append(mistakes, m)
		}
	}
	description = Squash(description)
	if (strings.HasSuffix(description, "…") || strings.HasSuffix(description, "...")) && utf16Length(description) >= minDescription {
		add(TruncatedDescription, description)
	}
	if p.body == nil {
		return mistakes
	}
	if first(p.body, nil, func(n *html.Node) bool { return isCell(n) && onlyComma(n) }) != nil {
		add(BrokenCell, ",")
	}
	text := p.BodyText(isCode)
	if strings.Contains(text, "${") || strings.Contains(text, "{{") {
		for _, token := range templateToken.FindAllString(text, -1) {
			add(TemplateToken, token)
		}
	}
	low := strings.ToLower(text)
	var found []string
	for _, phrase := range append([]string{loremIpsum}, placeholders...) {
		if strings.Contains(low, strings.ToLower(phrase)) {
			found = append(found, regexp.QuoteMeta(phrase))
		}
	}
	if found != nil {
		for _, copied := range regexp.MustCompile(`(?i)\b(?:`+strings.Join(found, "|")+`)\b`).FindAllString(text, -1) {
			add(PlaceholderCopy, copied)
		}
	}
	return mistakes
}

// onlyComma is for a cell like "City, State" of which both parts are missing.
func onlyComma(n *html.Node) bool {
	commas, other := 0, false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil && !other; c = c.NextSibling {
			if c.Type == html.ElementNode {
				walk(c)
			} else if c.Type == html.TextNode {
				commas += strings.Count(c.Data, ",")
				other = commas > 1 || strings.IndexFunc(c.Data, func(r rune) bool { return r != ',' && !IsSpace(r) }) >= 0
			}
		}
	}
	walk(n)
	return commas == 1 && !other
}
