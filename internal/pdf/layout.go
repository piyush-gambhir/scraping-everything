package pdf

import (
	"cmp"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A PDF says where each character stands, and nothing about lines, tables or headings. PDFium puts the
// characters in reading order and says where a line ends. What follows puts back together what a visitor
// sees together: the cells of a row, and a price that was drawn apart from its product.

// box is a place on a page, in points from the lower left corner.
type box struct{ left, top, right, bottom float64 }

func (b box) with(o box) box {
	return box{min(b.left, o.left), max(b.top, o.top), max(b.right, o.right), min(b.bottom, o.bottom)}
}

// beside reports whether two boxes stand at the same height.
func (b box) beside(o box) bool {
	return min(b.top, o.top)-max(b.bottom, o.bottom) > min(b.top-b.bottom, o.top-o.bottom)/2
}

// over reports whether two boxes share a part of the width.
func (b box) over(o box) bool { return min(b.right, o.right) > max(b.left, o.left) }

// divided is PDFium's mark for the hyphen of a word that goes on in the next line.
const divided = '\x02'

type char struct {
	r rune
	box
	size float64
}

// cell is a run of text without a wide gap.
type cell struct {
	text string
	box
	size float64
}

// line is what stands at one height, in reading order.
type line struct {
	cells []cell
	box
}

func (l line) text() string {
	var parts []string
	for _, c := range l.cells {
		parts = append(parts, c.text)
	}
	return strings.Join(parts, " ")
}

func (l line) size() float64 { return l.cells[0].size }

// layout puts the characters of a page into lines.
func layout(chars []char) []line {
	var lines []line
	add := func(c cell) {
		if len(lines) > 0 {
			if last := &lines[len(lines)-1]; last.beside(c.box) && !last.over(c.box) {
				last.cells, last.box = append(last.cells, c), last.with(c.box)
				return
			}
		}
		lines = append(lines, line{[]cell{c}, c.box})
	}
	start := 0
	flush := func(end int) {
		if c, ok := join(chars[start:end]); ok {
			add(c)
		}
	}
	last := -1 // the character before, without spaces
	for i, c := range chars {
		if c.r == '\n' || c.r == '\r' {
			flush(i)
			start, last = i+1, -1
			continue
		}
		if isSpace(c.r) {
			continue
		}
		if c.r == divided {
			flush(i + 1)
			start, last = i+1, -1
			continue
		}
		if last >= 0 && c.left-chars[last].right > 1.5*max(c.size, chars[last].size) {
			flush(i)
			start = i
		}
		last = i
	}
	flush(len(chars))
	lines = pairValues(lines)
	side := 1.0
	if fromRight(chars) {
		side = -1
	}
	for _, l := range lines {
		slices.SortStableFunc(l.cells, func(a, b cell) int { return cmp.Compare(side*a.left, side*b.left) })
	}
	return lines
}

// fromRight reports whether most letters are Arabic or Hebrew.
func fromRight(chars []char) bool {
	n := 0
	for _, c := range chars {
		if unicode.In(c.r, unicode.Arabic, unicode.Hebrew) {
			n++
		} else if unicode.IsLetter(c.r) {
			n--
		}
	}
	return n > 0
}

var leaders = regexp.MustCompile(`(\. ?){4,}|(_ ?){4,}|…{2,}`)

// join makes one text of characters.
func join(chars []char) (cell, bool) {
	chars = spread(chars)
	var out cell
	var b strings.Builder
	for _, c := range chars {
		switch {
		case isSpace(c.r):
			b.WriteByte(' ')
			continue
		case unicode.IsControl(c.r) && c.r != divided:
			c.r = utf8.RuneError // the file does not say what it is, and a gap would go unnoticed
		}
		b.WriteRune(c.r)
		if out.size == 0 {
			out.box, out.size = c.box, c.size
		} else {
			out.box = out.with(c.box)
		}
	}
	out.text = strings.Join(strings.Fields(leaders.ReplaceAllString(b.String(), " ... ")), " ")
	return out, out.text != ""
}

// spread takes the spaces out of a text that is set with wide gaps, as in "€ 5 5". Where the gap is wider
// than the others, there is a real one.
func spread(chars []char) []char {
	var letters []char
	var gaps []float64
	spaces := 0
	word, money := false, false
	for i, c := range chars {
		if isSpace(c.r) {
			continue
		}
		word, money = word || unicode.IsLetter(c.r), money || unicode.Is(unicode.Sc, c.r)
		if len(letters) > 0 {
			gaps = append(gaps, c.left-letters[len(letters)-1].right)
			if isSpace(chars[i-1].r) {
				spaces++
			}
		}
		letters = append(letters, c)
	}
	// A row of single numbers or sizes looks the same, and has to stay apart.
	if spaces*10 < len(gaps)*9 || len(gaps) < 2 || !money && (!word || len(gaps) < 5) {
		return chars
	}
	sorted := slices.Sorted(slices.Values(gaps))
	usual := sorted[len(sorted)/3]
	out := []char{letters[0]}
	for i, gap := range gaps {
		if gap > 1.7*usual {
			out = append(out, char{r: ' '})
		}
		out = append(out, letters[i+1])
	}
	return out
}

var price = regexp.MustCompile(`\p{Sc}`)

// value is a price on its own.
var value = regexp.MustCompile(`^[^\pL]*(\p{Sc} ?\d|\d ?\p{Sc}|\d[.,]\d\d\b)[^\pL]*$`)

// pairValues moves each price that stands alone to the text on its left, at the same height. Programs that
// make menus and price lists often draw all products first and then all prices.
func pairValues(lines []line) []line {
	alone := func(l line) bool {
		return len(l.cells) == 1 && utf8.RuneCountInString(l.cells[0].text) <= 20 && value.MatchString(l.cells[0].text)
	}
	var values []int
	for i, l := range lines {
		if alone(l) {
			values = append(values, i)
		}
	}
	if len(values) == 0 || len(values) == len(lines) || len(lines) > 5000 {
		return lines
	}
	// From left to right, so that a second price finds the first.
	slices.SortStableFunc(values, func(a, b int) int { return cmp.Compare(lines[a].left, lines[b].left) })
	moved := map[int]bool{}
	for _, v := range values {
		best := -1
		for i, l := range lines {
			if i == v || moved[i] || l.right > lines[v].left || !l.beside(lines[v].box) {
				continue
			}
			if best < 0 || l.right > lines[best].right {
				best = i
			}
		}
		if best >= 0 {
			lines[best].cells = append(lines[best].cells, lines[v].cells...)
			lines[best].box = lines[best].with(lines[v].box)
			moved[v] = true
		}
	}
	var out []line
	for i, l := range lines {
		if !moved[i] {
			out = append(out, l)
		}
	}
	return out
}

// write makes HTML of the pages, with a rule between them.
func write(title, author string, pages [][]line) string {
	usual, levels := sizes(pages)
	var b strings.Builder
	b.WriteString("<!doctype html><title>" + html.EscapeString(title) + `</title><meta name="author" content="` + html.EscapeString(author) + `"><body>`)
	for i, lines := range pages {
		if i > 0 {
			b.WriteString("<hr>")
		}
		for len(lines) > 0 {
			n := 0
			if level := levels[lines[0].size()]; level != "" && heading(lines[0], usual) {
				for n = 1; n < len(lines) && lines[n].size() == lines[0].size() && follows(lines[n-1], lines[n]) && heading(lines[n], usual); n++ {
				}
			}
			if text := words(lines[:n]); n > 0 && len(text) <= maxHeading && !strings.HasSuffix(text, ".") {
				level := levels[lines[0].size()]
				b.WriteString("<" + level + ">" + html.EscapeString(text) + "</" + level + ">")
			} else if n = table(&b, lines); n == 0 {
				for n = 1; n < len(lines) && follows(lines[n-1], lines[n]) && lines[n].size() == lines[0].size(); n++ {
					if len(columns(lines[n:min(n+2, len(lines))])) > 1 {
						break
					}
				}
				b.WriteString("<p>")
				paragraph(&b, lines[:n])
				b.WriteString("</p>")
			}
			lines = lines[n:]
		}
	}
	return b.String()
}

// sizes finds the size of most text, and the heading level for each larger size.
func sizes(pages [][]line) (usual float64, levels map[float64]string) {
	count := map[float64]int{}
	for _, lines := range pages {
		for _, l := range lines {
			for _, c := range l.cells {
				count[c.size] += len(c.text)
			}
		}
	}
	for size, n := range count {
		if n > count[usual] || n == count[usual] && size < usual {
			usual = size
		}
	}
	var larger []float64
	for _, lines := range pages {
		for _, l := range lines {
			if heading(l, usual) && !slices.Contains(larger, l.size()) {
				larger = append(larger, l.size())
			}
		}
	}
	slices.Sort(larger)
	slices.Reverse(larger)
	levels = map[float64]string{}
	for i, size := range larger {
		levels[size] = []string{"h1", "h2", "h3"}[min(i, 2)]
	}
	return usual, levels
}

// maxHeading is the longest heading in bytes. Larger type that goes on is a text for the eye.
const maxHeading = 200

func heading(l line, usual float64) bool {
	return len(l.cells) == 1 && l.size() > 1.15*usual && len(l.cells[0].text) <= maxHeading &&
		letters.MatchString(l.cells[0].text)
}

var letters = regexp.MustCompile(`\pL.*\pL`)

// follows reports whether b is the next line of the same block.
func follows(a, b line) bool {
	gap := a.bottom - b.top
	return a.over(b.box) && gap > -b.size()/2 && gap < 0.9*max(a.size(), b.size())
}

func words(lines []line) string {
	var parts []string
	for _, l := range lines {
		parts = append(parts, l.text())
	}
	return whole(strings.Join(parts, " "))
}

// whole puts divided words together, and writes the hyphen where there was no word to divide.
func whole(text string) string {
	return strings.ReplaceAll(halves.ReplaceAllString(text, "$1$2"), string(divided), "-")
}

var halves = regexp.MustCompile(`(\pL)\x02 ?(\p{Ll})`)

// columns takes the rows of one table from the start of lines. Each row has a text for every column.
func columns(lines []line) (rows [][]string) {
	if len(lines[0].cells) < 2 {
		return nil
	}
	var cols []box
	for _, c := range lines[0].cells {
		cols = append(cols, c.box)
	}
	for n, l := range lines {
		if n > 0 && (len(l.cells) < 2 || l.top > lines[n-1].top) {
			break
		}
		row, next, last := make([]string, len(cols)), slices.Clone(cols), -1
		for i, c := range l.cells {
			if n > 0 {
				i = place(cols, c.box)
			}
			if i <= last {
				return rows
			}
			row[i], next[i], last = c.text, next[i].with(c.box), i
		}
		rows, cols = append(rows, row), next
	}
	return rows
}

// place finds the only column that a cell stands under, or returns -1.
func place(cols []box, c box) int {
	found := -1
	for i, col := range cols {
		if col.over(c) {
			if found >= 0 {
				return -1
			}
			found = i
		}
	}
	return found
}

// table writes the first lines as a table, if they are one, and returns how many.
func table(b *strings.Builder, lines []line) int {
	rows := columns(lines)
	if len(rows) < 2 {
		return 0
	}
	b.WriteString("<table>")
	for _, row := range rows {
		for i, text := range row {
			row[i] = html.EscapeString(whole(text))
		}
		b.WriteString("<tr><td>" + strings.Join(row, "</td><td>") + "</td></tr>")
	}
	b.WriteString("</table>")
	return len(rows)
}

// paragraph writes lines. A line that ended because the next word did not fit goes on.
func paragraph(b *strings.Builder, lines []line) {
	right := 0.0
	for _, l := range lines {
		right = max(right, l.right)
	}
	var text strings.Builder
	for i, l := range lines {
		text.WriteString(l.text())
		if i+1 == len(lines) {
			break
		}
		this, next := l.text(), lines[i+1].text()
		end, _ := utf8.DecodeLastRuneInString(this)
		length := utf8.RuneCountInString(this)
		wide := end >= 0x2e80 // Chinese and Japanese have no spaces, and wider signs
		first, _, _ := strings.Cut(next, " ")
		if wide {
			first = "字"
		}
		full := l.right+(l.right-l.left)/float64(length)*float64(utf8.RuneCountInString(first)) > right
		switch {
		case end == divided:
		case !full || len(l.cells) > 1:
			text.WriteByte('\n')
		case wide && length >= 20:
		case length >= 45 && !unicode.IsDigit(end) && !price.MatchString(this):
			text.WriteByte(' ')
		default:
			text.WriteByte('\n')
		}
	}
	b.WriteString(strings.ReplaceAll(html.EscapeString(whole(text.String())), "\n", "<br>"))
}
