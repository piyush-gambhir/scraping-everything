package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

func connect(t *testing.T, c scrape.Config) (*mcp.ClientSession, string) {
	t.Helper()
	web := httptest.NewServer(testnet.Page(`<h1>Bakery</h1><p>We bake bread every morning.</p><a href="/two">two</a><footer>Call 0113</footer>`))
	t.Cleanup(web.Close)
	u, _ := url.Parse(web.URL)
	c.AllowPrivateNetworks, c.AllowedPorts = true, append(c.AllowedPorts, netip.MustParseAddrPort(u.Host).Port())
	scraper, err := scrape.New(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scraper.Close)
	here, there := mcp.NewInMemoryTransports()
	if _, err := New(scraper, "test", c.Provider()).Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session, web.URL
}

func call(t *testing.T, s *mcp.ClientSession, tool string, arguments map[string]any) (string, bool) {
	t.Helper()
	r, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	return r.Content[0].(*mcp.TextContent).Text, r.IsError
}

func TestTools(t *testing.T) {
	s, site := connect(t, scrape.Config{})
	for _, tc := range []struct {
		tool      string
		arguments map[string]any
		failed    bool
		want      string
	}{
		{"scrape", map[string]any{"url": site}, false, `# Bakery\n\nWe bake`},
		{"scrape", map[string]any{"url": site, "full_page": true, "formats": []string{"text"}}, false, `Call 0113`},
		{"scrape", map[string]any{"url": site, "max_characters": 5}, false, `"markdown":"# Bak"`},
		{"scrape", map[string]any{"url": "http://169.254.169.254/"}, true, `address_not_allowed`},
		{"scrape", map[string]any{"url": site, "formats": []string{"pdf"}}, true, `pdf`},
		{"map", map[string]any{"url": site}, false, site + "/two"},
		{"crawl", map[string]any{"url": site, "limit": 2}, false, `"summary":{"pages":2`},
		{"crawl", map[string]any{"url": site, "limit": 500}, true, `50`},
	} {
		got, failed := call(t, s, tc.tool, tc.arguments)
		if failed != tc.failed || !strings.Contains(got, tc.want) {
			t.Errorf("%s %v: failed %v, got %s", tc.tool, tc.arguments, failed, got)
		}
	}
}

func TestExtractNeedsAProvider(t *testing.T) {
	for name, tc := range map[string]struct {
		config scrape.Config
		want   bool
	}{
		"nothing":                {scrape.Config{}, false},
		"anthropic":              {scrape.Config{AnthropicAPIKey: "k"}, true},
		"openai":                 {scrape.Config{OpenAIAPIKey: "k", LLMModel: "m"}, true},
		"openai without a model": {scrape.Config{OpenAIAPIKey: "k"}, false},
		"compatible":             {scrape.Config{LLMBaseURL: "http://127.0.0.1:1/v1", LLMModel: "m"}, true},
	} {
		s, _ := connect(t, tc.config)
		list, err := s.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.ContainsFunc(list.Tools, func(tool *mcp.Tool) bool { return tool.Name == "extract" }); got != tc.want {
			t.Errorf("%s: extract is there: %v", name, got)
		}
	}
}

func TestExtractUsesTheProviderThatIsSetUp(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"c","model":"m","choices":[{"message":{"role":"assistant","content":"{\"name\":\"Bakery\"}"},"finish_reason":"stop"}]}`)
	}))
	defer model.Close()
	s, site := connect(t, scrape.Config{LLMBaseURL: model.URL, LLMModel: "m"})
	got, failed := call(t, s, "extract", map[string]any{"url": site, "schema": map[string]any{"type": "object"}})
	if failed || !strings.Contains(got, `"data":{"name":"Bakery"}`) || !strings.Contains(got, `"provider":"openai_compatible"`) {
		t.Errorf("got %s", got)
	}
}

// TestPagesOfAllKinds is about pages in doubt, whose content comes with the error, about PDF files, and about pages
// that the assistant has seen before.
func TestPagesOfAllKinds(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
		case "/":
			testnet.Page(`<h1>Bakery</h1><p>We bake bread every morning.</p><a href="/list.pdf">Prices</a>`)(w, r)
		case "/list.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Write(testnet.PDF("", testnet.PDFText(50, 700, 10, "Rye 4.20")))
		case "/doubt":
			testnet.Page(`<title>Page not found</title><h1>Page not found</h1><p>Our error page has a poem.</p>`)(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer web.Close()
	u, _ := url.Parse(web.URL)
	s, _ := connect(t, scrape.Config{AllowedPorts: []uint16{netip.MustParseAddrPort(u.Host).Port()}})
	first, _ := call(t, s, "scrape", map[string]any{"url": web.URL})
	_, hash, _ := strings.Cut(first, `"content_hash":"`)
	hash, _, _ = strings.Cut(hash, `"`)
	for _, tc := range []struct {
		tool      string
		arguments map[string]any
		failed    bool
		want      []string
	}{
		{"scrape", map[string]any{"url": web.URL + "/doubt"}, false, []string{`"ok":false`, `"not_found_page"`, "a poem"}},
		{"scrape", map[string]any{"url": web.URL + "/none"}, true, []string{"http_error"}},
		{"scrape", map[string]any{"url": web.URL + "/list.pdf"}, false, []string{"Rye 4.20"}},
		{"scrape", map[string]any{"url": web.URL, "if_hash": hash}, false, []string{`"unchanged":true`}},
		{"crawl", map[string]any{"url": web.URL, "include_pdfs": true}, false, []string{"Rye 4.20", `"pages":2`}},
		{"crawl", map[string]any{"url": web.URL}, false, []string{`"pages":1`}},
	} {
		got, failed := call(t, s, tc.tool, tc.arguments)
		for _, want := range tc.want {
			if failed != tc.failed || !strings.Contains(got, want) {
				t.Errorf("%s %v: failed %v, no %s in %s", tc.tool, tc.arguments, failed, want, got)
			}
		}
	}
}

type depthReader struct {
	*scrape.Scraper
	depth chan int
}

func (r *depthReader) Crawl(_ context.Context, req scrape.CrawlRequest, _ func(scrape.CrawlResult) error) (*scrape.CrawlSummary, error) {
	r.depth <- req.MaxDepth
	return &scrape.CrawlSummary{}, nil
}

func TestZeroDepth(t *testing.T) {
	reader := &depthReader{depth: make(chan int, 1)}
	here, there := mcp.NewInMemoryTransports()
	if _, err := New(reader, "test", "").Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	args := map[string]any{"url": "https://a.example/"}
	for _, want := range []int{2, 0} {
		if text, failed := call(t, client, "crawl", args); failed {
			t.Fatal(text)
		}
		if got := <-reader.depth; got != want {
			t.Errorf("depth %d, want %d", got, want)
		}
		args["max_depth"] = 0
	}
}

func TestFramesUnlessToldNot(t *testing.T) {
	no := false
	if !(scrapeInput{}).request().Frames || (scrapeInput{Frames: &no}).request().Frames {
		t.Error("frames is not what was asked for")
	}
}
