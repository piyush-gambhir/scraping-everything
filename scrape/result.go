package scrape

import (
	"time"

	"github.com/piyush-gambhir/scraping-everything/htmlpage"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

type (
	// Error says why a page could not be read.
	Error = fault.Error
	// ErrorCode is the part of an Error to act on.
	ErrorCode = fault.Code

	// Metadata is what a page says about itself.
	Metadata = page.Metadata
	// Link is one address on a page.
	Link = page.Link
	// Image is one picture on a page.
	Image = page.Image
	// Form is a form and its fields.
	Form = page.Form
	// Table is a data table.
	Table = page.Table
	// Details are the facts of a page that its text does not tell.
	Details = htmlpage.Details
	// Warning says that the content may not be what the caller expects.
	Warning = page.Warning
)

// ErrorCodes lists every code.
var ErrorCodes = fault.Codes

// Result is a page that was read, or the reason why it was not. The fields from Markdown to
// Selectors are set when they were asked for.
type Result struct {
	OK           bool      `json:"ok" jsonschema:"Whether the page was read"`
	URL          string    `json:"url" jsonschema:"The address in the request"`
	FinalURL     string    `json:"final_url,omitempty" jsonschema:"The address after redirects"`
	Status       int       `json:"status,omitempty" jsonschema:"HTTP status of the page"`
	ContentType  string    `json:"content_type,omitempty"`
	Engine       Engine    `json:"engine,omitempty" jsonschema:"What read the page"`
	FetchedAt    time.Time `json:"fetched_at"`
	Truncated    bool      `json:"truncated" jsonschema:"The page was cut at a limit, or the server stopped in the middle"`
	Cached       bool      `json:"cached" jsonschema:"This is a copy from memory"`
	ContentHash  string    `json:"content_hash,omitempty" jsonschema:"Stands for the text of the content. The same options and the same text give the same hash. Missing if the page came only in part or with an error, because it cannot be compared then"`
	ETag         string    `json:"etag,omitempty" jsonschema:"The site's own mark for this version of the page, from a plain read"`
	LastModified string    `json:"last_modified,omitempty" jsonschema:"When the page changed, as the site says, from a plain read"`
	Unchanged    bool      `json:"unchanged" jsonschema:"The page is as it was, so the content is left out"`

	Markdown       *string             `json:"markdown,omitempty"`
	Text           *string             `json:"text,omitempty"`
	HTML           *string             `json:"html,omitempty" jsonschema:"Cleaned HTML"`
	RawHTML        *string             `json:"raw_html,omitempty" jsonschema:"HTML as it was read"`
	Links          []Link              `json:"links,omitzero"`
	Images         []Image             `json:"images,omitzero"`
	Metadata       *Metadata           `json:"metadata,omitempty"`
	StructuredData []any               `json:"structured_data,omitzero" jsonschema:"JSON-LD objects. Microdata is written the same way"`
	Forms          []Form              `json:"forms,omitzero"`
	Tables         []Table             `json:"tables,omitzero"`
	Details        *Details            `json:"details,omitempty" jsonschema:"Facts about the HTML as it is written. What is in frames is not in it"`
	Screenshot     *string             `json:"screenshot,omitempty" jsonschema:"PNG in base64"`
	Selectors      map[string][]string `json:"selectors,omitempty" jsonschema:"The matching texts, by the names in the request"`

	Warnings []Warning `json:"warnings" jsonschema:"What may be wrong with the content"`
	Attempts []Attempt `json:"attempts" jsonschema:"Every try, in order"`
	Usage    Usage     `json:"usage"`
	Error    *Error    `json:"error"`
}

// NeedsBrowser is the outcome of a plain download that turned out to be an empty shell.
const NeedsBrowser = "needs_browser"

// Attempt is one try to read a page. Outcome is "ok", "needs_browser" or an error code.
type Attempt struct {
	Engine     Engine `json:"engine"`
	Proxied    bool   `json:"proxied"`
	Status     int    `json:"status,omitempty"`
	Outcome    string `json:"outcome" jsonschema:"ok, needs_browser or an error code"`
	DurationMS int64  `json:"duration_ms"`
	Bytes      int64  `json:"bytes"`
}

// Usage is what a read cost.
type Usage struct {
	DurationMS int64 `json:"duration_ms"`
	Bytes      int64 `json:"bytes" jsonschema:"Downloaded for the page by all attempts, and sent by its scripts"`
	ProxyBytes int64 `json:"proxy_bytes" jsonschema:"Sent and received through the operator's proxy"`
}

// BatchResult is one page of a batch.
type BatchResult struct {
	Index int `json:"index" jsonschema:"The place of the address in urls, from 0"`
	Result
}

// CrawlResult is one page of a crawl.
type CrawlResult struct {
	Depth int `json:"depth" jsonschema:"How many links away from the first page"`
	Result
}

// CrawlSummary is the last line of a crawl.
type CrawlSummary struct {
	Pages        int   `json:"pages" jsonschema:"How many pages were tried"`
	OK           int   `json:"ok"`
	Failed       int   `json:"failed"`
	Found        int   `json:"found" jsonschema:"How many addresses the crawl knows of"`
	LimitReached bool  `json:"limit_reached" jsonschema:"There were more pages to read"`
	DurationMS   int64 `json:"duration_ms"`
	Bytes        int64 `json:"bytes"`
	ProxyBytes   int64 `json:"proxy_bytes"`
}

// MapResult lists the addresses of a site.
type MapResult struct {
	OK        bool     `json:"ok"`
	URL       string   `json:"url"`
	URLs      []string `json:"urls" jsonschema:"Addresses, from the sitemaps first"`
	Truncated bool     `json:"truncated" jsonschema:"There were more than the limit"`
	Error     *Error   `json:"error"`
}

// ExtractResult is the data that a model took from a page. Data is null unless it matches the schema.
// Its numbers are of type json.Number, which keeps every digit.
type ExtractResult struct {
	OK       bool         `json:"ok" jsonschema:"Whether the page was read and the model answered"`
	Data     any          `json:"data" jsonschema:"Null unless it matches the schema"`
	Valid    bool         `json:"valid" jsonschema:"Whether the answer matches the schema"`
	Problems []string     `json:"problems" jsonschema:"What does not match"`
	Page     Result       `json:"page"`
	Usage    ExtractUsage `json:"usage"`
	Error    *Error       `json:"error"`
}

// ExtractUsage is what the model used.
type ExtractUsage struct {
	Provider     string `json:"provider,omitempty"`
	Model        string `json:"model,omitempty"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
}
