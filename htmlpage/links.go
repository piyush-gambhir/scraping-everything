package htmlpage

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/piyush-gambhir/scraping-everything/weburl"
)

// Link is an a element with an address. The same address can come more than once.
type Link struct {
	Href string   `json:"href" jsonschema:"The address as the page writes it"`
	URL  string   `json:"url,omitempty" jsonschema:"The whole address, as a browser reads it. Missing if no browser could open it"`
	Text string   `json:"text" jsonschema:"What a reader sees of it, or else its image description, aria-label or title. Empty if it is hidden"`
	Rel  []string `json:"rel,omitempty" jsonschema:"The words of its rel attribute, in lower case"`

	Address *weburl.URL `json:"-"`
	Node    *html.Node  `json:"-"`
}

// Links lists every link in the order of the page.
func (p *Page) Links() []Link {
	links := []Link{}
	for _, n := range p.kept {
		href, ok := Attr(n, "href")
		if n.DataAtom != atom.A || !ok {
			continue
		}
		link := Link{Href: href, Text: linkText(n), Node: n}
		if u, err := p.base.Parse(href); err == nil {
			link.Address, link.URL = u, u.String()
		}
		if rel := value(n, "rel"); rel != "" {
			link.Rel = unique(Fields(strings.ToLower(rel)))
		}
		links = append(links, link)
	}
	return links
}

func linkText(n *html.Node) string {
	if Closest(n, isHidden) != nil {
		return ""
	}
	if text := SquashedText(n, isHidden); text != "" {
		return text
	}
	if img := first(n, isHidden, func(c *html.Node) bool { return c.DataAtom == atom.Img && Has(c, "alt") }); img != nil {
		if alt := Squash(value(img, "alt")); alt != "" {
			return alt
		}
	}
	if label := Squash(value(n, "aria-label")); label != "" {
		return label
	}
	return Squash(value(n, "title"))
}

// first is the first element in n that fits, without those in elements that skip says.
func first(n *html.Node, skip, fits func(*html.Node) bool) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || skip != nil && skip(c) {
			continue
		}
		if fits(c) {
			return c
		}
		if found := first(c, skip, fits); found != nil {
			return found
		}
	}
	return nil
}

func unique(list []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Kinds of a file that a page loads.
const (
	Script = "script"
	Style  = "style"
	Font   = "font"
	Pic    = "image"
)

// File is a file that the page loads by its HTML alone.
type File struct {
	Kind string `json:"kind" jsonschema:"script, style, font or image"`
	URL  string `json:"url"`

	// Href is the address as the page writes it.
	Href    string      `json:"-"`
	Address *weburl.URL `json:"-"`
}

// Files lists the scripts, stylesheets, preloaded fonts and pictures of the page in its order.
func (p *Page) Files() []File {
	files := []File{}
	add := func(kind, raw string) {
		if raw = Trim(raw); raw == "" {
			return
		}
		if u, err := p.base.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			files = append(files, File{kind, u.String(), raw, u})
		}
	}
	for _, e := range p.all {
		switch e.DataAtom {
		case atom.Script:
			add(Script, value(e.Node, "src"))
		case atom.Img:
			add(Pic, value(e.Node, "src"))
		case atom.Link:
			sheet, preload := false, false
			for _, rel := range Fields(strings.ToLower(value(e.Node, "rel"))) {
				sheet, preload = sheet || rel == "stylesheet", preload || rel == "preload"
			}
			href, as := value(e.Node, "href"), strings.ToLower(value(e.Node, "as"))
			switch {
			case sheet, preload && as == "style":
				add(Style, href)
			case preload && as == "font":
				add(Font, href)
			case preload && as == "image":
				add(Pic, href)
			}
		}
	}
	return files
}

// Image is an img element. The same picture can come more than once.
type Image struct {
	URL        string   `json:"url,omitempty" jsonschema:"The first of its addresses that can be read. Pictures in the page itself have none"`
	Alt        *string  `json:"alt" jsonschema:"Its description. null if there is no alt attribute, which is an error, and empty if the page says that it needs none"`
	Width      *float64 `json:"width,omitempty" jsonschema:"From its attribute"`
	Height     *float64 `json:"height,omitempty" jsonschema:"From its attribute"`
	HasSize    bool     `json:"has_size" jsonschema:"The HTML says how much room it needs, so the page does not jump when it loads"`
	Decorative bool     `json:"decorative" jsonschema:"The page hides it from screen readers"`
	Hidden     bool     `json:"hidden" jsonschema:"The HTML itself hides it"`
	Pixel      bool     `json:"pixel" jsonschema:"At most one pixel high or wide, as counters of visitors are"`

	// OldFormat is worked out from the names of its files.
	OldFormat bool `json:"old_format" jsonschema:"A JPEG or PNG, and the page offers no AVIF or WebP instead"`

	// Addresses are those in src and srcset, as they are written, and then the first 200 in the sources of its picture
	// element. They can be cut off there, and nothing says so.
	Addresses []string `json:"-"`
	// Main is the address in src, as it is written. If there is only a stand-in, it is the one that a script loads later,
	// from data-src or data-lazy-src. It is empty if there is none.
	Main string     `json:"-"`
	Node *html.Node `json:"-"`
}

