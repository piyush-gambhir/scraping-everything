package page

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Content is the cleaned body of a page.
type Content struct {
	root *html.Node
	// Warnings say what may be wrong with it.
	Warnings []Warning
}

// Warning says that the content may not be what the caller expects.
type Warning struct {
	Code    string `json:"code" jsonschema:"What to act on"`
	Message string `json:"message" jsonschema:"The same in words"`
	Count   int    `json:"count,omitempty" jsonschema:"How often, if that can be counted"`
}

const (
	// MainContentFallback warns that the page does not show which part of it is the main one.
	MainContentFallback = "main_content_fallback"
	// HiddenTextRemoved warns that the page holds text that visitors do not see.
	HiddenTextRemoved = "hidden_text_removed"
	// HiddenTextUnchecked warns that the browser could not work out what visitors do not see.
	HiddenTextUnchecked = "hidden_text_unchecked"
	// PageUnfinished warns that the page was still loading when it was taken.
	PageUnfinished = "page_unfinished"
	// MayNeedBrowser warns that no browser has opened the page, and that something in its HTML says that visitors may see more.
	MayNeedBrowser = "may_need_browser"
	// FramesLeftOut warns that frames of other sites are missing, because we may not read them.
	FramesLeftOut = "frames_left_out"
	// PagesWithoutText warns that pages of a PDF are only pictures.
	PagesWithoutText = "pages_without_text"
)

// Content cleans the page. It leaves out what visitors do not see. With mainOnly it also leaves out
// menus, footers and cookie notices, and keeps the part of the page that the rest is wrapped around.
func (p *Page) Content(mainOnly bool) *Content {
	doc, body, hidden := p.seen()
	content := &Content{}
	if hidden > 0 {
		content.Warnings = append(content.Warnings, Warning{HiddenTextRemoved, "the page holds text that visitors do not see, which was left out", hidden})
	}
	if mainOnly {
		removeBoilerplate(body)
		left, whole := size(body), false
		if left < 50 {
			// What was taken out may be all that there is to read.
			_, full, _ := p.seen()
			if whole = size(full) > left; whole {
				body = full
			}
		}
		if !whole {
			var found bool
			if body, found = p.pickMain(doc, body, left); !found {
				content.Warnings = append(content.Warnings, Warning{MainContentFallback, "the main part of the page is not clear, so this is all of it without menus, footers and notices", 0})
			}
		}
	}
	simplify(body)
	content.root = body.Get(0)
	return content
}

// seen returns a copy of the page with nothing in it but what a reader sees, its body, and how many parts with
// text were hidden.
func (p *Page) seen() (doc *goquery.Document, body *goquery.Selection, hidden int) {
	doc = goquery.CloneDocument(p.doc)
	doc.Find("script, style, noscript, template, svg, iframe, canvas, object, embed, link, meta, source, video, audio, progress, meter").Remove()
	doc.Find("input, select, textarea").ReplaceWithHtml(" ")
	p.resolve(doc)
	body = doc.Find("body")
	return doc, body, removeHidden(body)
}

// carriesContent matches addresses that hold a program or a document instead of naming one.
var carriesContent = regexp.MustCompile(`(?i)^(javascript|vbscript|data):`)

// resolve makes addresses absolute and drops the ones that lead nowhere.
func (p *Page) resolve(doc *goquery.Document) {
	doc.Find("a").Each(func(_ int, s *goquery.Selection) {
		href, ok := s.Attr("href")
		if !ok {
			return
		}
		abs := p.absolute(href)
		if strings.HasPrefix(strings.TrimSpace(href), "#") || abs == "" || carriesContent.MatchString(abs) {
			s.RemoveAttr("href")
			return
		}
		s.SetAttr("href", abs)
	})
	doc.Find("img").Each(func(_ int, s *goquery.Selection) {
		src := p.absolute(imageSource(s))
		if !strings.HasPrefix(src, "http") {
			s.Remove()
			return
		}
		s.SetAttr("src", src)
	})
}

var (
	notice = regexp.MustCompile(`(?i)(^|[-_ ])(cookie|cookies|cookiebar|cookieconsent|consent|gdpr|onetrust|didomi|usercentrics|cybotcookiebotdialog|osano|truste|skip-link|skiplink|skip-to-content|breadcrumb|breadcrumbs|share-buttons|social-share|newsletter-popup)([-_ ]|$)`)
	// consentTool is a notice of any length, because it lists every cookie. Its names are not used for
	// anything else.
	consentTool = regexp.MustCompile(`(?i)(cybotcookiebot|cookieconsent|cookieyes|onetrust|didomi|usercentrics|osano|truste|\bcky-)`)
	// noticeParts are in all that these two match. Nearly no name has one.
	noticeParts = []string{"cookie", "consent", "gdpr", "onetrust", "didomi", "usercentrics", "osano", "truste", "skip", "breadcrumb", "share", "newsletter", "cky-"}
)

// mayBeNotice is a quick look for the names that notice and consentTool find.
func mayBeNotice(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(noticeParts, func(part string) bool { return strings.Contains(name, part) })
}

