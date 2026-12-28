package page

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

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
type Content struct{ root *html.Node }

// Content cleans the page. With mainOnly it leaves out menus, footers, cookie notices and hidden
// parts, and keeps the part of the page that the rest is wrapped around.
func (p *Page) Content(mainOnly bool) *Content {
	doc := goquery.CloneDocument(p.doc)
	doc.Find("script, style, noscript, template, svg, iframe, canvas, object, embed, link, meta, source, video, audio").Remove()
	doc.Find("input, select, textarea").ReplaceWithHtml(" ")
	p.resolve(doc)
	body := doc.Find("body")
	if mainOnly {
		full := body.Clone()
		removeBoilerplate(body)
		if size(body) < 50 && size(full) > size(body) {
			body = full
		} else {
			body = p.pickMain(doc, body)
		}
	}
	simplify(body)
	return &Content{root: body.Get(0)}
}

// resolve makes addresses absolute and drops the ones that lead nowhere.
func (p *Page) resolve(doc *goquery.Document) {
	doc.Find("a").Each(func(_ int, s *goquery.Selection) {
		href, ok := s.Attr("href")
		if !ok {
			return
		}
		abs := p.absolute(href)
		if strings.HasPrefix(strings.TrimSpace(href), "#") || abs == "" || strings.HasPrefix(strings.ToLower(abs), "javascript:") {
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
	hidden = regexp.MustCompile(`(?i)(display\s*:\s*none|visibility\s*:\s*hidden)`)
)

func removeBoilerplate(body *goquery.Selection) {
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
	body.Find("[hidden], [aria-hidden=true], [style]").Each(func(_ int, s *goquery.Selection) {
		// Closed tabs hold real content: a product's details, the hours of a shop.
		if s.AttrOr("role", "") == "tabpanel" || s.Find("[role=tabpanel]").Length() > 0 {
			return
		}
		_, isHidden := s.Attr("hidden")
		if isHidden || s.AttrOr("aria-hidden", "") == "true" || hidden.MatchString(s.AttrOr("style", "")) {
			s.Remove()
		}
	})
	body.Find("[id], [class]").Each(func(_ int, s *goquery.Selection) {
		if !notice.MatchString(s.AttrOr("id", "")) && !notice.MatchString(s.AttrOr("class", "")) {
			return
		}
		if s.Is("body, main, article") || s.Find("h1, main, article").Length() > 0 || size(s) > 3000 {
			return
		}
		s.Remove()
	})
}

// pickMain narrows the body to its main part if there clearly is one.
func (p *Page) pickMain(doc *goquery.Document, body *goquery.Selection) *goquery.Selection {
	total := size(body)
	if main := body.Find("main, [role=main]").First(); main.Length() > 0 {
		if n := size(main); n >= 200 || n*4 >= total {
			return main
		}
	}
	if article := body.Find("article"); article.Length() == 1 && size(article)*2 >= total {
		return article
	}
	if total < 500 || !readability.CheckDocument(doc.Get(0)) {
		return body
	}
	found, err := readability.FromDocument(doc.Get(0), p.base)
	if err != nil || found.Node == nil {
		return body
	}
	picked := goquery.NewDocumentFromNode(found.Node).Selection
	// Readability is made for articles. If it drops half of the page, this is something else.
	if size(picked)*2 < total {
		return body
	}
	if h1 := body.Find("h1").First(); h1.Length() > 0 && picked.Find("h1").Length() == 0 {
		found.Node.InsertBefore(cloneNode(h1), found.Node.FirstChild)
	}
	return picked
}

func cloneNode(s *goquery.Selection) *html.Node { return s.Clone().Get(0) }

// size counts the characters a reader would see.
func size(s *goquery.Selection) int { return utf8.RuneCountInString(textOf(s)) }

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

const maxLinkText = 2000

func init() { toMarkdown.Register.UnEscaper(endlessBracket, converter.PriorityEarly) }

var blankLines = regexp.MustCompile(`\n[ \t]+\n`)

// Markdown returns the cleaned page as Markdown.
func (c *Content) Markdown() (string, error) {
	out, err := toMarkdown.ConvertNode(c.root)
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(out), "\u00a0", " ")
	text = blankLines.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(manyLines.ReplaceAllString(text, "\n\n")), nil
}
