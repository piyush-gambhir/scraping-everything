package server

import (
	"fmt"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// metrics are counters for Prometheus. They hold no addresses.
type metrics struct {
	busy, bytes, milliseconds, inputTokens, outputTokens atomic.Int64

	mu       sync.Mutex
	reads    map[string]int64 // by outcome
	attempts map[[2]string]int64
}

func (m *metrics) observe(r *scrape.Result) {
	m.bytes.Add(r.Usage.Bytes)
	m.milliseconds.Add(r.Usage.DurationMS)
	outcome := "ok"
	if r.Error != nil {
		outcome = string(r.Error.Code)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reads == nil {
		m.reads, m.attempts = map[string]int64{}, map[[2]string]int64{}
	}
	m.reads[outcome]++
	for _, a := range r.Attempts {
		m.attempts[[2]string{string(a.Engine), a.Outcome}]++
	}
}

func (s *Server) writeMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	m := &s.metrics
	single := func(name, kind, help string, value any) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n%s %v\n", name, help, name, kind, name, value)
	}
	var lines []string
	m.mu.Lock()
	for outcome, n := range m.reads {
		lines = append(lines, fmt.Sprintf("scrape_reads_total{outcome=%q} %d\n", outcome, n))
	}
	for key, n := range m.attempts {
		lines = append(lines, fmt.Sprintf("scrape_attempts_total{engine=%q,outcome=%q} %d\n", key[0], key[1], n))
	}
	m.mu.Unlock()
	sort.Strings(lines)
	fmt.Fprint(w, "# TYPE scrape_attempts_total counter\n# TYPE scrape_reads_total counter\n")
	for _, l := range lines {
		fmt.Fprint(w, l)
	}
	single("scrape_read_seconds_total", "counter", "Time spent on pages.", float64(m.milliseconds.Load())/1000)
	single("scrape_bytes_total", "counter", "Bytes downloaded for pages.", m.bytes.Load())
	single("scrape_proxy_bytes_total", "counter", "Bytes through the operator's proxy.", s.reader.ProxyBytes())
	single("scrape_model_input_tokens_total", "counter", "Tokens sent to models.", m.inputTokens.Load())
	single("scrape_model_output_tokens_total", "counter", "Tokens written by models.", m.outputTokens.Load())
	single("scrape_refused_busy_total", "counter", "Requests refused with 429.", m.busy.Load())
	single("scrape_active_reads", "gauge", "Pages being read now.", s.reader.Active())
}