// Undescribed reports whether a description is missing that somebody who cannot see the picture would need.
func (i *Image) Undescribed() bool { return i.Alt == nil && !i.Decorative }

var (
	oldFormat   = regexp.MustCompile(`(?i)\.(?:jpe?g|png)$`)
	newerFormat = regexp.MustCompile(`(?i)image/(?:avif|webp)|\.(?:avif|webp)(?:[\s\x{a0}\x{feff}\x{2000}-\x{200a}\x{3000}?#,]|$)`)
)

// mainAddress is Image.Main.
func mainAddress(n *html.Node) string {
	standIn := func(address string) bool { return address == "" || strings.HasPrefix(address, "data:") }
	address := Trim(value(n, "src"))
	if standIn(address) {
		later, ok := Attr(n, "data-src")
		if !ok {
			later = value(n, "data-lazy-src")
		}
		address = Trim(later)
	}
	if standIn(address) {
		return ""
	}
	return address
}

// offersNewer reports whether the page has an img element in a newer format too. known keeps what picture elements offer.
func offersNewer(n *html.Node, known map[*html.Node]bool) bool {
	if newerFormat.MatchString(value(n, "srcset")) || newerFormat.MatchString(value(n, "data-srcset")) {
		return true
	}
	picture := Closest(n, is(atom.Picture))
	if picture == nil {
		return false
	}
	newer, ok := known[picture]
	if !ok {
		newer = first(picture, nil, func(c *html.Node) bool {
			return c.DataAtom == atom.Source && (newerFormat.MatchString(value(c, "type")) || newerFormat.MatchString(value(c, "srcset")))
		}) != nil
		known[picture] = newer
	}
	return newer
}

// Images lists every picture in the body, in the order of the page.
func (p *Page) Images() []Image {
	images := []Image{}
	hiding, newer, sources := map[*html.Node]bool{}, map[*html.Node]bool{}, map[*html.Node][]string{}
	for _, n := range p.kept {
		if n.DataAtom != atom.Img || !p.inBody(n) {
			continue
		}
		image := Image{Node: n, Width: Dimension(value(n, "width")), Height: Dimension(value(n, "height"))}
		if alt, ok := Attr(n, "alt"); ok {
			image.Alt = &alt
		}
		style := p.style(n)
		small := func(v *float64, name string) bool { return v != nil && *v <= 1 || isPixel(style[name]) }
		image.Pixel = small(image.Width, "width") || small(image.Height, "height")
		image.Hidden = p.hidden(n, hiding)
		role, _, _ := strings.Cut(Squash(strings.ToLower(value(n, "role"))), " ")
		image.Decorative = role == "none" || role == "presentation" ||
			Closest(n, func(a *html.Node) bool { return value(a, "aria-hidden") == "true" }) != nil
		set := func(name string) bool { return style[name] != "" && style[name] != "auto" }
		image.HasSize = image.Width != nil && *image.Width > 0 && image.Height != nil && *image.Height > 0 ||
			set("aspect-ratio") || set("width") && set("height")
		if src, ok := Attr(n, "src"); ok {
			image.Addresses = append(image.Addresses, src)
		}
		for _, c := range Candidates(value(n, "srcset")) {
			image.Addresses = append(image.Addresses, c.URL)
		}
		if n.Parent.DataAtom == atom.Picture {
			offered, ok := sources[n.Parent]
			if !ok {
				offered = sourcesOf(n.Parent)
				sources[n.Parent] = offered
			}
			image.Addresses = append(image.Addresses, offered...)
		}
		for _, raw := range image.Addresses {
			if u, err := p.base.Parse(raw); Trim(raw) != "" && err == nil && (u.Scheme == "http" || u.Scheme == "https") {
				image.URL = u.String()
				break
			}
		}
		if image.Main = mainAddress(n); image.Main != "" {
			u, err := p.base.Parse(image.Main)
			image.OldFormat = err == nil && oldFormat.MatchString(u.Path) && !offersNewer(n, newer)
		}
		images = append(images, image)
	}
	return images
}

// maxSources is how many addresses the source elements of one picture can have. Each img in it gets them all.
const maxSources = 200

func sourcesOf(picture *html.Node) (addresses []string) {
	for c := picture.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom != atom.Source {
			continue
		}
		for _, candidate := range Candidates(value(c, "srcset")) {
			if len(addresses) == maxSources {
				return addresses
			}
			addresses = append(addresses, candidate.URL)
		}
	}
	return addresses
}

