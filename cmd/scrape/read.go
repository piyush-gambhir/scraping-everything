package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// readFlags are the options that say how to read a page.
type readFlags struct {
	options  scrape.Options
	formats  string
	fullPage bool
	noFrames bool
	noGaps   bool
	noRobots bool
	timeout  time.Duration
	maxAge   time.Duration
}

func addReadFlags(f *flag.FlagSet, fullPage bool) *readFlags {
	r := &readFlags{options: scrape.DefaultOptions()}
	o := &r.options
	o.Selectors, o.Headers = map[string]string{}, map[string]string{}
	f.StringVar(&r.formats, "formats", "", "what to return, separated by commas: "+formatNames())
	f.BoolVar(&r.fullPage, "full-page", fullPage, "keep menus, footers and cookie notices")
	f.BoolVar(&r.noGaps, "no-fill-gaps", false, "open no browser for a page that can be read but has empty places. Costs less")
	f.BoolVar(&r.noFrames, "no-frames", false, "leave out what is in frames, such as a booking form of another company")
	f.Func("selector", "`name=css`: return the texts that match a CSS selector. May be repeated", pair(o.Selectors, "="))
	f.Func("expect", "a `text` that must be on the page. Opens a browser if it is not there at once. May be repeated", list(&o.Expect.Contains))
	f.Func("expect-selector", "a `css` selector that must match something. May be repeated", list(&o.Expect.Selectors))
	f.StringVar((*string)(&o.Render), "render", string(o.Render), "open a browser: auto, never or always")
	f.StringVar((*string)(&o.Engine), "engine", string(o.Engine), "auto, http, blood or chromium")
	f.StringVar((*string)(&o.Proxy), "proxy", string(o.Proxy), "use the proxy: auto, never or always")
	f.StringVar(&o.Country, "country", "", "two-letter country code for the proxy")
	f.StringVar(&o.WaitFor, "wait-for", "", "CSS selector to wait for in a browser, for up to 30 seconds")
	f.BoolVar(&o.Scroll, "scroll", false, "scroll to the end to load more")
	f.Func("header", "`name: value`: an extra header for the page. May be repeated", pair(o.Headers, ":"))
	f.BoolVar(&r.noRobots, "ignore-robots", false, "do not ask robots.txt. Only for sites you own")
	f.DurationVar(&r.timeout, "timeout", time.Duration(o.TimeoutMS)*time.Millisecond, "time for one page, from 1s to 2m")
	f.Int64Var(&o.MaxBytes, "max-bytes", o.MaxBytes, "largest page")
	f.DurationVar(&r.maxAge, "max-age", 0, "accept a copy from memory up to this old")
	return r
}

func formatNames() string {
	var names []string
	for _, f := range scrape.Formats {
		names = append(names, string(f))
	}
	return strings.Join(names, ", ")
}

func pair(into map[string]string, separator string) func(string) error {
	return func(s string) error {
		name, value, ok := strings.Cut(s, separator)
		if !ok || strings.TrimSpace(name) == "" {
			return fmt.Errorf("write it as name%svalue", separator)
		}
		into[strings.TrimSpace(name)] = strings.TrimSpace(value)
		return nil
	}
}

func (r *readFlags) result() scrape.Options {
	o := r.options
	if r.formats != "" {
		o.Formats = nil
		for name := range strings.SplitSeq(r.formats, ",") {
			o.Formats = append(o.Formats, scrape.Format(strings.TrimSpace(name)))
		}
	}
	o.MainContent, o.Frames, o.FillGaps, o.RespectRobots = !r.fullPage, !r.noFrames, !r.noGaps, !r.noRobots
	o.TimeoutMS, o.MaxAgeMS = int(r.timeout.Milliseconds()), r.maxAge.Milliseconds()
	return o
}

// printJSON writes one value per line, or a readable one for a person.
func printJSON(value any, readable bool) error {
	e := json.NewEncoder(os.Stdout)
	e.SetEscapeHTML(false)
	if readable {
		e.SetIndent("", "  ")
	}
	return e.Encode(value)
}

