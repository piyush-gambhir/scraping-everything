package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// newAPI serves the API over a scraper that may read a site on this machine.
func newAPI(t *testing.T, token string, maxRequests int, site http.Handler) (api *httptest.Server, siteURL string, s *Server) {
	t.Helper()
	web := httptest.NewServer(site)
	t.Cleanup(web.Close)
	u, _ := url.Parse(web.URL)
	scraper, err := scrape.New(scrape.Config{AllowPrivateNetworks: true, AllowedPorts: []uint16{netip.MustParseAddrPort(u.Host).Port()}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scraper.Close)
	s = New(scraper, token, maxRequests)
	api = httptest.NewServer(s.Handler())
	t.Cleanup(api.Close)
	return api, web.URL, s
}

const text = `<title>T</title><h1>Bakery</h1><p>We bake bread every morning from six, and sell it until it is gone.</p><a href="/next">next</a>`

func post(t *testing.T, api *httptest.Server, path, body string, header ...string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, api.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			req.Host = header[i+1]
		}
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, string(raw)
}

func lines(t *testing.T, body string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(body) {
		var v map[string]any
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		out = append(out, v)
	}
	return out
}

func TestEndpoints(t *testing.T) {
	api, site, _ := newAPI(t, "", 4, testnet.Page(text))

	resp, body := post(t, api, "/v1/scrape", `{"url":"`+site+`","formats":["markdown","links","tables"]}`)
	got := lines(t, body)[0]
	if resp.StatusCode != 200 || got["ok"] != true || got["error"] != nil || !strings.HasPrefix(got["markdown"].(string), "# Bakery") {
		t.Errorf("%d %s", resp.StatusCode, body)
	}
	if _, ok := got["tables"].([]any); !ok || got["metadata"] != nil {
		t.Errorf("formats: %s", body)
	}

	resp, body = post(t, api, "/v1/scrape", `{"url":"http://169.254.169.254/"}`)
	if e, _ := lines(t, body)[0]["error"].(map[string]any); resp.StatusCode != 200 || e["code"] != "address_not_allowed" || e["retryable"] != false {
		t.Errorf("%d %s", resp.StatusCode, body)
	}

	_, body = post(t, api, "/v1/map", `{"url":"`+site+`"}`)
	if got := lines(t, body)[0]; got["ok"] != true || len(got["urls"].([]any)) != 2 {
		t.Errorf("map: %s", body)
	}

	resp, body = post(t, api, "/v1/crawl", `{"url":"`+site+`","limit":5}`)
	got3 := lines(t, body)
	if resp.Header.Get("Content-Type") != "application/x-ndjson" || len(got3) != 3 || got3[1]["depth"] != 1.0 {
		t.Fatalf("crawl: %s", body)
	}
	if sum := got3[2]["summary"].(map[string]any); sum["pages"] != 2.0 || sum["ok"] != 2.0 {
		t.Errorf("crawl summary: %v", sum)
	}

	_, body = post(t, api, "/v1/batch", `{"urls":["`+site+`/a","`+site+`/b"],"formats":["text"]}`)
	if got := lines(t, body); len(got) != 2 || got[0]["index"].(float64)+got[1]["index"].(float64) != 1 {
		t.Errorf("batch: %s", body)
	}

	// Without a key the page is read and the reason is given.
	_, body = post(t, api, "/v1/extract", `{"url":"`+site+`","schema":{"type":"object"}}`)
	if got := lines(t, body)[0]; got["ok"] != false || got["valid"] != false || got["page"].(map[string]any)["ok"] != true || got["error"].(map[string]any)["code"] != "model_unavailable" {
		t.Errorf("extract: %s", body)
	}

	for path, want := range map[string]string{"/healthz": "ok", "/readyz": "ok", "/openapi.json": `"openapi"`, "/metrics": `scrape_reads_total{outcome="ok"}`} {
		resp, err := http.Get(api.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(raw), want) {
			t.Errorf("%s: %d %s", path, resp.StatusCode, raw)
		}
	}
}

func TestMalformedCrawlURL(t *testing.T) {
	s := New(nil, "", 1)
	got, err := s.Invoke(t.Context(), Invocation{Path: "/v1/crawl", Body: json.RawMessage(`{"url":"https://a.example/%zz"}`)})
	if err != nil || !strings.Contains(string(got), `"status":400`) || !strings.Contains(string(got), "invalid_request") {
		t.Fatalf("got %s, %v", got, err)
	}
}

