// Package worker does the work on a page that was read: parsing it, judging it and writing it as
// Markdown and so on. How long that takes is up to the page, and Go cannot stop a goroutine. So the
// work is done in a child process, which can be killed at any moment.
package worker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/piyush-gambhir/scraping-everything/htmlpage"
	"github.com/piyush-gambhir/scraping-everything/internal/detect"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

// The formats that a job can ask for. They have the names of the API.
const (
	Markdown       = "markdown"
	Text           = "text"
	HTML           = "html"
	Links          = "links"
	Images         = "images"
	Metadata       = "metadata"
	StructuredData = "structured_data"
	Forms          = "forms"
	Tables         = "tables"
	Details        = "details"
)

// maxStructuredData is how much of a page's structured data a model sees.
const maxStructuredData = 50_000

// Job is one HTML page and what to take from it. The source of the page goes beside it.
type Job struct {
	Requested *url.URL // the address that was asked for
	URL       *url.URL // the address of the page
	Status    int
	Header    http.Header
	Robot     string // our name in robots directives
	// Mark is what a browser wrote its marks with, if the page comes from one.
	Mark page.Mark
	// PDF is true when the source is a PDF file.
	PDF bool

	Formats     []string
	MainContent bool
	// NoFrames leaves out what is in frames, wherever it comes from.
	NoFrames  bool
	Selectors map[string]string
	// The texts and selectors that must be on the page.
	Contains, Has []string
	// Known is the text of a plain read of the page. See Answer.Adds.
	Known string
	// Follow asks for the addresses that the page links to.
	Follow bool
	// ForModel asks for the page as a model should see it, up to this many bytes.
	ForModel int
	// HashKey is what the content depends on besides the page. It goes into Answer.Hash.
	HashKey string
	// EvenShell asks for the content of a page that is an empty shell too, or lacks something.
	EvenShell bool
	// MaxAnswer is what the answer may weigh. See Weigh. 0 is no limit.
	MaxAnswer int

	// Time is what is left for the job. A worker ends itself soon after, in case nobody else can.
	Time time.Duration
}

// Answer is what a page holds. The content is missing when the page is a refusal, or a shell or lacks
// something and the job does not want those.
type Answer struct {
	Refusal *fault.Error
	// Doubt is why this is probably not the page that was asked for.
	Doubt *fault.Error
	// Shell is true when the page is likely to show more in a browser.
	Shell     bool
	EmptyRoot bool
	// Gaps are the empty places of a plain page that a script may fill, and Frames the pages in it that only a browser gets.
	Gaps, Frames int
	// Lacks is true for a plain page that is no shell, but has empty places that a script probably fills. Text is what it says then.
	Lacks bool
	Text  string
	// Adds is true if the page says more than Job.Known.
	Adds bool
	// Missing is what the job says must be on the page, and is not.
	Missing []string
	// Characters is the length of the text that a reader sees.
	Characters int
	// Hidden is the length of the text that a reader does not see, as far as we can tell.
	Hidden int
	Links  int
	Images int

	Content *Content
	// Hash stands for the text of the content. See Hash.
	Hash string
	// Warnings are about the cleaned page.
	Warnings []page.Warning
	Follow   []string
	Model    string
	// ModelCut is true when the page was longer than a model may get.
	ModelCut bool

	// Cut is true when only the start of the page was read, because all of it was too much.
	Cut bool

	// Panic is why the work failed, for the log.
	Panic string
}

// Content holds the formats of a job. Those that were not asked for are nil.
type Content struct {
	Markdown, Text, HTML *string
	Links                []page.Link
	Images               []page.Image
	Metadata             *page.Metadata
	StructuredData       []any
	Forms                []page.Form
	Tables               []page.Table
	Details              *htmlpage.Details
	Selectors            map[string][]string
}

// sendsOn reports whether the page is only a step on the way to another. A page that loads itself again is not.
func sendsOn(p *page.Page, shape page.Shape, at *url.URL) bool {
	target := p.Refresh()
	return target != "" && target != at.String() && detect.SendsOn(shape)
}

