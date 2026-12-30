package htmlpage

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	maxReading  = 300_000
	maxElements = 50_000
	maxAmounts  = 200
	// nearby is how far before and after an amount its sentence may go.
	nearby = 300
	// closeBy is how much text before an amount can say what it is.
	closeBy = 40
)

// Reading is the text of a page as a person reads it, line by line, without menus, page headers and footers, struck out
// prices and what the HTML hides. It says where in the text each element is.
type Reading struct {
	Text string
	// Complete is false when the page was longer than 300,000 characters or 50,000 elements.
	Complete bool
	Headings []Place

	pieces []piece
	spans  []Place
	index  map[*html.Node]int
}

// Place is where an element starts and ends in a text.
type Place struct {
	Node       *html.Node
	Start, End int
}

type piece struct {
	start  int
	parent *html.Node
}

// Find returns where an element is, and whether it is in the text.
func (r *Reading) Find(n *html.Node) (Place, bool) {
	if r.index == nil {
		r.index = make(map[*html.Node]int, len(r.spans))
		for i, s := range r.spans {
			r.index[s.Node] = i
		}
	}
	i, ok := r.index[n]
	if !ok {
		return Place{}, false
	}
	return r.spans[i], true
}

// at is the element whose text holds an offset.
func (r *Reading) at(offset int) *html.Node {
	if len(r.pieces) == 0 {
		return nil
	}
	i := sort.Search(len(r.pieces), func(i int) bool { return r.pieces[i].start > offset })
	return r.pieces[max(0, i-1)].parent
}

const (
	breaks  = 1 << iota // starts a line
	block               // can be what a price belongs to
	skipped             // is not read
	section             // its header and footer are not those of the page
)

var kinds = func() map[atom.Atom]int {
	out := map[atom.Atom]int{}
	for kind, names := range map[int]string{
		breaks: "p div section article header footer main aside nav h1 h2 h3 h4 h5 h6 li ul ol dl dt dd blockquote br hr pre tr " +
			"td th table thead tbody tfoot figure figcaption form fieldset details summary caption",
		block:   "p li td th dd dt h1 h2 h3 h4 h5 h6 figcaption blockquote caption summary div section article",
		skipped: "s del strike script style noscript template select option textarea svg head nav",
		section: "main article section aside",
	} {
		for name := range strings.FieldsSeq(names) {
			out[atom.Lookup([]byte(name))] |= kind
		}
	}
	return out
}()

// Reading works it out once.
func (p *Page) Reading() *Reading {
	if p.read != nil {
		return p.read
	}
	r := &Reading{Complete: true}
	p.read = r
	if p.body == nil {
		return r
	}
	text := make([]byte, 0, min(len(p.source)/4, 1<<20))
	units, elements := 0, 0 // units is the length in JavaScript
	space := func(gap byte) {
		if len(text) == 0 {
			return
		}
		switch last := text[len(text)-1]; {
		case gap == '\n' && last == ' ':
			text[len(text)-1] = '\n'
		case last != ' ' && last != '\n':
			text = append(text, gap)
			units++
		}
	}
	var walk func(n *html.Node, inSection bool) bool
	walk = func(n *html.Node, inSection bool) bool {
		if n.Type == html.TextNode {
			from := len(text)
			text = appendLine(text, n.Data)
			if len(text) == from {
				return true
			}
			length := utf16Length(string(text[from:]))
			if units+length > maxReading {
				text, r.Complete = text[:from], false
				return false
			}
			units += length
			r.pieces = append(r.pieces, piece{from, n.Parent})
			return true
		}
		if n.Type != html.ElementNode {
			return true
		}
		if elements++; elements > maxElements {
			r.Complete = false
			return false
		}
		kind := kinds[n.DataAtom]
		if n.DataAtom == atom.Svg || n.DataAtom == atom.Img {
			space(' ')
		}
		if kind&skipped != 0 || !inSection && (n.DataAtom == atom.Header || n.DataAtom == atom.Footer) || unread(n) {
			return true
		}
		if kind&breaks != 0 {
			space('\n')
		}
		from := len(text)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if !walk(c, inSection || kind&section != 0) {
				return false
			}
		}
		if kind&breaks != 0 {
			space('\n')
		}
		place := Place{n, from, len(text)}
		r.spans = append(r.spans, place)
		if len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6' {
			r.Headings = append(r.Headings, place)
		}
		return true
	}
	walk(p.body, false)
	r.Text = string(text)
	return r
}

