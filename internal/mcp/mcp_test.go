package mcp

import (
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

func connect(t *testing.T, withModel bool) (*mcp.ClientSession, string) {
	t.Helper()
	web := httptest.NewServer(testnet.Page(`<h1>Bakery</h1><p>We bake bread every morning.</p><a href="/two">two</a><footer>Call 0113</footer>`))
	t.Cleanup(web.Close)
	u, _ := url.Parse(web.URL)
	scraper, err := scrape.New(scrape.Config{AllowPrivateNetworks: true, AllowedPorts: []uint16{netip.MustParseAddrPort(u.Host).Port()}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scraper.Close)
	here, there := mcp.NewInMemoryTransports()
	if _, err := New(scraper, "test", withModel).Connect(t.Context(), there, nil); err != nil {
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
	s, site := connect(t, false)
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

func TestExtractNeedsAModel(t *testing.T) {
	for withModel, want := range map[bool][]string{false: {"crawl", "map", "scrape"}, true: {"crawl", "extract", "map", "scrape"}} {
		s, _ := connect(t, withModel)
		list, err := s.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range list.Tools {
			names = append(names, tool.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Errorf("got %v, want %v", names, want)
		}
	}
}