func removeBoilerplate(body *goquery.Selection) {
	// A button in a heading is the question of an answer that folds out. One around a heading or a
	// paragraph is a card.
	body.Find("button").Filter("h1 *, h2 *, h3 *, h4 *, h5 *, h6 *, dt *, summary *, :has(h2, h3, h4, h5, h6, p)").Each(func(_ int, s *goquery.Selection) { unwrap(s.Get(0)) })
	body.Find("nav, dialog, button, [role=navigation], [role=search], [role=dialog], [role=alertdialog], [role=menu], [role=contentinfo], [aria-modal=true]").Remove()
	body.Find("footer, aside, [role=complementary]").Each(func(_ int, s *goquery.Selection) {
		// An article may have a footer or a side note of its own.
		if s.Closest("article, main, [role=main]").Length() == 0 || goquery.NodeName(s) == "aside" {
			s.Remove()
		}
	})
	body.Find("header, [role=banner]").Each(func(_ int, s *goquery.Selection) {
		if s.Closest("article, main, [role=main]").Length() == 0 && s.Find("h1").Length() == 0 {
			s.Remove()
		}
	})
	// Most names are on a page many times.
	known := map[string][2]bool{}
	look := func(name string) (tool, any bool) {
		is, ok := known[name]
		if !ok {
			if mayBeNotice(name) {
				is[0] = consentTool.MatchString(name)
				is[1] = is[0] || notice.MatchString(name)
			}
			known[name] = is
		}
		return is[0], is[1]
	}
	body.Find("[id], [class]").Each(func(_ int, s *goquery.Selection) {
		tool, any := look(s.AttrOr("id", ""))
		if toolClass, anyClass := look(s.AttrOr("class", "")); !any && !anyClass {
			return
		} else {
			tool = tool || toolClass
		}
		if s.Is("body, main, article") || s.Find("h1, main, article").Length() > 0 || !tool && size(s) > 3000 {
			return
		}
		s.Remove()
	})
}

// pickMain narrows the body to its main part. total is the size of the body. found is false if no part clearly is
// the main one, or if it would leave out too much of what there is to read.
func (p *Page) pickMain(doc *goquery.Document, body *goquery.Selection, total int) (main *goquery.Selection, found bool) {
	running := total - linked(body)
	if main := body.Find("main, [role=main]").First(); main.Length() > 0 && unlinked(main)*5 >= running {
		return main, true
	}
	if article := body.Find("article"); article.Length() == 1 && size(article)*2 >= total {
		return article, true
	}
	if total < 500 {
		return body, true // it has no parts
	}
	if !readability.CheckDocument(doc.Get(0)) {
		return body, false
	}
	result, err := readability.FromDocument(doc.Get(0), p.base)
	if err != nil || result.Node == nil {
		return body, false
	}
	picked := goquery.NewDocumentFromNode(result.Node).Selection
	// Readability is made for articles. If it drops much of the page or a large table, this is something else.
	if unlinked(picked)*2 < running || size(picked)*3 < total || (tableText(body)-tableText(picked))*5 > running {
		return body, false
	}
	if h1 := body.Find("h1").First(); h1.Length() > 0 && picked.Find("h1").Length() == 0 {
		result.Node.InsertBefore(cloneNode(h1), result.Node.FirstChild)
	}
	return picked, true
}

// unlinked counts the characters that are not in links. Menus and lists of other pages have few.
func unlinked(s *goquery.Selection) int { return size(s) - linked(s) }

// linked counts the characters that are in links.
func linked(s *goquery.Selection) (n int) {
	s.Find("a").Each(func(_ int, a *goquery.Selection) { n += size(a) })
	return n
}

// tableText counts the characters in data tables.
func tableText(s *goquery.Selection) int {
	return size(s.Find("table").FilterFunction(func(_ int, t *goquery.Selection) bool { return !isLayout(t) }))
}

func cloneNode(s *goquery.Selection) *html.Node { return s.Clone().Get(0) }

// size counts the characters a reader would see.
func size(s *goquery.Selection) int {
	var w textWriter
	w.all(s)
	return tidyLength(w.String())
}

var keptAttributes = []string{"href", "src", "alt", "title", "colspan", "rowspan", "datetime", "lang", "dir", "start", "cite"}

// simplify drops attributes, comments and empty elements.
func simplify(root *goquery.Selection) {
	root.Find("h1 a, h2 a, h3 a, h4 a, h5 a, h6 a").Each(func(_ int, s *goquery.Selection) {
		if text := textOf(s); isAnchorSign(text) || text == "" && s.Find("img").Length() == 0 {
			s.Remove()
		}
	})
	root.Find("a").Each(func(_ int, s *goquery.Selection) {
		if _, ok := s.Attr("href"); !ok {
			unwrap(s.Get(0))
			return
		}
		linkTitleOnly(s)
	})
	for _, n := range root.Nodes {
		simplifyNode(n)
	}
}