func unread(n *html.Node) bool {
	for _, a := range n.Attr {
		switch a.Key {
		case "hidden":
			return true
		case "aria-hidden":
			if a.Val == "true" {
				return true
			}
		case "role":
			if a.Val == "navigation" || a.Val == "contentinfo" || a.Val == "banner" {
				return true
			}
		case "style":
			if (mentions(a.Val, "none") || mentions(a.Val, "hidden")) && hiding.MatchString(a.Val) {
				return true
			}
		}
	}
	return false
}

// mentions reports whether a text holds a word, in any case.
func mentions(s, word string) bool {
	for i := 0; i+len(word) <= len(s); i++ {
		if s[i]|0x20 == word[0] && strings.EqualFold(s[i:i+len(word)], word) {
			return true
		}
	}
	return false
}

// white is \s of JavaScript inside a character class.
const white = `\t-\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var hiding = regexp.MustCompile(`(?i)display[` + white + `]*:[` + white + `]*none|visibility[` + white + `]*:[` + white + `]*hidden`)

// appendLine adds a text with every run of white space as one space, and none after another.
func appendLine(text []byte, s string) []byte {
	after := len(text) == 0 || text[len(text)-1] == ' ' || text[len(text)-1] == '\n'
	for i := 0; i < len(s); {
		if n := spaceAt(s, i); n > 0 {
			if !after {
				text = append(text, ' ')
				after = true
			}
			i += n
			continue
		}
		start := i
		for i++; i < len(s) && spaceAt(s, i) == 0; i++ {
		}
		text = append(text, s[start:i]...)
		after = false
	}
	return text
}

func utf16Length(s string) int {
	n := 0
	for i := range len(s) {
		if c := s[i]; c < 0x80 || c >= 0xc0 {
			n++
			if c >= 0xf0 {
				n++
			}
		}
	}
	return n
}

// back is the offset n characters of JavaScript before at, and ahead the one after it. They do not cut a character.
func back(s string, at, n int) int {
	for at > 0 && n > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:at])
		if n--; r > 0xffff {
			if n--; n < 0 {
				break
			}
		}
		at -= size
	}
	return at
}

func ahead(s string, at, n int) int {
	for at < len(s) && n > 0 {
		r, size := utf8.DecodeRuneInString(s[at:])
		if n--; r > 0xffff {
			if n--; n < 0 {
				break
			}
		}
		at += size
	}
	return at
}

// Kinds of a price.
const (
	Exact = "exact"
	From  = "from"
	Range = "range"
)

// Price is an amount of money that something costs.
type Price struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency" jsonschema:"Three letters. A dollar sign alone is USD, although other countries have dollars too"`
	Kind     string  `json:"kind" jsonschema:"exact, from for the lowest price, or range for one end of a range"`
	Sentence string  `json:"sentence" jsonschema:"The sentence or line that says it"`

	// Written is the amount as the page writes it, and Start is where it is in the Reading.
	Written string `json:"-"`
	Start   int    `json:"-"`
	// Before is the part of the sentence before it, since the last amount or a word like "but". Head is all of it,
	// and Tail is what comes after the amount.
	Before, Head, Tail string `json:"-"`
	// Block is the paragraph, table cell or box around it.
	Block *html.Node `json:"-"`
}

// Prices lists the prices in the Reading. Amounts that the text calls something else, such as a discount, a fee, a
// deposit or a price from before, are left out. This is a guess from English words near them. The bool is false if the
// page has more text or more amounts than we look at.
func (p *Page) Prices() ([]Price, bool) {
	r := p.Reading()
	prices := []Price{}
	previous, amounts := 0, 0
	for at := 0; ; {
		m, ok := nextMoney(r.Text, at)
		if !ok {
			return prices, r.Complete
		}
		at = m.end
		if amounts++; amounts > maxAmounts {
			return prices, false
		}
		parent := r.at(m.end - 1)
		if parent == nil || m.amount <= 0 {
			continue
		}
		price := Price{Amount: m.amount, Currency: m.currency, Start: m.start, Written: r.Text[m.start:m.end], Block: blockOf(parent)}
		span, ok := r.Find(price.Block)
		if !ok {
			span.End = len(r.Text)
		}
		from := min(max(back(r.Text, m.start, nearby), span.Start), m.start)
		to := max(min(ahead(r.Text, m.end, nearby), span.End), m.end)
		from += sentenceStart(r.Text[from:m.start])
		price.Head, price.Tail = r.Text[from:m.start], sentenceEnd(r.Text[m.end:to])
		price.Before = price.Head[min(max(0, previous-from), len(price.Head)):]
		if cuts := clause.FindAllStringIndex(price.Before, -1); cuts != nil {
			price.Before = price.Before[cuts[len(cuts)-1][1]:]
		}
		previous = m.end
		short := price.Before[back(price.Before, len(price.Before), closeBy):]
		if otherBefore.MatchString(short) || otherAfter.MatchString(price.Tail) {
			continue
		}
		price.Sentence = Squash(price.Head + price.Written + price.Tail)
		switch {
		case rangeBefore.MatchString(price.Head) || rangeAfter.MatchString(price.Tail):
			price.Kind = Range
		case fromBefore.MatchString(short) || fromAfter.MatchString(price.Tail) && !plusTax.MatchString(price.Tail):
			price.Kind = From
		default:
			price.Kind = Exact
		}
		prices = append(prices, price)
	}
}