func TestBadRequests(t *testing.T) {
	api, _, _ := newAPI(t, "", 4, testnet.Page(text))
	for name, tc := range map[string]struct {
		path, body string
		status     int
		message    string
	}{
		"unknown field":   {"/v1/scrape", `{"url":"http://a.example","rendr":"auto"}`, 400, "rendr"},
		"wrong type":      {"/v1/scrape", `{"url":1}`, 400, ""},
		"not json":        {"/v1/scrape", `url=x`, 400, ""},
		"two values":      {"/v1/scrape", `{"url":"http://a.example"}{}`, 400, "after"},
		"no url":          {"/v1/scrape", `{}`, 400, "url"},
		"format":          {"/v1/scrape", `{"url":"http://a.example","formats":["pdf"]}`, 400, "pdf"},
		"header":          {"/v1/scrape", `{"url":"http://a.example","headers":{"X":"a\r\nHost: b"}}`, 400, "headers"},
		"url in a batch":  {"/v1/batch", `{"url":"http://a.example","urls":["http://a.example"]}`, 400, "url"},
		"empty batch":     {"/v1/batch", `{"urls":[]}`, 400, "urls"},
		"crawl limit":     {"/v1/crawl", `{"url":"http://a.example","limit":0}`, 400, "limit"},
		"map limit":       {"/v1/map", `{"url":"http://a.example","limit":-1}`, 400, "limit"},
		"no schema":       {"/v1/extract", `{"url":"http://a.example"}`, 400, "schema"},
		"base url sneaks": {"/v1/extract", `{"url":"http://a.example","schema":{},"base_url":"http://evil.example"}`, 400, "base_url"},
		"huge":            {"/v1/scrape", `{"url":"` + strings.Repeat("a", 5<<20) + `"}`, 413, ""},
		"unknown path":    {"/v1/nothing", `{}`, 404, ""},
	} {
		resp, body := post(t, api, tc.path, tc.body)
		if resp.StatusCode != tc.status || !strings.Contains(body, tc.message) {
			t.Errorf("%s: %d %s", name, resp.StatusCode, body)
		}
		if tc.status == 400 && lines(t, body)[0]["error"].(map[string]any)["code"] != "invalid_request" {
			t.Errorf("%s: %s", name, body)
		}
	}
	if resp, _ := post(t, api, "/v1/scrape", `{}`, "Content-Type", "text/plain"); resp.StatusCode != 415 {
		t.Errorf("text/plain gave %d", resp.StatusCode)
	}
}

func TestToken(t *testing.T) {
	api, site, _ := newAPI(t, "s3cret", 4, testnet.Page(text))
	body := `{"url":"` + site + `"}`
	for header, want := range map[string]int{"": 401, "Bearer wrong": 401, "s3cret": 401, "Bearer s3cret": 200} {
		resp, answer := post(t, api, "/v1/scrape", body, "Authorization", header, "Host", "scrape.internal")
		if resp.StatusCode != want {
			t.Errorf("%q: %d", header, resp.StatusCode)
		}
		if strings.Contains(answer, "s3cret") {
			t.Error("the answer shows the token")
		}
	}
	if resp, err := http.Get(api.URL + "/metrics"); err != nil || resp.StatusCode != 401 {
		t.Errorf("metrics without a token: %v %v", resp, err)
	}
}

func TestWithoutATokenOnlyLoopbackNames(t *testing.T) {
	api, site, _ := newAPI(t, "", 4, testnet.Page(text))
	for host, want := range map[string]int{"localhost:8080": 200, "127.0.0.1": 200, "[::1]:80": 200, "evil.example": 403, "127.0.0.1.evil.example": 403} {
		if resp, _ := post(t, api, "/v1/scrape", `{"url":"`+site+`"}`, "Host", host); resp.StatusCode != want {
			t.Errorf("%s: %d", host, resp.StatusCode)
		}
	}
}

func TestTooBusy(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	api, site, _ := newAPI(t, "", 1, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/robots.txt" {
			entered <- struct{}{}
			<-release
		}
		testnet.Page(text)(w, r)
	}))
	done := make(chan int)
	go func() {
		resp, _ := post(t, api, "/v1/scrape", `{"url":"`+site+`"}`)
		done <- resp.StatusCode
	}()
	<-entered
	resp, body := post(t, api, "/v1/scrape", `{"url":"`+site+`"}`)
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" || !strings.Contains(body, "too_busy") {
		t.Errorf("%d %s", resp.StatusCode, body)
	}
	if resp, _ := http.Get(api.URL + "/readyz"); resp.StatusCode != 503 {
		t.Errorf("readyz: %d", resp.StatusCode)
	}
	close(release)
	if got := <-done; got != 200 {
		t.Errorf("the first request got %d", got)
	}
}

