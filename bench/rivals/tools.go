package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
)

// patience is how long anybody waits for one page. The tools that take a limit get 60 seconds.
const patience = 90 * time.Second

// tool is one program or service that reads pages.
type tool struct {
	name  string
	url   string
	token string
	way   *http.Transport
	modes []mode
	parse func(body []byte) answer
	// gap is the least time between the starts of two reads.
	gap time.Duration

	// A tool reads one page at a time, so that its processor time and memory belong to that page.
	busy sync.Mutex
	last time.Time
	use  *usage
}

// mode is one way to ask a tool for a page.
type mode struct {
	name string
	// main asks for the main content only.
	main bool
	// body is sent as JSON, with the address in it. Header is sent as it is.
	body   object
	header map[string]string
}

// answer is what a tool said, before any scoring.
type answer struct {
	outcome  string
	status   int
	engine   string
	markdown string
	// fit is the main content, when a tool gives it next to the whole page.
	fit string
	// title is given apart by Jina, which takes it out of the Markdown.
	title string
	links []string
	html  string
	// wait is how long the tool asks us to stay away.
	wait time.Duration
}

func (t *tool) named(m mode) string { return t.name + " " + m.name }

// tools are the four that are compared, with their settings. README.md says where each setting comes from.
func tools(tokens map[string]string) []*tool {
	markdownAndLinks := []string{"markdown", "links"}
	crawl4ai := func(params object) object {
		params["page_timeout"] = 60000
		return object{"crawler_config": object{"type": "CrawlerRunConfig", "params": params}}
	}
	firecrawl := func(settings object) object {
		maps.Copy(settings, object{"formats": markdownAndLinks, "proxy": "basic", "timeout": 60000})
		return settings
	}
	jina := func(header map[string]string) map[string]string {
		header["Accept"], header["X-No-Cache"], header["DNT"] = "application/json", "true", "1"
		return header
	}
	return []*tool{
		{name: "ours", url: "http://se-rivals-ours:8080/v1/scrape", token: tokens["ours"], way: inside(8080), parse: parseOurs, modes: []mode{
			{name: "auto", body: object{"formats": markdownAndLinks, "main_content": false, "timeout_ms": 60000}},
			{name: "always", body: object{"formats": markdownAndLinks, "main_content": false, "render": "always", "timeout_ms": 60000}},
			{name: "main", main: true, body: object{"formats": markdownAndLinks, "timeout_ms": 60000}},
		}},
		{name: "crawl4ai", url: "http://se-rivals-crawl4ai:11235/crawl", token: tokens["crawl4ai"], way: inside(11235), parse: parseCrawl4AI, modes: []mode{
			{name: "default", body: crawl4ai(object{})},
			{name: "patient", body: crawl4ai(object{"wait_until": "load", "delay_before_return_html": 3, "scan_full_page": true, "process_iframes": true, "flatten_shadow_dom": true})},
			{name: "main", main: true, body: crawl4ai(object{"markdown_generator": object{"type": "DefaultMarkdownGenerator", "params": object{
				"content_filter": object{"type": "PruningContentFilterLXML", "params": object{}}}}})},
		}},
		{name: "firecrawl", url: "http://se-rivals-firecrawl:3002/v2/scrape", way: inside(3002), parse: parseFirecrawl, modes: []mode{
			{name: "default", body: firecrawl(object{"onlyMainContent": false})},
			{name: "patient", body: firecrawl(object{"onlyMainContent": false, "waitFor": 2000})},
			{name: "main", main: true, body: firecrawl(object{"onlyMainContent": true})},
		}},
		// 20 reads a minute without a key.
		{name: "jina", url: "https://r.jina.ai/", way: egress.Route{Guard: &netguard.Guard{}}.Transport(), parse: parseJina, gap: 3300 * time.Millisecond, modes: []mode{
			{name: "auto", body: object{}, header: jina(map[string]string{"X-Respond-With": "markdown"})},
			{name: "browser", body: object{}, header: jina(map[string]string{"X-Respond-With": "markdown", "X-Engine": "browser", "X-Timeout": "30", "X-With-Shadow-Dom": "true"})},
			{name: "main", main: true, body: object{}, header: jina(map[string]string{})},
		}},
	}
}

// inside leads to a container on our own network, by one port.
func inside(port uint16) *http.Transport {
	return egress.Route{Guard: &netguard.Guard{AllowPrivate: true, Ports: []uint16{port}}}.Transport()
}