func blockOf(n *html.Node) *html.Node {
	for c := n; c != nil && c.Type == html.ElementNode; c = c.Parent {
		if kinds[c.DataAtom]&block != 0 {
			return c
		}
	}
	return n
}

// sentenceStart is where the last sentence of before starts.
func sentenceStart(before string) int {
	for i := len(before); i > 0; {
		r, size := utf8.DecodeLastRuneInString(before[:i])
		switch r {
		case '·', '•', '|', '\n':
			return i
		case '.', '!', '?':
			if i < len(before) && spaceAt(before, i) > 0 {
				return i
			}
		}
		i -= size
	}
	return 0
}

func sentenceEnd(after string) string {
	for i, r := range after {
		switch r {
		case '·', '•', '|', '\n':
			return after[:i]
		case '.', '!', '?':
			if i+1 == len(after) || spaceAt(after, i+1) > 0 {
				return after[:i]
			}
		}
	}
	return after
}

const symbols = `US\$|CA\$|C\$|AU\$|A\$|NZ\$|S\$|HK\$|\$|£|€|₹|¥`

var currencies = []string{"USD", "GBP", "EUR", "CAD", "AUD", "NZD", "SGD", "HKD", "INR", "AED", "SAR", "QAR", "CHF", "JPY", "ZAR"}

const nearly = `(?:just |only |about |around |approx\.? |approximately )?$`

var (
	clause      = regexp.MustCompile(`(?i),\s*(?:while|but|whereas|compared(?: with| to)?|versus|vs\.?)\s`)
	otherBefore = regexp.MustCompile(`(?i)\b(?:was|were|published(?: [\w-]+)?(?: fares?| prices?)?|retail(?: fares?| prices?)?|regular(?:ly)?(?: price)?|` +
		`normal(?:ly)?(?: price)?|usual(?:ly)?|averages?|averaged|avg\.?|list price|rrp|msrp|compared? (?:at|to|with)|up to|under|below|over|above|` +
		`less than|more than|worth|off|(?:save|saving|savings|deposit|tax(?:es)?|fees?|surcharge|value|credit|refund|bonus|cashback|discount|` +
		`(?:monthly |weekly )?payments?|instal(?:l)?ments?)(?: of)?)[\s:]*` + nearly)
	otherAfter = regexp.MustCompile(`(?i)^\s*(?:off\b|less\b|discount|saving|in savings|deposit|fees?\b|tax|surcharge|credit|cashback|bonus|refund|` +
		`per month|a month|monthly|/\s?mo(?:nth)?\b|(?-i:[kKmMbB])\b)`)
	fromBefore = regexp.MustCompile(`(?i)\b(?:from|starting(?: at| from)?|starts? (?:at|from|around)|start around|as low as|lowest(?: fare| price)?|` +
		`min(?:imum)?)[\s:]*` + nearly)
	fromAfter   = regexp.MustCompile(`(?i)^\s*(?:\+|and up\b|or more\b|onwards?\b|upwards?\b)`)
	plusTax     = regexp.MustCompile(`(?i)^\s*\+\s*(?:all\s+)?(?:tax|fee)`)
	rangeBefore = regexp.MustCompile(`\d\s*(?:-|–|\x{2014}|to)\s*$`)
	rangeAfter  = regexp.MustCompile(`^\s*(?:-|–|\x{2014}|to)\s*(?:` + symbols + `|` + strings.Join(currencies, "|") + `)?\s?\d`)
)

type money struct {
	start, end int
	amount     float64
	currency   string
}

// nextMoney finds the next amount with a currency, from an offset on.
func nextMoney(s string, from int) (money, bool) {
	for i := from; i < len(s); i++ {
		switch c := s[i]; {
		case c == '$', c == 0xc2, c == 0xe2, c >= '0' && c <= '9', c >= 'A' && c <= 'Z':
			if m, ok := moneyAt(s, i); ok {
				return m, true
			}
		}
	}
	return money{}, false
}