func TestStreamStopsWhenTheCallerLeaves(t *testing.T) {
	gone := make(chan struct{})
	api, site, s := newAPI(t, "", 4, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			close(gone)
			return
		}
		testnet.Page(text)(w, r)
	}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, api.URL+"/v1/batch", strings.NewReader(`{"urls":["`+site+`/fast","`+site+`/slow"]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	// The first line arrives while the second page is still being read.
	if line, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil || !strings.Contains(line, `"index":0`) {
		t.Fatalf("%q, %v", line, err)
	}
	time.Sleep(400 * time.Millisecond) // the pacer lets the second page start
	cancel()
	resp.Body.Close()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Error("the engine went on reading")
	}
	for deadline := time.Now().Add(5 * time.Second); s.reader.Active() > 0 || len(s.places) > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the request still holds its place")
		}
	}
}

func TestInvoke(t *testing.T) {
	big := strings.Repeat("bread ", 200_000)
	_, site, s := newAPI(t, "s3cret", 4, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			testnet.Page("<p>%s", big)(w, r)
			return
		}
		testnet.Page(text)(w, r)
	}))
	call := func(path, body string) any {
		t.Helper()
		raw, err := s.Invoke(t.Context(), Invocation{Path: path, Body: json.RawMessage(body)})
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		return v
	}
	if got := call("/v1/scrape", `{"url":"`+site+`"}`).(map[string]any); got["ok"] != true {
		t.Errorf("got %v", got)
	}
	if got := call("/v1/crawl", `{"url":"`+site+`"}`).([]any); len(got) != 3 || got[2].(map[string]any)["summary"] == nil {
		t.Errorf("got %v", got)
	}
	for _, tc := range []struct {
		path, body, code string
		status           float64
	}{
		{"/v1/scrape", `{"url":""}`, "invalid_request", 400},
		{"/v1/scrape", ``, "invalid_request", 400},
		{"/metrics", `{}`, "not_found", 404},
		{"/v1/batch", `{"urls":["` + strings.Join(slices.Repeat([]string{site + "/big"}, 8), `","`) + `"]}`, "too_large", 413},
	} {
		got, ok := call(tc.path, tc.body).(map[string]any)
		if !ok || got["status"] != tc.status || got["error"].(map[string]any)["code"] != tc.code {
			t.Errorf("%s %.40s: got %v", tc.path, tc.body, got)
		}
	}
}

var update = flag.Bool("update", false, "rewrite openapi.json")

func TestOpenAPI(t *testing.T) {
	const file = "../../openapi.json"
	if *update {
		if err := os.WriteFile(file, OpenAPI(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	committed, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(committed) != string(OpenAPI()) {
		t.Error("openapi.json does not match the Go types. Run: go test ./internal/server -run TestOpenAPI -update")
	}

	var doc struct {
		Paths      map[string]map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]*jsonschema.Schema `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(committed, &doc); err != nil {
		t.Fatal(err)
	}
	// Every described route exists, and every /v1 route is described.
	s := New(nil, "", 1)
	for path, methods := range doc.Paths {
		for method := range methods {
			r := httptest.NewRequest(strings.ToUpper(method), path, nil)
			mux := s.api
			if !strings.HasPrefix(path, "/v1/") {
				mux = http.NewServeMux()
				mux.Handle("/", s.Handler())
				w := httptest.NewRecorder()
				if path != "/metrics" {
					s.Handler().ServeHTTP(w, r)
				}
				if w.Code == http.StatusNotFound {
					t.Errorf("%s %s does not exist", method, path)
				}
				continue
			}
			if _, pattern := mux.Handler(r); pattern == "" {
				t.Errorf("%s %s does not exist", method, path)
			}
		}
	}

	// A real answer matches its description.
	api, site, _ := newAPI(t, "", 4, testnet.Page(text+`<table><tr><th>a<td>b</table><form><input name=q></form><img src=/x.png><script type="application/ld+json">{"@type":"Bakery"}</script>`))
	for name, request := range map[string][2]string{
		"Result":      {"/v1/scrape", `{"url":"` + site + `","formats":["markdown","text","html","raw_html","links","images","metadata","structured_data","forms","tables"],"selectors":{"h":"h1"}}`},
		"MapResult":   {"/v1/map", `{"url":"` + site + `"}`},
		"BatchResult": {"/v1/batch", `{"urls":["http://127.0.0.1:1/"]}`},
		"CrawlResult": {"/v1/crawl", `{"url":"` + site + `","limit":1}`},
	} {
		_, body := post(t, api, request[0], request[1])
		resolved, err := doc.Components.Schemas[name].Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := resolved.Validate(lines(t, body)[0]); err != nil {
			t.Errorf("%s: %v\n%s", name, err, body)
		}
	}
}

