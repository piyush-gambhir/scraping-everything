package scrape

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/crawl"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

// Format is something that a read can return.
type Format string

const (
	Markdown       Format = "markdown"
	Text           Format = "text"
	HTML           Format = "html"
	RawHTML        Format = "raw_html"
	Links          Format = "links"
	Images         Format = "images"
	MetadataFormat Format = "metadata"
	StructuredData Format = "structured_data"
	Forms          Format = "forms"
	Tables         Format = "tables"
	DetailsFormat  Format = "details"
	Screenshot     Format = "screenshot"
)

// Formats lists every format.
var Formats = []Format{Markdown, Text, HTML, RawHTML, Links, Images, MetadataFormat, StructuredData, Forms, Tables, DetailsFormat, Screenshot}

// Engine is a way to read a page.
type Engine string

const (
	AutoEngine Engine = "auto"
	HTTP       Engine = "http"
	Blood      Engine = "blood"
	Chromium   Engine = "chromium"
)

// Engines lists every engine, and "auto".
var Engines = []Engine{AutoEngine, HTTP, Blood, Chromium}

// Mode says when to do something.
type Mode string

const (
	Auto   Mode = "auto"
	Never  Mode = "never"
	Always Mode = "always"
)

// Modes lists every mode.
var Modes = []Mode{Auto, Never, Always}

const (
	minTimeout = 1000
	maxTimeout = 120_000
	maxBytes   = 20_000_000

	// MaxBatch is how many addresses one batch may hold.
	MaxBatch = 1000
	// MaxCrawl is how many pages one crawl may read.
	MaxCrawl = 10_000
	// MaxMap is how many addresses one map may list.
	MaxMap = 50_000
)

// Options say how to read a page. Start from DefaultOptions: the zero value is not usable.
type Options struct {
	Formats       []Format          `json:"formats,omitempty" jsonschema:"What to return"`
	MainContent   bool              `json:"main_content,omitempty" jsonschema:"Leave out menus, footers and cookie notices from markdown, text and html"`
	Frames        bool              `json:"frames,omitempty" jsonschema:"Read the pages in frames as parts of the page. If false, nothing in a frame counts, and only raw_html keeps what the page itself holds of it"`
	FillGaps      bool              `json:"fill_gaps,omitempty" jsonschema:"With render auto, also open a browser for a page that can be read but has empty places that a script probably fills. If false, such a page only has a warning, which costs less"`
	Selectors     map[string]string `json:"selectors,omitempty" jsonschema:"Names and CSS selectors. Returns the matching texts"`
	Expect        Expect            `json:"expect,omitzero" jsonschema:"What must be on the page. If a plain read lacks it, a browser is opened. If it is still missing, the result is incomplete"`
	Render        Mode              `json:"render,omitempty" jsonschema:"When to open a browser"`
	Engine        Engine            `json:"engine,omitempty" jsonschema:"Naming one turns the fallback off"`
	Proxy         Mode              `json:"proxy,omitempty" jsonschema:"When to use the operator's proxy"`
	Country       string            `json:"country,omitempty" jsonschema:"Two-letter country code for the proxy"`
	WaitFor       string            `json:"wait_for,omitempty" jsonschema:"CSS selector to wait for in a browser, for up to 30 seconds"`
	Scroll        bool              `json:"scroll,omitempty" jsonschema:"Scroll to the end to load more"`
	Headers       map[string]string `json:"headers,omitempty" jsonschema:"Extra headers for the page's own origin. If-None-Match and If-Modified-Since are refused. Use etag and last_modified on scrape and extract only"`
	RespectRobots bool              `json:"respect_robots,omitempty" jsonschema:"Turn off only for sites you own"`
	TimeoutMS     int               `json:"timeout_ms,omitempty" jsonschema:"Time for the whole read, from 1000 to 120000"`
	MaxBytes      int64             `json:"max_bytes,omitempty" jsonschema:"Largest page, up to 20000000. A longer one is cut"`
	MaxAgeMS      int64             `json:"max_age_ms,omitempty" jsonschema:"Accept a copy from memory up to this old"`
}

// Expect is what must be on a page.
type Expect struct {
	Contains  []string `json:"contains,omitempty" jsonschema:"Texts that a visitor must see. Upper and lower case are the same"`
	Selectors []string `json:"selectors,omitempty" jsonschema:"CSS selectors that must match an element with visible content"`
}

// DefaultOptions returns the options that a request without any gets.
func DefaultOptions() Options {
	return Options{
		Formats: []Format{Markdown, MetadataFormat}, MainContent: true, Frames: true, FillGaps: true, Render: Auto, Engine: AutoEngine, Proxy: Auto,
		RespectRobots: true, TimeoutMS: 30_000, MaxBytes: 5_000_000,
	}
}