// linkTitleOnly turns a link around a whole card into a link on the card's title. Markdown has no
// way to write the first.
func linkTitleOnly(link *goquery.Selection) {
	title := link.Find("h1, h2, h3, h4, h5, h6").FilterFunction(hasText).First()
	if title.Length() == 0 {
		title = link.Find("p, li, div, td, dt").Not(":has(p, li, div, td, dt)").FilterFunction(hasText).First()
	}
	if title.Length() == 0 {
		return
	}
	from, to := link.Get(0), title.Get(0)
	inner := &html.Node{Type: html.ElementNode, Data: "a", DataAtom: atom.A, Attr: from.Attr}
	moveChildren(to, inner, nil)
	to.AppendChild(inner)
	unwrap(from)
}

func hasText(_ int, s *goquery.Selection) bool { return textOf(s) != "" }

func unwrap(n *html.Node) {
	moveChildren(n, n.Parent, n)
	n.Parent.RemoveChild(n)
}

func moveChildren(from, to, before *html.Node) {
	for c := from.FirstChild; c != nil; c = from.FirstChild {
		from.RemoveChild(c)
		to.InsertBefore(c, before)
	}
}

func simplifyNode(n *html.Node) {
	if n.Type == html.ElementNode {
		n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
			language := n.DataAtom == atom.Code && a.Key == "class" && strings.HasPrefix(a.Val, "lang")
			return !language && !slices.Contains(keptAttributes, a.Key)
		})
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		simplifyNode(c)
		if c.Type == html.CommentNode || isEmpty(c) {
			n.RemoveChild(c)
		}
		c = next
	}
}

func isEmpty(n *html.Node) bool {
	if n.Type != html.ElementNode || n.FirstChild != nil {
		return false
	}
	switch n.DataAtom {
	case atom.Img, atom.Br, atom.Hr, atom.Td, atom.Th, atom.Tr, atom.Col, atom.Wbr:
		return false
	}
	return true
}

// HTML returns the cleaned page as HTML.
func (c *Content) HTML() string {
	var b strings.Builder
	for n := c.root.FirstChild; n != nil; n = n.NextSibling {
		if html.Render(&b, n) != nil {
			return ""
		}
	}
	return strings.TrimSpace(b.String())
}

// Text returns the cleaned page as plain text.
func (c *Content) Text() string { return plainText(c.root) }

// RoughText is Text with white space as it comes. It is for those who only look at the words.
func (c *Content) RoughText() string { return roughText(c.root) }

var toMarkdown = converter.NewConverter(converter.WithPlugins(
	base.NewBasePlugin(),
	commonmark.NewCommonmarkPlugin(commonmark.WithLinkEmptyContentBehavior(commonmark.LinkBehaviorSkip), commonmark.WithListEndComment(false)),
	strikethrough.NewStrikethroughPlugin(),
	table.NewTablePlugin(
		table.WithHeaderPromotion(true),
		table.WithSkipEmptyRows(true),
		table.WithCellPaddingBehavior(table.CellPaddingBehaviorMinimal),
		table.WithNewlineBehavior(table.NewlineBehaviorPreserve),
	),
))

// endlessBracket escapes a "[" whose "]" is nowhere near. The library looks for it up to the end of the
// line, again for every bracket.
func endlessBracket(text []byte, at int) int {
	if text[at] != '[' || len(text)-at <= maxLinkText || bytes.ContainsAny(text[at:at+maxLinkText], "]\n") {
		return -1
	}
	return 1
}

const maxLinkText = 500

func init() { toMarkdown.Register.UnEscaper(endlessBracket, converter.PriorityEarly) }

// simpleTables returns a copy in which Markdown can write every table. The library gives up on a table
// with a list, a heading or another table in a cell, and then runs its cells together.
func simpleTables(root *html.Node) *html.Node {
	copied := goquery.NewDocumentFromNode(root).Clone()
	block := func(_ int, s *goquery.Selection) { s.Get(0).Data, s.Get(0).DataAtom = "div", atom.Div }
	copied.Find("table:has(table)").Each(func(_ int, s *goquery.Selection) {
		rows(s).ChildrenFiltered("th, td").Each(block)
		rows(s).Each(block)
		s.ChildrenFiltered("caption, thead, tbody, tfoot").Each(block)
	}).Each(block)
	copied.Find("table").Find("ul, ol, li, blockquote, hr, h1, h2, h3, h4, h5, h6").Each(block)
	return copied.Get(0)
}

var (
	blankLines = regexp.MustCompile(`\n[ \t]+\n`)
	tableRow   = regexp.MustCompile(`(?m)^\|.*$`)
	cellBreaks = regexp.MustCompile(`(<br />){2,}`)
)

// Markdown returns the cleaned page as Markdown.
func (c *Content) Markdown() (string, error) {
	out, err := toMarkdown.ConvertNode(simpleTables(c.root))
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(out), "\u00a0", " ")
	text = blankLines.ReplaceAllString(text, "\n\n")
	if strings.Contains(text, "<br /><br />") {
		text = tableRow.ReplaceAllStringFunc(text, func(row string) string { return cellBreaks.ReplaceAllString(row, "<br />") })
	}
	return strings.TrimSpace(manyLines.ReplaceAllString(text, "\n\n")), nil
}