func TestLimitsOfTheRecorder(t *testing.T) {
	w := &recorder{}
	if _, err := w.Write(make([]byte, maxInvocation)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); !errors.Is(err, errFull) || !w.full {
		t.Errorf("got %v", err)
	}
}

// TestMissingBodies promises a body that never comes. The caller has to be let go, whoever it is.
func TestMissingBodies(t *testing.T) {
	_, _, s := newAPI(t, "secret", 4, testnet.Page(text))
	s.bodyTime = 300 * time.Millisecond
	api := httptest.NewServer(s.Handler())
	defer api.Close()
	for _, head := range []string{
		"POST /v1/scrape HTTP/1.1", "GET /healthz HTTP/1.1", "POST /nothing HTTP/1.1", "GET /metrics HTTP/1.1",
		"POST /v1/scrape HTTP/1.1\r\nAuthorization: Bearer secret\r\nContent-Type: application/json",
		"POST /v1/scrape HTTP/1.1\r\nAuthorization: Bearer secret",
	} {
		conn, err := net.Dial("tcp", api.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(conn, head+"\r\nHost: localhost\r\nContent-Length: 100\r\n\r\n")
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadAll(conn); err != nil {
			t.Errorf("%q still holds a connection: %v", head, err)
		}
		conn.Close()
	}
}

// TestSlowReadsOutliveTheBodyLimit makes sure that the limit is only for the body.
func TestSlowReadsOutliveTheBodyLimit(t *testing.T) {
	_, site, s := newAPI(t, "", 4, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(700 * time.Millisecond)
		testnet.Page(text)(w, r)
	}))
	s.bodyTime = 300 * time.Millisecond
	api := httptest.NewServer(s.Handler())
	defer api.Close()
	if _, body := post(t, api, "/v1/scrape", `{"url":"`+site+`"}`); !strings.Contains(body, `"ok":true`) {
		t.Errorf("got %s", body)
	}
}

// TestCallersWhoDoNotRead asks again and again and never takes an answer.
func TestCallersWhoDoNotRead(t *testing.T) {
	_, site, s := newAPI(t, "", 4, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(700 * time.Millisecond) // longer than an answer may take
		testnet.Page("%s", text+"<p>"+strings.Repeat("word ", 800_000))(w, r)
	}))
	s.answerTime = 500 * time.Millisecond
	api := httptest.NewUnstartedServer(s.Handler())
	closed := make(chan bool, 10)
	api.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed <- true
		}
	}
	api.Start()
	defer api.Close()
	scrape := `{"url":"` + site + `/"}`
	for name, tc := range map[string]struct {
		request string
		times   int
	}{
		"openapi.json": {"GET /openapi.json HTTP/1.1\r\nHost: localhost\r\n\r\n", 2000},
		"scrape":       {fmt.Sprintf("POST /v1/scrape HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", len(scrape), scrape), 4},
	} {
		conn, err := net.Dial("tcp", api.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		conn.(*net.TCPConn).SetReadBuffer(4 << 10)
		go io.WriteString(conn, strings.Repeat(tc.request, tc.times))
		begun := time.Now()
		select {
		case <-closed:
			t.Logf("%s: closed after %v", name, time.Since(begun))
		case <-time.After(15 * time.Second):
			t.Errorf("%s: the connection is still held, with %d places", name, len(s.places))
		}
		conn.Close()
	}
	if resp, body := post(t, api, "/v1/scrape", scrape); resp.StatusCode != 200 || !strings.Contains(body, `"ok":true`) {
		t.Errorf("a slow page gave %d, %.200s", resp.StatusCode, body)
	}
}