// Request is one page to read.
type Request struct {
	URL string `json:"url" jsonschema:"Page address"`
	Options
	IfHash string `json:"if_hash,omitempty" jsonschema:"The content_hash of an earlier result with the same options. If it is still the same, the answer is unchanged and has no content. Not for a crawl"`
	// These go to the site, which may then answer that nothing is new.
	ETag         string `json:"etag,omitempty" jsonschema:"The etag of an earlier result. If the site says that it is still the same, the answer is unchanged and has no content. Not for a crawl or a browser"`
	LastModified string `json:"last_modified,omitempty" jsonschema:"The last_modified of an earlier result. It works like etag"`
}

// NewRequest returns a request with the default options.
func NewRequest(url string) Request { return Request{URL: url, Options: DefaultOptions()} }

// BatchRequest is a list of pages to read with the same options.
type BatchRequest struct {
	URLs []string `json:"urls" jsonschema:"Page addresses, up to 1000"`
	Options
}

// CrawlRequest is a page to start from and how far to go.
type CrawlRequest struct {
	Request
	Limit             int      `json:"limit,omitempty" jsonschema:"The most pages to read, up to 10000"`
	MaxDepth          int      `json:"max_depth,omitempty" jsonschema:"How many links away from the first page to go. Zero reads just the first page"`
	Include           []string `json:"include,omitempty" jsonschema:"Only follow addresses that match one of these. A star stands for anything, as in /blog/*"`
	Exclude           []string `json:"exclude,omitempty" jsonschema:"Do not follow addresses that match one of these"`
	IncludeSubdomains bool     `json:"include_subdomains,omitempty" jsonschema:"Also follow links to subdomains"`
	IncludePDFs       bool     `json:"include_pdfs,omitempty" jsonschema:"Also read PDF files"`
}

// NewCrawlRequest returns a crawl with the default options.
func NewCrawlRequest(url string) CrawlRequest {
	return CrawlRequest{Request: NewRequest(url), Limit: 50, MaxDepth: 3}
}

// MapRequest asks for the addresses of a site.
type MapRequest struct {
	URL               string `json:"url" jsonschema:"Any page of the site"`
	Limit             int    `json:"limit,omitempty" jsonschema:"The most addresses to return, up to 50000"`
	Search            string `json:"search,omitempty" jsonschema:"Only addresses that contain all these words"`
	IncludeSubdomains bool   `json:"include_subdomains,omitempty" jsonschema:"Also list subdomains"`
}

// NewMapRequest returns a map request with the default limit.
func NewMapRequest(url string) MapRequest { return MapRequest{URL: url, Limit: 1000} }

// ExtractRequest is a page to read and the data to take from it.
type ExtractRequest struct {
	Request
	Schema       any    `json:"schema" jsonschema:"JSON Schema of the data"`
	Instructions string `json:"instructions,omitempty" jsonschema:"Extra guidance for the model"`
	Provider     string `json:"provider,omitempty" jsonschema:"Who runs the model"`
	Model        string `json:"model,omitempty" jsonschema:"The model to use instead of the default"`
}

// NewExtractRequest returns an extraction with the default options. The model gets the whole page,
// because phone numbers, addresses and opening hours are often in the footer.
func NewExtractRequest(url string, schema any) ExtractRequest {
	r := ExtractRequest{Request: NewRequest(url), Schema: schema}
	r.MainContent = false
	return r
}

// RequestError says that a request makes no sense. Nothing was read.
type RequestError struct{ Message string }

func (e *RequestError) Error() string { return e.Message }

func bad(format string, args ...any) error {
	return &RequestError{Message: fmt.Sprintf(format, args...)}
}

var country = regexp.MustCompile(`^[A-Za-z]{2}$`)

