package page

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/markup"
)

// A page of a few kilobytes can ask for gigabytes of work. These limits are far above what real
// pages need.
const (
	maxNodes = 1_000_000
	// maxWork bounds the text of the page times its depth, because some steps look at an element's
	// text once for every element around it. Every node counts as 16 characters.
	maxWork = 1 << 29
	// maxSpan is the most columns or rows that one table cell may cover.
	maxSpan = 100
	// maxPadding is how many empty cells may be needed to make every row of a table equally long.
	maxPadding = 5_000_000
	// maxShifts bounds how many cells are moved to make place for spans.
	maxShifts = 1_000_000_000
	// maxAddresses bounds what the page's own address adds to those on the page, when they are written in
	// full.
	maxAddresses = 20 << 20
	// maxLabel is where the label of a form field is cut.
	maxLabel = 1000
	// maxMicrodata bounds the text in one page's microdata, where a page can repeat itself.
	maxMicrodata = 5_000_000
)

var errTooMuch = fault.New(fault.TooLarge, "the page has more parts, or deeper ones, than we take on")

// parseHTML is html.Parse for pages from strangers.
func parseHTML(source string) (*html.Node, error) {
	tags := strings.Count(source, "<")
	if tags > 2*maxNodes || markup.ManyMerges(source) {
		return nil, errTooMuch
	}
	safe := tags*(1+openFormatting(source)) <= 4*maxNodes
	if !safe {
		source = inline.ReplaceAllString(source, "<${1}${2}"+renamed+"${3}")
	}
	root, err := html.ParseWithOptions(strings.NewReader(source), html.ParseOptionEnableScripting(true))
	if err != nil {
		// The parser accepts everything but an element that is more than 512 levels deep.
		return nil, errTooMuch
	}
	if !safe {
		restore(root)
	}
	return root, nil
}

// The parser opens a formatting element that was not closed again in every paragraph after it, as
// the standard says. Hundreds of them on a long page make hundreds of copies of the page. When that
// could happen, these elements get another name while the page is parsed. Then they end with the
// element around them.
var inline = regexp.MustCompile(`(?i)<(/?)(b|big|code|em|font|i|nobr|s|small|strike|strong|tt|u)([\t\n\f\r />])`)

const renamed = "-scrape-inline"

// openFormatting is the most formatting elements that can be open at once. It counts tags wherever
// they are, also in scripts, because only the parser knows what is one.
func openFormatting(source string) int {
	const most = 512 // the parser gives up there
	plain := map[string]int{}
	open := 0
	for rest := source; open < most; {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			break
		}
		rest = rest[start+1:]
		length := 0
		for length < len(rest) && length <= len("strike") && (rest[length]|0x20 >= 'a' && rest[length]|0x20 <= 'z') {
			length++
		}
		if length == 0 || length == len(rest) || !formatting[strings.ToLower(rest[:length])] || !strings.ContainsRune("\t\n\f\r />", rune(rest[length])) {
			continue // also an end tag
		}
		if rest[length] == '>' {
			// The parser keeps no more than three that are the same.
			name := strings.ToLower(rest[:length])
			if plain[name]++; plain[name] > 3 {
				continue
			}
		}
		open++
	}
	return open
}

var formatting = map[string]bool{
	"b": true, "big": true, "code": true, "em": true, "font": true, "i": true, "nobr": true, "s": true,
	"small": true, "strike": true, "strong": true, "tt": true, "u": true,
}

func restore(root *html.Node) {
	fix := func(s string) string { return strings.ReplaceAll(s, renamed, "") }
	root.Data = fix(root.Data)
	for n := range root.Descendants() {
		n.Data = fix(n.Data)
		if n.Type == html.ElementNode {
			n.DataAtom = atom.Lookup([]byte(n.Data))
		}
		for i := range n.Attr {
			n.Attr[i].Key, n.Attr[i].Val = fix(n.Attr[i].Key), fix(n.Attr[i].Val)
		}
	}
}

