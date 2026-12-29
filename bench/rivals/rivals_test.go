package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
)

// What each tool answers for the same small page, shortened by hand.
func TestParse(t *testing.T) {
	links := []string{"https://a.example/x"}
	for name, tc := range map[string]struct {
		parse func([]byte) answer
		raw   string
		want  answer
	}{
		"ours":             {parseOurs, `{"ok":true,"status":200,"engine":"http","markdown":"Hi","links":[{"url":"https://a.example/x","text":"x"}]}`, answer{outcome: "ok", status: 200, engine: "http", markdown: "Hi", links: links}},
		"ours failed":      {parseOurs, `{"ok":false,"status":404,"error":{"code":"http_error"}}`, answer{outcome: "http_error", status: 404}},
		"crawl4ai":         {parseCrawl4AI, `{"success":true,"results":[{"success":true,"status_code":200,"html":"<p>","markdown":{"raw_markdown":"Hi","fit_markdown":""},"links":{"internal":[{"href":"https://a.example/x"}],"external":[]}}]}`, answer{outcome: "ok", status: 200, markdown: "Hi", links: links, html: "<p>"}},
		"crawl4ai failed":  {parseCrawl4AI, `{"success":true,"results":[{"success":false,"status_code":403,"error_message":"Blocked"}]}`, answer{outcome: "failed", status: 403}},
		"firecrawl":        {parseFirecrawl, `{"success":true,"data":{"markdown":"Hi","links":["https://a.example/x"],"metadata":{"statusCode":200}}}`, answer{outcome: "ok", status: 200, markdown: "Hi", links: links}},
		"firecrawl failed": {parseFirecrawl, `{"success":false,"code":"SCRAPE_TIMEOUT","error":"..."}`, answer{outcome: "scrape_timeout"}},
		"jina":             {parseJina, `{"code":200,"data":{"title":"T","content":"Hi","httpStatus":200}}`, answer{outcome: "ok", status: 200, markdown: "Hi", title: "T"}},
		"jina failed":      {parseJina, `{"code":422,"name":"AssertionFailureError","data":null}`, answer{outcome: "AssertionFailureError"}},
		"not JSON":         {parseJina, `<html>`, answer{}},
	} {
		got := tc.parse([]byte(tc.raw))
		if got.outcome != tc.want.outcome || got.status != tc.want.status || got.markdown != tc.want.markdown || got.title != tc.want.title ||
			got.engine != tc.want.engine || got.html != tc.want.html || !slices.Equal(got.links, tc.want.links) {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestAsk(t *testing.T) {
	var sent string
	reply, status := "", 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		sent = string(raw)
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.ParseUint(u.Port(), 10, 16)
	all := tools(nil)
	try := func(name string) answer {
		for _, tool := range all {
			for _, m := range tool.modes {
				if tool.named(m) == name {
					tool.url, tool.way = server.URL, inside(uint16(port))
					a, took := tool.ask(context.Background(), m, "https://a.example/")
					if took.took <= 0 {
						t.Error("took no time")
					}
					return a
				}
			}
		}
		t.Fatal(name)
		return answer{}
	}
	reply = `{"success":true,"data":{"markdown":"Gone","metadata":{"statusCode":404}}}`
	if a := try("firecrawl default"); a.outcome != "status_404" || !strings.Contains(sent, `"url":"https://a.example/"`) || !strings.Contains(sent, `"proxy":"basic"`) {
		t.Errorf("got %+v for %s", a, sent)
	}
	reply = `{"results":[{"success":true,"status_code":200,"markdown":{"raw_markdown":"All","fit_markdown":""}}]}`
	if a := try("crawl4ai main"); a.outcome != "ok" || a.markdown != "" || !strings.Contains(sent, `"urls":["https://a.example/"]`) {
		t.Errorf("got %+v for %s", a, sent)
	}
	if a := try("crawl4ai default"); a.markdown != "All" {
		t.Errorf("got %+v for %s", a, sent)
	}
	reply, status = "oops", 500
	if a := try("ours auto"); a.outcome != "answer_500" {
		t.Errorf("got %+v", a)
	}
}

func TestNobodyPretends(t *testing.T) {
	for _, tool := range tools(nil) {
		for _, m := range tool.modes {
			for key := range m.body {
				if slices.Contains([]string{"browser_config", "actions", "profile", "country"}, key) {
					t.Errorf("%s sends %s", tool.named(m), key)
				}
			}
			for key := range m.header {
				if slices.Contains([]string{"X-Proxy", "X-Proxy-Url", "X-User-Agent", "Authorization"}, key) {
					t.Errorf("%s sends %s", tool.named(m), key)
				}
			}
		}
	}
}

func TestRobots(t *testing.T) {
	for body, want := range map[string]string{
		"":                                      "",
		"User-agent: *\nDisallow: /shop":        "closed by robots.txt",
		"User-agent: Crawl4AI\nDisallow: /":     "closed by robots.txt",
		"User-agent: SomebodyElse\nDisallow: /": "",
	} {
		r := &rules{fetched: true, status: 200, body: []byte(body)}
		if why, _ := r.closed(context.Background(), "https://a.example/shop/1"); why != want {
			t.Errorf("%q: %q", body, why)
		}
	}
	if why, _ := (&rules{fetched: true, status: 503}).closed(context.Background(), "https://a.example/"); why == "" {
		t.Error("robots.txt with an error must keep us away")
	}
}

const shop = `<body><header><a href=/>Bakery Home</a></header><nav>Bread Cakes Contact</nav>
<main><h1>Rye loaf</h1><p>Baked every morning</p><p>With sourdough</p><p>One kilogram</p><p>From our own oven</p><p>Never painted</p></main>
<footer>Imprint and privacy</footer><script>var x = "Rye loaf"</script></body>`

func testSite() *site {
	page := &seen{Status: 200, Blocks: []string{"Bakery Home", "Bread Cakes Contact", "Rye loaf", "Baked every morning", "With sourdough", "One kilogram", "From our own oven", "Imprint and privacy"}, Links: []string{"https://a.example/x"}}
	s := &site{Kind: "shop", URL: "https://a.example/rye", Reference: &reference{}, Reads: map[string]*read{}}
	const body = "# Rye loaf\n\nBaked every morning\n\nWith sourdough\n\nOne kilogram\n\nFrom our own oven\n"
	for _, name := range slices.Concat(whole, mains) {
		s.Reads[name] = &read{Outcome: "ok", MS: 1000, written: plainMarkdown(body, s.URL)}
	}
	s.Reads["ours auto"].written = plainMarkdown("Bakery Home\n\nBread Cakes Contact\n\n"+body+"\n[Imprint and privacy](x)", s.URL)
	s.Reads["jina main"].title, s.Reads["jina main"].written = "Rye loaf", plainMarkdown(strings.TrimPrefix(body, "# Rye loaf"), s.URL)
	s.Reads["crawl4ai main"].written = plainMarkdown("We use cookies", s.URL)
	s.Reads["firecrawl main"] = &read{Outcome: "timeout"}
	s.score(page, page, []string{"<p>no marks", shop})
	return s
}

func TestScore(t *testing.T) {
	s := testSite()
	if s.Main != 5 || s.Around != 3 {
		t.Fatalf("marked %d and %d", s.Main, s.Around)
	}
	if r := s.Reads["ours auto"]; r.Text != 1 || r.Links != 1 || *r.Around != 1 {
		t.Errorf("whole page: %+v", r)
	}
	if r := s.Reads["ours main"]; r.Text != 0.625 || *r.Main != 1 || *r.Around != 0 || r.Extra != 0 {
		t.Errorf("main content: %+v", r)
	}
	if r := s.Reads["jina main"]; *r.Main != 1 || r.Extra != 0 {
		t.Errorf("a title given apart: %+v", r)
	}
	if r := s.Reads["crawl4ai main"]; *r.Main != 0 || r.Extra != 1 {
		t.Errorf("clutter: %+v", r)
	}
	if v := shareOfMain(s, "firecrawl main"); v != 0 {
		t.Errorf("a failure is worth %v", v)
	}
}

func TestReport(t *testing.T) {
	aside, lost := testSite(), &site{URL: "https://b.example/", Out: "closed by robots.txt", Reads: map[string]*read{}}
	aside.Aside = true
	r := &report{Name: "test", Of: 9, Sites: []*site{testSite(), aside, lost}, Machine: map[string]*machine{"ours": {CPU: 6, Images: []image{{Size: 2e6, Disk: 5e6}}}}}
	out := r.markdown()
	if first, second := strings.Index(out, "## Kept aside: 1 pages"), strings.Index(out, "## Tuned on by us: 1 pages"); first < 0 || second < first {
		t.Error("the sites kept aside must come first")
	}
	for _, want := range []string{"3 of the 9 pages on the list were tried, and 2 are compared", "| ours auto | 100.0% | - |", "| b.example/ | closed by robots.txt |", "| ours | 2 | 5 | 0 | 0 | 0.00 | 1.00 | 0 |"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in %s", want, out)
		}
	}
}

func TestPick(t *testing.T) {
	sites, err := load("../score/sites.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	a, b := pick(sites, 15), pick(sites, 30)
	if len(a) != 15 || !slices.Equal(a, b[:15]) || len(pick(sites, 0)) != len(sites) {
		t.Error("a part is not always the same")
	}
}

func TestUsage(t *testing.T) {
	u := &usage{folders: []string{t.TempDir(), t.TempDir()}}
	for i, folder := range u.folders {
		for name, content := range map[string]string{"cpu.stat": "usage_usec 1500000\nuser_usec 1", "memory.current": strconv.Itoa(1000 * (i + 1)), "memory.stat": "anon 5\ninactive_file 100", "memory.events": "oom 9\noom_kill 1"} {
			if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if u.cpu() != 3 || u.memory() != 2800 || u.killed() != 2 {
		t.Errorf("got %v %v %v", u.cpu(), u.memory(), u.killed())
	}
	if s := (*usage)(nil).start()(); s.memory != 0 {
		t.Error("a hosted service has no memory here")
	}
	if watch([]string{"none"}) != nil {
		t.Error("a container that is not there")
	}
}

// The way to the containers is only for them.
func TestJinaStaysPublic(t *testing.T) {
	way := egress.Route{Guard: &netguard.Guard{}}.Transport()
	r, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:1/", nil)
	if _, err := way.RoundTrip(r); err == nil {
		t.Error("reached a private address")
	}
}