// hidden reports whether the HTML hides n or an element around it. known keeps what was found out.
func (p *Page) hidden(n *html.Node, known map[*html.Node]bool) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	if hides, ok := known[n]; ok {
		return hides
	}
	style := p.style(n)
	hides := isHidden(n) || style["display"] == "none" || style["visibility"] == "hidden" || p.hidden(n.Parent, known)
	known[n] = hides
	return hides
}

// style reads a style attribute.
func (p *Page) style(n *html.Node) map[string]string {
	raw, ok := Attr(n, "style")
	if !ok {
		return nil
	}
	if style, ok := p.styles[n]; ok {
		return style
	}
	out, important := map[string]string{}, map[string]bool{}
	eachDeclaration(strings.ToLower(raw), func(name, value string, first bool) {
		if name == "" || value == "" || important[name] && !first {
			return
		}
		out[name] = value
		important[name] = important[name] || first
	})
	p.styles[n] = out
	return out
}

// eachDeclaration takes a style attribute apart. first is true for one marked as important.
func eachDeclaration(style string, yield func(name, value string, first bool)) {
	for declaration := range strings.SplitSeq(style, ";") {
		name, value, ok := strings.Cut(declaration, ":")
		if !ok {
			continue
		}
		value = Trim(value)
		first := false
		if rest, ok := strings.CutSuffix(value, "important"); ok {
			if rest, ok = strings.CutSuffix(Trim(rest), "!"); ok {
				value, first = Trim(rest), true
			}
		}
		yield(Trim(name), value, first)
	}
}

// Dimension reads the number that a width or height starts with.
func Dimension(s string) *float64 {
	s = Trim(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return nil
	}
	if end+1 < len(s) && s[end] == '.' && s[end+1] >= '0' && s[end+1] <= '9' {
		for end++; end < len(s) && s[end] >= '0' && s[end] <= '9'; {
			end++
		}
	}
	n, err := strconv.ParseFloat(s[:end], 64)
	if err != nil && math.IsInf(n, 0) {
		n = math.MaxFloat64
	}
	return &n
}

// isPixel is for lengths in styles: 0, 1px and so on.
func isPixel(s string) bool {
	number, px := strings.CutSuffix(s, "px")
	if number == "" || strings.Trim(number, "0123456789.") != "" || strings.Count(number, ".") > 1 || strings.HasSuffix(number, ".") {
		return false
	}
	n, err := strconv.ParseFloat(number, 64)
	return err == nil && n <= 1 && (px || n == 0)
}

// Candidate is one address in a srcset, with the width or the density that it is for.
type Candidate struct {
	URL           string
	Width, Pixels float64
}

// Candidates reads a srcset attribute.
func Candidates(srcset string) []Candidate {
	var out []Candidate
	for i := 0; i < len(srcset); {
		for i < len(srcset) && (srcset[i] == ',' || spaceAt(srcset, i) > 0) {
			i += max(1, spaceAt(srcset, i))
		}
		if i >= len(srcset) {
			break
		}
		start := i
		for i < len(srcset) && spaceAt(srcset, i) == 0 {
			i++
		}
		address, descriptor := srcset[start:i], ""
		if strings.HasSuffix(address, ",") {
			address = strings.TrimRight(address, ",")
		} else {
			start = i
			for depth := 0; i < len(srcset) && (srcset[i] != ',' || depth > 0); i++ {
				switch srcset[i] {
				case '(':
					depth++
				case ')':
					depth = max(0, depth-1)
				}
			}
			descriptor = strings.ToLower(Trim(srcset[start:i]))
		}
		if address == "" {
			continue
		}
		switch {
		case descriptor == "":
			out = append(out, Candidate{URL: address, Pixels: 1})
		case strings.HasSuffix(descriptor, "w"):
			if n, ok := positive(descriptor[:len(descriptor)-1], false); ok {
				out = append(out, Candidate{URL: address, Width: n})
			}
		case strings.HasSuffix(descriptor, "x"):
			if n, ok := positive(descriptor[:len(descriptor)-1], true); ok {
				out = append(out, Candidate{URL: address, Pixels: n})
			}
		}
	}
	return out
}

// positive reads the number of a descriptor, which is whole for widths.
func positive(s string, fraction bool) (float64, bool) {
	mantissa, exponent, hasExponent := strings.Cut(s, "e")
	if hasExponent {
		if exponent = strings.TrimLeft(exponent, "+-"); len(s)-len(mantissa)-1-len(exponent) > 1 || exponent == "" || strings.Trim(exponent, "0123456789") != "" {
			return 0, false
		}
	}
	allowed := "0123456789"
	if fraction {
		allowed += "."
	}
	if mantissa == "" || strings.Trim(mantissa, allowed) != "" || strings.Count(mantissa, ".") > 1 || strings.HasSuffix(mantissa, ".") || hasExponent && !fraction {
		return 0, false
	}
	n, _ := strconv.ParseFloat(s, 64)
	return n, n > 0
}