func (o Options) validate() error {
	for _, f := range o.Formats {
		if !slices.Contains(Formats, f) {
			return bad("formats: %q is not a format", f)
		}
	}
	for name, selector := range o.Selectors {
		if page.CheckSelector(selector) != nil {
			return bad("selectors: %q is not a CSS selector", name)
		}
	}
	for _, text := range o.Expect.Contains {
		if strings.TrimSpace(text) == "" {
			return bad("expect: a text is empty")
		}
	}
	for _, selector := range o.Expect.Selectors {
		if page.CheckSelector(selector) != nil {
			return bad("expect: %q is not a CSS selector", selector)
		}
	}
	if o.WaitFor != "" && page.CheckSelector(o.WaitFor) != nil {
		return bad("wait_for is not a CSS selector")
	}
	for name := range o.Headers {
		switch http.CanonicalHeaderKey(name) {
		case "If-None-Match", "If-Modified-Since":
			return bad("headers: use etag or last_modified instead of %s on scrape and extract only", name)
		}
	}
	if err := fetch.CheckHeaders(o.Headers); err != nil {
		return bad("headers: %v", err)
	}
	needsBrowser := o.needsBrowser()
	switch {
	case len(o.Formats) == 0 && len(o.Selectors) == 0:
		return bad("formats must not be empty")
	case len(o.Selectors) > 100:
		return bad("selectors can hold 100 names")
	case len(o.Expect.Contains)+len(o.Expect.Selectors) > 100:
		return bad("expect can hold 100 texts and selectors together")
	case !slices.Contains(Modes, o.Render):
		return bad("render must be auto, never or always")
	case !slices.Contains(Modes, o.Proxy):
		return bad("proxy must be auto, never or always")
	case !slices.Contains(Engines, o.Engine):
		return bad("engine must be auto, http, blood or chromium")
	case o.Country != "" && !country.MatchString(o.Country):
		return bad("country must be a two-letter code")
	case o.Country != "" && o.Proxy == Never:
		return bad("country needs a proxy, so proxy cannot be never")
	case o.TimeoutMS < minTimeout || o.TimeoutMS > maxTimeout:
		return bad("timeout_ms must be from %d to %d", minTimeout, maxTimeout)
	case o.MaxBytes < 1 || o.MaxBytes > maxBytes:
		return bad("max_bytes must be from 1 to %d", maxBytes)
	case o.MaxAgeMS < 0:
		return bad("max_age_ms must not be negative")
	case needsBrowser && (o.Render == Never || o.Engine == HTTP):
		return bad("screenshot, wait_for and scroll need a browser")
	case o.Render == Always && o.Engine == HTTP:
		return bad("the http engine cannot render")
	case o.Render == Never && (o.Engine == Blood || o.Engine == Chromium):
		return bad("render is never, but the engine is a browser")
	}
	return nil
}

// hashKey is what the content depends on besides the page. A content_hash that was made with other options
// is never the same.
func (o Options) hashKey() string {
	o.Formats = slices.Compact(slices.Sorted(slices.Values(o.Formats)))
	o.Expect, o.Headers, o.RespectRobots, o.TimeoutMS, o.MaxAgeMS = Expect{}, nil, false, 0, 0
	version := "1 "
	if !o.Frames {
		version = "1 without frames "
	}
	o.Frames, o.FillGaps = false, false // so that a hash from before there was a choice still counts
	key, _ := json.Marshal(o)
	return version + string(key)
}

func (o Options) wants(f Format) bool { return slices.Contains(o.Formats, f) }

func (o Options) needsBrowser() bool {
	return o.WaitFor != "" || o.Scroll || o.wants(Screenshot)
}

func (o Options) timeout() time.Duration { return time.Duration(o.TimeoutMS) * time.Millisecond }

// parseURL reads an address as a person would type it.
func parseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

// Validate checks a request without reading anything. The address itself is checked by the read.
func (r Request) Validate() error {
	if r.URL == "" {
		return bad("url is missing")
	}
	if err := r.validate(); err != nil {
		return err
	}
	if r.ETag != "" || r.LastModified != "" {
		if r.needsBrowser() || r.Render == Always || r.Engine == Blood || r.Engine == Chromium {
			return bad("etag and last_modified are for a plain read, and this one needs a browser")
		}
		if err := fetch.CheckHeaders(r.conditions()); err != nil {
			return bad("etag and last_modified: %v", err)
		}
	}
	return nil
}

// conditions are the caller's headers, and those that ask the site for a page only if it is new.
func (r Request) conditions() map[string]string {
	headers := map[string]string{}
	for name, value := range r.Headers {
		headers[http.CanonicalHeaderKey(name)] = value
	}
	if r.ETag != "" {
		headers["If-None-Match"] = r.ETag
	}
	if r.LastModified != "" {
		headers["If-Modified-Since"] = r.LastModified
	}
	return headers
}

// Validate checks a batch without reading anything.
func (r BatchRequest) Validate() error {
	if len(r.URLs) == 0 || len(r.URLs) > MaxBatch {
		return bad("urls must hold 1 to %d addresses", MaxBatch)
	}
	return r.validate()
}

// Validate checks a crawl without reading anything.
func (r CrawlRequest) Validate() error {
	if _, err := parseURL(r.URL); err != nil {
		return bad("url cannot be read")
	}
	switch {
	case r.Limit < 1 || r.Limit > MaxCrawl:
		return bad("limit must be from 1 to %d", MaxCrawl)
	case r.MaxDepth < 0:
		return bad("max_depth must not be negative")
	case len(r.Include)+len(r.Exclude) > 200:
		return bad("include and exclude can hold 200 patterns together")
	}
	if r.IfHash != "" || r.ETag != "" || r.LastModified != "" {
		return bad("if_hash, etag and last_modified are for one page, and a crawl reads many")
	}
	for _, p := range slices.Concat(r.Include, r.Exclude) {
		if len(p) > crawl.MaxPattern {
			return bad("a pattern is too long")
		}
	}
	return r.Request.Validate()
}

// Validate checks a map request without reading anything.
func (r MapRequest) Validate() error {
	switch {
	case r.URL == "":
		return bad("url is missing")
	case r.Limit < 1 || r.Limit > MaxMap:
		return bad("limit must be from 1 to %d", MaxMap)
	}
	return nil
}
