package htmlpage

import "golang.org/x/net/html"

// Details are the facts of a page that its text does not tell.
type Details struct {
	Base       string     `json:"base" jsonschema:"What the relative addresses on the page are read against"`
	Canonical  string     `json:"canonical,omitempty" jsonschema:"The address that the head names as the real one. Missing if there is none or more than one, or the head is broken"`
	Languages  []Language `json:"languages" jsonschema:"The other languages of the page, as its head lists them"`
	ThemeColor string     `json:"theme_color,omitempty" jsonschema:"As the page writes it"`
	Fonts      []string   `json:"fonts" jsonschema:"The fonts that the HTML names. Those in stylesheet files are not in it"`
	Links      []Link     `json:"links"`
	Images     []Image    `json:"images"`
	Forms      []Form     `json:"forms"`
	Prices     []Price    `json:"prices" jsonschema:"What something costs, by English words near the amount"`
	Files      []File     `json:"files" jsonschema:"The scripts, stylesheets, fonts and pictures that the HTML loads"`
	Shape      Shape      `json:"shape"`
	Scripts    Scripts    `json:"scripts"`
	Mistakes   []Mistake  `json:"mistakes" jsonschema:"Texts that nobody meant to publish. A guess: hidden text counts too, and {{ name }} with spaces is not found"`
	Access     Access     `json:"access" jsonschema:"What an assistant in a browser, or a person with a screen reader, cannot make out. Hidden elements count too. The title of a field and the aria-label of a drawing in a button or link do not count as a name"`
	// Incomplete names the lists that hold only a part.
	Incomplete []string `json:"incomplete,omitempty" jsonschema:"The lists that hold only a part, because the page has more than we look at. asks means that only the first 1,000 fields say what they ask for"`
}

// Language is one hreflang link.
type Language struct {
	Hreflang string `json:"hreflang"`
	Href     string `json:"href" jsonschema:"The address as the page writes it"`
	URL      string `json:"url,omitempty"`
	Tag      string `json:"tag" jsonschema:"The element as the page writes it"`
	Repeated bool   `json:"repeated_attributes" jsonschema:"An attribute is written twice, and only the first counts"`
}

const (
	maxLanguages = 200
	maxTag       = 4096
	maxMistakes  = 100
	maxAsks      = 1000
)

// Details collects them all. Its parts do not lead back into the page: ask for Links and so on if you need the elements.
func (p *Page) Details() *Details {
	head := p.Head()
	d := &Details{
		Base: p.base.String(), Fonts: Fonts(html.UnescapeString(p.source)), Languages: []Language{},
		Links: p.Links(), Images: p.Images(), Forms: p.Forms(), Files: p.Files(), Shape: p.Shape(), Scripts: p.Scripts(), Access: p.Access(),
	}
	if u := p.Canonical(head); u != nil {
		d.Canonical = u.String()
	}
	d.ThemeColor, _ = p.Meta("theme-color")
	d.Scripts.Characters = characters(p.BodyText(nil))
	if head != nil {
		for _, l := range head.Links {
			hreflang, ok := l.Get("hreflang")
			if !ok || !l.is("alternate") {
				continue
			}
			if len(d.Languages) == maxLanguages {
				d.Incomplete = append(d.Incomplete, "languages")
				break
			}
			language := Language{Hreflang: hreflang, Tag: l.Tag, Repeated: l.Repeated}
			language.Href, _ = l.Get("href")
			if u, err := p.url.Parse(language.Href); err == nil {
				language.URL = u.String()
			}
			if len(language.Tag) > maxTag {
				language.Tag = language.Tag[:back(language.Tag, maxTag, 1)]
			}
			d.Languages = append(d.Languages, language)
		}
	}
	var complete bool
	if d.Prices, complete = p.Prices(); !complete {
		d.Incomplete = append(d.Incomplete, "prices")
	}
	description, _ := p.Meta("description")
	if d.Mistakes = p.Mistakes(description); len(d.Mistakes) > maxMistakes {
		d.Mistakes = d.Mistakes[:maxMistakes]
		d.Incomplete = append(d.Incomplete, "mistakes")
	}
	for i := range d.Links {
		d.Links[i].Address, d.Links[i].Node = nil, nil
	}
	for i := range d.Images {
		d.Images[i].Addresses, d.Images[i].Main, d.Images[i].Node = nil, "", nil
	}
	asked := 0
	for i := range d.Forms {
		d.Forms[i].Node = nil
		for j := range d.Forms[i].Fields {
			field := &d.Forms[i].Fields[j]
			if asked++; asked <= maxAsks {
				field.Asks = field.Purpose()
			}
			field.Node = nil
		}
	}
	if asked > maxAsks {
		d.Incomplete = append(d.Incomplete, "asks")
	}
	for i := range d.Access.Tools {
		d.Access.Tools[i].Node = nil
	}
	for i := range d.Prices {
		d.Prices[i] = Price{Amount: d.Prices[i].Amount, Currency: d.Prices[i].Currency, Kind: d.Prices[i].Kind, Sentence: d.Prices[i].Sentence}
	}
	for i := range d.Files {
		d.Files[i] = File{Kind: d.Files[i].Kind, URL: d.Files[i].URL}
	}
	return d
}

func (l *HeadLink) is(rel string) bool {
	for _, r := range l.Rel {
		if r == rel {
			return true
		}
	}
	return false
}