func pageFailed(e *scrape.Error) error {
	fmt.Fprintln(os.Stderr, "scrape:", e.Error())
	return errFailed
}

const notChanged = "scrape: the page has not changed"

// knownFlags are what the caller knows from an earlier read of the same page.
type knownFlags struct{ hash, etag, modified string }

func addKnownFlags(f *flag.FlagSet) *knownFlags {
	k := &knownFlags{}
	f.StringVar(&k.hash, "if-hash", "", "the content_hash of an earlier read. Print nothing if the page still has it")
	f.StringVar(&k.etag, "etag", "", "the etag of an earlier read. Print nothing if the site says that nothing is new")
	f.StringVar(&k.modified, "last-modified", "", "the last_modified of an earlier read. Works like --etag")
	return k
}

func (k *knownFlags) request(url string, read *readFlags) scrape.Request {
	return scrape.Request{URL: url, Options: read.result(), IfHash: k.hash, ETag: k.etag, LastModified: k.modified}
}

func fetch(ctx context.Context, args []string) error {
	f := newFlags("fetch", "URL")
	s, err := addSettings(f)
	if err != nil {
		return err
	}
	read := addReadFlags(f, false)
	asJSON := f.Bool("json", false, "print the whole result")
	output := f.String("output", "", "write to this file, for example a screenshot")
	known := addKnownFlags(f)
	url, err := parseURL(f, args)
	if err != nil {
		return err
	}
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	req := known.request(url, read)
	if read.formats == "" && !*asJSON {
		req.Formats = []scrape.Format{scrape.Markdown}
	}
	result, err := scraper.Scrape(ctx, req)
	if err != nil {
		return err
	}
	if !result.OK && !*asJSON {
		return pageFailed(result.Error)
	}
	if result.Unchanged && !*asJSON {
		fmt.Fprintln(os.Stderr, notChanged)
		return nil
	}
	if known.hash != "" && result.OK && result.ContentHash == "" {
		fmt.Fprintln(os.Stderr, "scrape: this read cannot be compared, because something may be missing. That does not mean that the page has changed")
	}
	text, single := onlyText(req, result)
	switch {
	case *output != "" && single:
		return os.WriteFile(*output, text, 0o644)
	case *output != "":
		return errors.New("--output needs one format that is a text or a screenshot")
	case single && !*asJSON:
		_, err = fmt.Printf("%s\n", text)
		return err
	}
	if err := printJSON(result, true); err != nil {
		return err
	}
	if !result.OK {
		return errFailed
	}
	return nil
}

// onlyText returns the content when there is just one, so that it can be printed as it is.
func onlyText(req scrape.Request, r *scrape.Result) ([]byte, bool) {
	if len(req.Formats) != 1 || len(req.Selectors) > 0 {
		return nil, false
	}
	switch req.Formats[0] {
	case scrape.Screenshot:
		if r.Screenshot == nil {
			return nil, false
		}
		png, err := base64.StdEncoding.DecodeString(*r.Screenshot)
		return png, err == nil
	case scrape.Markdown:
		return bytesOf(r.Markdown)
	case scrape.Text:
		return bytesOf(r.Text)
	case scrape.HTML:
		return bytesOf(r.HTML)
	case scrape.RawHTML:
		return bytesOf(r.RawHTML)
	}
	return nil, false
}

func bytesOf(s *string) ([]byte, bool) {
	if s == nil {
		return nil, false
	}
	return []byte(*s), true
}