func moneyAt(s string, i int) (money, bool) {
	if s[i] >= '0' && s[i] <= '9' {
		if joined(s, i) {
			return money{}, false
		}
		for _, end := range numberEnds(s, i) {
			for _, gap := range []int{1, 0} {
				at := end
				if gap == 1 {
					if at >= len(s) || s[at] != ' ' {
						continue
					}
					at++
				}
				code := codeAt(s, at)
				if code == "" {
					continue
				}
				if r, _ := utf8.DecodeRuneInString(s[at+3:]); at+3 < len(s) && unicode.IsLetter(r) || moreDigits(s, at+3) {
					continue
				}
				return money{i, at + 3, amount(s[i:end]), code}, true
			}
		}
		return money{}, false
	}
	currency, at := symbolAt(s, i)
	if currency == "" {
		if currency = codeAt(s, i); currency == "" {
			return money{}, false
		}
		at = i + 3
	}
	if joined(s, i) {
		return money{}, false
	}
	if at < len(s) && s[at] == ' ' {
		at++
	}
	for _, end := range numberEnds(s, at) {
		if !moreDigits(s, end) {
			return money{i, end, amount(s[at:end]), currency}, true
		}
	}
	return money{}, false
}

// joined reports whether what starts at i goes on from a word or a number before it.
func joined(s string, i int) bool {
	if i == 0 {
		return false
	}
	r, size := utf8.DecodeLastRuneInString(s[:i])
	if unicode.IsLetter(r) || unicode.IsNumber(r) {
		return true
	}
	if i > size && (r == '.' || r == ',' || r == 0xa0 || r == 0x202f) {
		before, _ := utf8.DecodeLastRuneInString(s[:i-size])
		return unicode.IsNumber(before)
	}
	return false
}

func moreDigits(s string, i int) bool {
	if i < len(s) && (s[i] == '.' || s[i] == ',') {
		i++
	}
	return isDigit(s, i)
}

func isDigit(s string, i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }

func codeAt(s string, i int) string {
	if i+3 > len(s) {
		return ""
	}
	for _, code := range currencies {
		if s[i:i+3] == code {
			return code
		}
	}
	return ""
}

func symbolAt(s string, i int) (currency string, end int) {
	for _, symbol := range [...][2]string{
		{"$", "USD"}, {"£", "GBP"}, {"€", "EUR"}, {"₹", "INR"}, {"¥", "JPY"}, {"US$", "USD"}, {"CA$", "CAD"}, {"C$", "CAD"},
		{"AU$", "AUD"}, {"A$", "AUD"}, {"NZ$", "NZD"}, {"S$", "SGD"}, {"HK$", "HKD"},
	} {
		if strings.HasPrefix(s[i:], symbol[0]) {
			return symbol[1], i + len(symbol[0])
		}
	}
	return "", i
}

// numberEnds lists where a number that starts at i can end, the likeliest first: 1,299.50 before 1,299 and 1.
func numberEnds(s string, i int) []int {
	if !isDigit(s, i) {
		return nil
	}
	digits := 1
	for isDigit(s, i+digits) {
		digits++
	}
	var ends []int
	add := func(end int) {
		if end < len(s) && s[end] == '.' && isDigit(s, end+1) {
			if isDigit(s, end+2) {
				ends = append(ends, end+3)
			}
			ends = append(ends, end+2)
		}
		ends = append(ends, end)
	}
	for lead := min(digits, 3); lead > 0; lead-- {
		var groups []int
		for at := i + lead; at < len(s); {
			size := 0
			switch {
			case s[at] == ',':
				size = 1
			case strings.HasPrefix(s[at:], "\u00a0"):
				size = 2
			case strings.HasPrefix(s[at:], "\u202f"):
				size = 3
			}
			if size == 0 || !isDigit(s, at+size) || !isDigit(s, at+size+1) || !isDigit(s, at+size+2) {
				break
			}
			at += size + 3
			groups = append(groups, at)
		}
		for g := len(groups) - 1; g >= 0; g-- {
			add(groups[g])
		}
	}
	for n := digits; n > 0; n-- {
		add(i + n)
	}
	return ends
}

func amount(s string) float64 {
	n, _ := strconv.ParseFloat(strings.NewReplacer(",", "", "\u00a0", "", "\u202f", "").Replace(s), 64)
	return n
}