// warm waits until the tool has started and read a page. So none pays for its start in the comparison.
func (t *tool) warm(ctx context.Context) error {
	a := answer{}
	for range 100 {
		if a, _ = t.ask(ctx, t.modes[0], "https://example.com/"); a.outcome == "ok" && a.markdown != "" {
			log.Printf("%s is ready", t.name)
			return nil
		}
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return fmt.Errorf("%s does not start: %s", t.name, a.outcome)
}

// ask reads a page once. The time is ours: from the request to the last byte of the answer.
func (t *tool) ask(ctx context.Context, m mode, page string) (answer, spent) {
	t.busy.Lock()
	defer t.busy.Unlock()
	var a answer
	for range 4 {
		select {
		case <-time.After(time.Until(t.last.Add(t.gap))):
		case <-ctx.Done():
			return answer{outcome: notAsked}, spent{}
		}
		t.last = time.Now()
		stop := t.use.start()
		a = t.once(ctx, m, page)
		s := stop()
		// A limit of the service says nothing about the page.
		if a.wait == 0 {
			return a, s
		}
		t.last = time.Now().Add(min(a.wait, 2*time.Minute))
	}
	return answer{outcome: notAsked}, spent{}
}

func (t *tool) once(ctx context.Context, m mode, page string) answer {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	body := object{"url": page}
	if t.name == "crawl4ai" {
		body = object{"urls": []string{page}}
	}
	maps.Copy(body, m.body)
	raw, _ := json.Marshal(body)
	post, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, bytes.NewReader(raw))
	if err != nil {
		return answer{outcome: "no_answer"}
	}
	post.Header.Set("Content-Type", "application/json")
	if t.token != "" {
		post.Header.Set("Authorization", "Bearer "+t.token)
	}
	for key, value := range m.header {
		post.Header.Set(key, value)
	}
	resp, err := t.way.RoundTrip(post)
	if err != nil {
		return failed(ctx)
	}
	defer resp.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return failed(ctx)
	}
	if t.gap > 0 && resp.StatusCode == http.StatusTooManyRequests {
		seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return answer{outcome: notAsked, wait: time.Duration(max(seconds, 20)) * time.Second}
	}
	a := t.parse(raw)
	if m.main && t.name == "crawl4ai" {
		// Empty counts too: then its filter threw everything away.
		a.markdown = a.fit
	}
	switch {
	case a.outcome == "ok" && resp.StatusCode != http.StatusOK:
		a.outcome = fmt.Sprintf("answer_%d", resp.StatusCode)
	case a.outcome == "ok" && a.status >= 400:
		// A tool that hands over an error page and names its status has said that the page is not there.
		a.outcome = fmt.Sprintf("status_%d", a.status)
	case a.outcome == "":
		a.outcome = fmt.Sprintf("answer_%d", resp.StatusCode)
	}
	return a
}

func failed(ctx context.Context) answer {
	if ctx.Err() == context.DeadlineExceeded {
		return answer{outcome: "timeout"}
	}
	return answer{outcome: "no_answer"}
}

func parseOurs(raw []byte) answer {
	var r struct {
		OK       bool
		Status   int
		Engine   string
		Markdown string
		Links    []struct{ URL string }
		Error    *struct{ Code string }
	}
	if json.Unmarshal(raw, &r) != nil {
		return answer{}
	}
	a := answer{outcome: "ok", status: r.Status, engine: r.Engine, markdown: r.Markdown}
	if !r.OK {
		a.outcome = "failed"
		if r.Error != nil {
			a.outcome = r.Error.Code
		}
	}
	for _, l := range r.Links {
		a.links = append(a.links, l.URL)
	}
	return a
}

func parseCrawl4AI(raw []byte) answer {
	type links []struct{ Href string }
	var r struct {
		Results []struct {
			Success  bool
			Status   int             `json:"status_code"`
			HTML     string          `json:"html"`
			Markdown json.RawMessage `json:"markdown"`
			Links    struct{ Internal, External links }
		}
	}
	if json.Unmarshal(raw, &r) != nil || len(r.Results) == 0 {
		return answer{}
	}
	p := r.Results[0]
	a := answer{outcome: "ok", status: p.Status, html: p.HTML}
	if !p.Success {
		a.outcome = "failed"
	}
	var m struct {
		Raw string `json:"raw_markdown"`
		Fit string `json:"fit_markdown"`
	}
	json.Unmarshal(p.Markdown, &m)
	a.markdown, a.fit = m.Raw, m.Fit
	for _, l := range slices.Concat(p.Links.Internal, p.Links.External) {
		a.links = append(a.links, l.Href)
	}
	return a
}

func parseFirecrawl(raw []byte) answer {
	var r struct {
		Success bool
		Code    string
		Data    struct {
			Markdown string
			Links    []string
			Metadata struct{ StatusCode int }
		}
	}
	if json.Unmarshal(raw, &r) != nil {
		return answer{}
	}
	a := answer{outcome: "ok", status: r.Data.Metadata.StatusCode, markdown: r.Data.Markdown, links: r.Data.Links}
	if !r.Success {
		a.outcome = strings.ToLower(r.Code)
		if a.outcome == "" {
			a.outcome = "failed"
		}
	}
	return a
}

func parseJina(raw []byte) answer {
	var r struct {
		Code int
		Name string
		Data struct {
			Title, Content string
			HTTPStatus     int
		}
	}
	if json.Unmarshal(raw, &r) != nil {
		return answer{}
	}
	a := answer{outcome: "ok", status: r.Data.HTTPStatus, markdown: r.Data.Content, title: r.Data.Title}
	if r.Code != http.StatusOK {
		a.outcome = "failed"
		if r.Name != "" {
			a.outcome = r.Name
		}
	}
	return a
}