func extract(ctx context.Context, args []string) error {
	f := newFlags("extract", "URL --schema FILE")
	s, err := addSettings(f)
	if err != nil {
		return err
	}
	read := addReadFlags(f, true)
	schemaFile := f.String("schema", "", "`file` with the JSON Schema of the data")
	instructions := f.String("instructions", "", "extra guidance for the model")
	provider := f.String("provider", "", "anthropic, openai or openai_compatible")
	model := f.String("model", "", "the model to use instead of the default")
	known := addKnownFlags(f)
	asJSON := f.Bool("json", false, "print the whole result, not just the data")
	url, err := parseURL(f, args)
	if err != nil {
		return err
	}
	if *schemaFile == "" {
		return errors.New("extract needs --schema")
	}
	raw, err := os.ReadFile(*schemaFile)
	if err != nil {
		return err
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return fmt.Errorf("%s: %w", *schemaFile, err)
	}
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	result, err := scraper.Extract(ctx, scrape.ExtractRequest{
		Request: known.request(url, read),
		Schema:  schema, Instructions: *instructions, Provider: *provider, Model: *model,
	})
	if err != nil {
		return err
	}
	switch {
	case *asJSON:
		err = printJSON(result, true)
	case !result.OK:
		return pageFailed(result.Error)
	case result.Page.Unchanged:
		fmt.Fprintln(os.Stderr, notChanged)
		return nil
	case result.Valid:
		err = printJSON(result.Data, true)
	default:
		fmt.Fprintln(os.Stderr, "scrape: the model's answer does not match the schema:", strings.Join(result.Problems, "; "))
	}
	if err == nil && !result.Valid && !result.Page.Unchanged {
		return errFailed
	}
	return err
}

func mapSite(ctx context.Context, args []string) error {
	f := newFlags("map", "URL")
	s, err := addSettings(f)
	if err != nil {
		return err
	}
	req := scrape.NewMapRequest("")
	f.IntVar(&req.Limit, "limit", req.Limit, "the most addresses to list")
	f.StringVar(&req.Search, "search", "", "only addresses that contain all these words")
	f.BoolVar(&req.IncludeSubdomains, "include-subdomains", false, "also list subdomains")
	asJSON := f.Bool("json", false, "print the whole result")
	if req.URL, err = parseURL(f, args); err != nil {
		return err
	}
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	result, err := scraper.Map(ctx, req)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(result, true)
	}
	if !result.OK {
		return pageFailed(result.Error)
	}
	for _, url := range result.URLs {
		fmt.Println(url)
	}
	return nil
}

func crawl(ctx context.Context, args []string) error {
	f := newFlags("crawl", "URL")
	s, err := addSettings(f)
	if err != nil {
		return err
	}
	read := addReadFlags(f, false)
	req := scrape.NewCrawlRequest("")
	f.IntVar(&req.Limit, "limit", req.Limit, "the most pages to read")
	f.IntVar(&req.MaxDepth, "max-depth", req.MaxDepth, "how many links away from the first page to go")
	f.Func("include", "only follow paths that match this `pattern`, as in '/blog/*'. May be repeated", list(&req.Include))
	f.Func("exclude", "do not follow paths that match this `pattern`. May be repeated", list(&req.Exclude))
	f.BoolVar(&req.IncludeSubdomains, "include-subdomains", false, "also follow links to subdomains")
	f.BoolVar(&req.IncludePDFs, "include-pdfs", false, "also read PDF files")
	if req.URL, err = parseURL(f, args); err != nil {
		return err
	}
	req.Options = read.result()
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	summary, err := scraper.Crawl(ctx, req, func(r scrape.CrawlResult) error { return printJSON(r, false) })
	if err != nil {
		return err
	}
	return printJSON(map[string]any{"summary": summary}, false)
}

func list(into *[]string) func(string) error {
	return func(s string) error {
		*into = append(*into, s)
		return nil
	}
}

func batch(ctx context.Context, args []string) error {
	f := newFlags("batch", "[URL...]")
	s, err := addSettings(f)
	if err != nil {
		return err
	}
	read := addReadFlags(f, false)
	urls, err := parse(f, args)
	if err != nil {
		return err
	}
	if len(urls) == 0 {
		lines := bufio.NewScanner(os.Stdin)
		for lines.Scan() {
			if url := strings.TrimSpace(lines.Text()); url != "" && !strings.HasPrefix(url, "#") {
				urls = append(urls, url)
			}
		}
		if err := lines.Err(); err != nil {
			return err
		}
	}
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	return scraper.Batch(ctx, scrape.BatchRequest{URLs: urls, Options: read.result()}, func(r scrape.BatchResult) error {
		return printJSON(r, false)
	})
}