// limit refuses a page that would take too much work, and makes the spans of its tables small.
func limit(root *html.Node, base *url.URL) error {
	var nodes, work int
	addresses := prefixes(base)
	var tables []*html.Node
	var walk func(n *html.Node, depth int) bool
	walk = func(n *html.Node, depth int) bool {
		nodes++
		work += depth * 16
		if n.Type == html.TextNode {
			work += depth * len(n.Data)
		}
		addresses.add(n)
		switch n.DataAtom {
		case atom.Table:
			tables = append(tables, n)
		case atom.Tr, atom.Td, atom.Th:
			// Inside math, where they mean nothing, these can be nested. The Markdown library does not
			// know that.
			if n.Namespace != "" {
				n.Data, n.DataAtom = "span", atom.Span
			}
		}
		if nodes > maxNodes || work > maxWork || depth > maxDepth && n.Type == html.ElementNode {
			return false
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if !walk(c, depth+1) {
				return false
			}
		}
		return true
	}
	if !walk(root, 0) || addresses.total > maxAddresses {
		return errTooMuch
	}
	var padding, shifts int
	for _, t := range tables {
		p, s := layOut(t)
		padding, shifts = padding+p, shifts+s
		if padding > maxPadding || shifts > maxShifts {
			return errTooMuch
		}
	}
	return nil
}

// repeated counts how much of the page's own address gets into those on the page.
type repeated struct {
	origin, folder, page, whole int // the lengths of its parts, each with those before it
	places                      map[string]bool
	total                       int
}

func prefixes(base *url.URL) *repeated {
	r := &repeated{origin: len(base.Scheme) + len("://") + len(base.Host), whole: len(base.String()), places: map[string]bool{}}
	path := base.EscapedPath()
	r.page = r.origin + len(path)
	r.folder = r.origin + strings.LastIndexByte(path, '/') + 1
	return r
}

func (r *repeated) add(n *html.Node) {
	switch n.DataAtom {
	case atom.A, atom.Area, atom.Link:
		r.addAddress(attribute(n, "href"))
	case atom.Img:
		r.addAddress(imageSource(goquery.NewDocumentFromNode(n).Selection))
	case atom.Audio, atom.Video, atom.Source, atom.Iframe, atom.Embed:
		r.addAddress(attribute(n, "src"))
	case atom.Form:
		if action := attribute(n, "action"); strings.TrimSpace(action) != "" {
			r.addAddress(action)
		} else {
			r.total += r.whole
		}
	}
}

var withScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

func (r *repeated) addAddress(ref string) {
	ref = strings.TrimSpace(ref)
	switch {
	case ref == "", strings.HasPrefix(ref, "//"), withScheme.MatchString(ref):
	case ref[0] == '#':
		// The same place is listed once.
		if !r.places[ref] {
			r.places[ref] = true
			r.total += r.whole
		}
	case ref[0] == '/':
		r.total += r.origin
	case ref[0] == '?':
		r.total += r.page
	default:
		r.total += r.folder
	}
}

// layOut caps the spans of a table. It returns how many empty cells the table needs to become a
// grid, as in Markdown, and how many cells have to move to make place for the spans.
func layOut(table *html.Node) (padding, shifts int) {
	type row struct {
		cells int // its own
		added int // by spans, also those of the rows above
		reach int // the column where the last span ends
	}
	var rows []row
	at := func(i int) *row {
		for len(rows) <= i {
			rows = append(rows, row{})
		}
		return &rows[i]
	}
	y := -1
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch c.DataAtom {
			case atom.Table: // has a turn of its own
			case atom.Tr:
				y++
				at(y)
				walk(c)
			case atom.Td, atom.Th:
				if y < 0 {
					continue
				}
				x := at(y).cells
				rows[y].cells++
				columns, down := capSpan(c, "colspan"), capSpan(c, "rowspan")
				rows[y].added += columns - 1
				rows[y].reach = max(rows[y].reach, x+columns)
				for i := 1; i < down; i++ {
					below := at(y + i)
					below.added += columns
					below.reach = max(below.reach, x+columns)
				}
			default:
				walk(c)
			}
		}
	}
	walk(table)
	widest := 0
	for _, r := range rows {
		width := max(r.cells, r.reach) + r.added
		widest = max(widest, width)
		shifts += r.added * width
	}
	for _, r := range rows {
		padding += widest - r.cells
	}
	return padding, shifts
}

func capSpan(cell *html.Node, name string) int {
	for i, a := range cell.Attr {
		if a.Key != name {
			continue
		}
		span, err := strconv.Atoi(strings.TrimSpace(a.Val))
		if span > maxSpan || errors.Is(err, strconv.ErrRange) && span > 0 {
			cell.Attr[i].Val, span = strconv.Itoa(maxSpan), maxSpan
		}
		return max(span, 1)
	}
	return 1
}