// do is the work on a page. The HTML libraries meet pages that nobody has tried them on, so a panic
// is an answer too.
func do(job *Job, source string) (answer *Answer) {
	defer func() {
		if p := recover(); p != nil {
			answer = &Answer{Panic: fmt.Sprintf("panic: %v", p)}
		}
	}()
	parse := page.ParseRendered
	if job.NoFrames {
		parse = page.ParseWithoutFrames
	}
	p, err := parse(source, job.URL, job.Mark)
	if err != nil {
		return &Answer{Refusal: fault.From(err, fault.Internal)}
	}
	shape := p.Shape()
	if job.NoFrames {
		shape.Frames = 0 // a browser would bring nothing for them
	}
	shell := detect.Shell
	if job.Mark != "" {
		shell = detect.Unfinished
	}
	answer = &Answer{
		Refusal: detect.Refusal(job.Status, job.Header, &shape),
		Shell:   shell(shape) || sendsOn(p, shape, job.URL), EmptyRoot: shape.EmptyRoot,
		Characters: utf8.RuneCountInString(shape.Text), Hidden: shape.Hidden, Links: shape.Links, Images: shape.Images,
		Cut:     p.Truncated,
		Missing: p.Lacks(job.Contains, job.Has),
	}
	if job.Mark == "" {
		answer.Gaps, answer.Frames = shape.Gaps.Sure+shape.Gaps.Maybe, shape.Frames
		if answer.Lacks = !answer.Shell && detect.Lacks(shape); answer.Lacks {
			answer.Text = shape.Text
		}
	} else if job.Known != "" {
		answer.Adds = p.Adds(job.Known)
	}
	if answer.Refusal != nil {
		return answer
	}
	answer.Doubt = detect.NotThePage(job.Requested, job.URL, job.Status, &shape)
	if answer.Doubt == nil && (answer.Shell || len(answer.Missing) > 0) && !job.EvenShell {
		return answer
	}
	var body *page.Content
	cleaned := func() *page.Content {
		if body == nil {
			body = p.Content(job.MainContent)
		}
		return body
	}
	if answer.Content, err = job.content(p, cleaned); err != nil {
		return &Answer{Panic: err.Error()}
	}
	if slices.Contains(job.Formats, Details) {
		// They are about the HTML as it is written, and not about the page that was put together from it.
		if job.Mark != "" {
			source = job.Mark.Clean(source)
		}
		written, err := htmlpage.Parse(source, job.URL.String())
		if err != nil {
			return &Answer{Refusal: fault.From(err, fault.Internal)}
		}
		answer.Content.Details = written.Details()
	}
	answer.Hash = job.hash(answer.Content, func() string { return cleaned().RoughText() })
	if job.Follow {
		answer.Follow = []string{}
		for _, l := range p.Links() {
			answer.Follow = append(answer.Follow, l.URL)
		}
	}
	if job.ForModel > 0 {
		answer.Model, answer.ModelCut = job.forModel(p, cleaned(), shape.Text)
	}
	if body != nil {
		answer.Warnings = body.Warnings
	}
	return answer
}

func (job *Job) content(p *page.Page, cleaned func() *page.Content) (*Content, error) {
	out := &Content{}
	for _, format := range job.Formats {
		switch format {
		case Markdown:
			text, err := cleaned().Markdown()
			if err != nil {
				return nil, err
			}
			out.Markdown = &text
		case Text:
			out.Text = new(cleaned().Text())
		case HTML:
			out.HTML = new(cleaned().HTML())
		case Links:
			out.Links = p.Links()
		case Images:
			out.Images = p.Images()
		case Metadata:
			out.Metadata = p.Metadata(job.Robot)
		case StructuredData:
			out.StructuredData = p.StructuredData()
		case Forms:
			out.Forms = p.Forms()
		case Tables:
			out.Tables = p.Tables()
		}
	}
	if len(job.Selectors) > 0 {
		out.Selectors = map[string][]string{}
		for name, selector := range job.Selectors {
			out.Selectors[name] = p.Select(selector)
		}
	}
	return out, nil
}

// forModel writes the page for a model: what a reader sees, and the data behind it, where prices
// and opening hours often are.
func (job *Job) forModel(p *page.Page, body *page.Content, plain string) (text string, cut bool) {
	var b strings.Builder
	b.WriteString("Address: " + job.URL.String() + "\n")
	m := p.Metadata(job.Robot)
	b.WriteString("Title: " + m.Title + "\n")
	if m.Description != "" {
		b.WriteString("Description: " + m.Description + "\n")
	}
	content, err := body.Markdown()
	if err != nil {
		content = plain
	}
	b.WriteString("\n" + content + "\n")
	if data := p.StructuredData(); len(data) > 0 {
		if raw, err := json.Marshal(data); err == nil && len(raw) <= maxStructuredData {
			b.WriteString("\nStructured data:\n" + string(raw) + "\n")
		}
	}
	return Cut(b.String(), job.ForModel)
}

// Cut shortens a text to a number of bytes, without breaking a character.
func Cut(text string, limit int) (short string, cut bool) {
	if len(text) <= limit {
		return text, false
	}
	return strings.ToValidUTF8(text[:limit], ""), true
}
