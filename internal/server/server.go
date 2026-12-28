// Package server is the HTTP API. The Lambda function answers through it too.
package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

const (
	// maxBody is enough for a batch of 1000 long addresses.
	maxBody  = 4 << 20
	bodyTime = 30 * time.Second
	// answerTime is how long a caller may take to accept an answer, or one line of a stream.
	answerTime = 30 * time.Second
)

// Reader is the part of scrape.Scraper that the API and the MCP server need.
type Reader interface {
	Scrape(ctx context.Context, req scrape.Request) (*scrape.Result, error)
	ScrapeFunc(ctx context.Context, req scrape.Request, use func(*scrape.Result)) error
	Extract(ctx context.Context, req scrape.ExtractRequest) (*scrape.ExtractResult, error)
	ExtractFunc(ctx context.Context, req scrape.ExtractRequest, use func(*scrape.ExtractResult)) error
	Map(ctx context.Context, req scrape.MapRequest) (*scrape.MapResult, error)
	MapFunc(ctx context.Context, req scrape.MapRequest, use func(*scrape.MapResult)) error
	Crawl(ctx context.Context, req scrape.CrawlRequest, emit func(scrape.CrawlResult) error) (*scrape.CrawlSummary, error)
	Batch(ctx context.Context, req scrape.BatchRequest, emit func(scrape.BatchResult) error) error
	ProxyBytes() int64
	Active() int
}

// Server answers requests.
type Server struct {
	reader  Reader
	token   string
	places  chan struct{}
	closing atomic.Bool
	metrics metrics
	api     *http.ServeMux
	// bodyTime is how long a caller may take to send a request, and answerTime to accept an answer.
	bodyTime, answerTime time.Duration
}

// New makes a server that works on at most maxRequests requests at once. An empty token means that
// none is asked for.
func New(reader Reader, token string, maxRequests int) *Server {
	s := &Server{reader: reader, token: token, places: make(chan struct{}, maxRequests), api: http.NewServeMux(), bodyTime: bodyTime, answerTime: answerTime}
	s.api.HandleFunc("POST /v1/scrape", s.scrape)
	s.api.HandleFunc("POST /v1/extract", s.extract)
	s.api.HandleFunc("POST /v1/map", s.mapSite)
	s.api.HandleFunc("POST /v1/crawl", s.crawl)
	s.api.HandleFunc("POST /v1/batch", s.batch)
	return s
}

// Handler is the whole API, with its checks on who is asking.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/", s.guard(s.limit(s.api)))
	mux.Handle("GET /metrics", s.guard(http.HandlerFunc(s.writeMetrics)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if s.closing.Load() || len(s.places) == cap(s.places) {
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "busy\n")
			return
		}
		io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(OpenAPI())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		refuse(w, http.StatusNotFound, "not_found", "there is nothing here")
	})
	return s.timeCaller(mux)
}

// timeCaller bounds the time for the whole request to arrive, and for the answer to be accepted. Go waits
// for the rest of a body even after a refusal, so this comes before every check. decode ends the first when
// it has read the body. The second starts again with every write.
func (s *Server) timeCaller(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		control := http.NewResponseController(w)
		if r.ContentLength != 0 {
			control.SetReadDeadline(time.Now().Add(s.bodyTime))
		}
		control.SetWriteDeadline(time.Now().Add(s.answerTime))
		next.ServeHTTP(&timed{ResponseWriter: w, control: control, time: s.answerTime}, r)
	})
}

// timed gives the caller a fixed time for everything that is written at once. What Go still holds when the
// answer is over has the time of the last write.
type timed struct {
	http.ResponseWriter
	control *http.ResponseController
	time    time.Duration
}

func (t *timed) Write(b []byte) (int, error) {
	t.control.SetWriteDeadline(time.Now().Add(t.time))
	return t.ResponseWriter.Write(b)
}

func (t *timed) Unwrap() http.ResponseWriter { return t.ResponseWriter }

// Drain makes /readyz say no, so that a load balancer sends new work elsewhere.
func (s *Server) Drain() { s.closing.Store(true) }

func (s *Server) guard(next http.Handler) http.Handler {
	want := sha256.Sum256([]byte("Bearer " + s.token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.token != "" {
			got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
			if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				refuse(w, http.StatusUnauthorized, "unauthorized", "send the token as Authorization: Bearer")
				return
			}
		} else if !isLoopback(r.Host) {
			// A website can point its own name at 127.0.0.1 and so reach a server without a token
			// from the visitor's browser. The name gives it away.
			refuse(w, http.StatusForbidden, "forbidden", "without a token, use localhost or a loopback address")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && addr.Unmap().IsLoopback()
}

func (s *Server) limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case s.places <- struct{}{}:
			defer func() { <-s.places }()
			next.ServeHTTP(w, r)
		default:
			s.metrics.busy.Add(1)
			w.Header().Set("Retry-After", "2")
			refuse(w, http.StatusTooManyRequests, "too_busy", "too much work at the moment")
		}
	})
}

// refuse answers a request that was not carried out.
func refuse(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]any{"error": Refusal{Code: code, Message: message, Retryable: status == http.StatusTooManyRequests}})
}

// Refusal says why a request was not carried out.
type Refusal struct {
	Code      string `json:"code" jsonschema:"invalid_request, unauthorized, forbidden, not_found, too_busy or too_large"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := encode(w, body); err != nil {
		slog.Debug("the caller left", "error", err)
	}
}

func encode(w io.Writer, value any) error {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	return e.Encode(value)
}

// decode reads the body over the defaults in value. It answers the caller itself when it fails.
func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
		refuse(w, http.StatusUnsupportedMediaType, "invalid_request", "send application/json")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields()
	err := d.Decode(value)
	if err == nil {
		if _, more := d.Token(); more == io.EOF {
			// The work may take as long as it needs, and Go goes on listening for the caller to leave.
			http.NewResponseController(w).SetReadDeadline(time.Time{})
			return true
		}
		err = errors.New("there is something after the JSON value")
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		refuse(w, http.StatusRequestEntityTooLarge, "too_large", "the request is too large")
		return false
	}
	refuse(w, http.StatusBadRequest, "invalid_request", strings.TrimPrefix(err.Error(), "json: "))
	return false
}

func badRequest(w http.ResponseWriter, err error) {
	refuse(w, http.StatusBadRequest, "invalid_request", err.Error())
}

func (s *Server) scrape(w http.ResponseWriter, r *http.Request) {
	req := scrape.NewRequest("")
	if !decode(w, r, &req) {
		return
	}
	if err := s.reader.ScrapeFunc(r.Context(), req, func(result *scrape.Result) {
		s.metrics.observe(result)
		reply(w, http.StatusOK, result)
	}); err != nil {
		badRequest(w, err)
	}
}

func (s *Server) extract(w http.ResponseWriter, r *http.Request) {
	req := scrape.NewExtractRequest("", nil)
	if !decode(w, r, &req) {
		return
	}
	if err := s.reader.ExtractFunc(r.Context(), req, func(result *scrape.ExtractResult) {
		s.metrics.observe(&result.Page)
		s.metrics.inputTokens.Add(result.Usage.InputTokens)
		s.metrics.outputTokens.Add(result.Usage.OutputTokens)
		reply(w, http.StatusOK, result)
	}); err != nil {
		badRequest(w, err)
	}
}

func (s *Server) mapSite(w http.ResponseWriter, r *http.Request) {
	req := scrape.NewMapRequest("")
	if !decode(w, r, &req) {
		return
	}
	if err := s.reader.MapFunc(r.Context(), req, func(result *scrape.MapResult) {
		reply(w, http.StatusOK, result)
	}); err != nil {
		badRequest(w, err)
	}
}

func (s *Server) crawl(w http.ResponseWriter, r *http.Request) {
	req := scrape.NewCrawlRequest("")
	if !decode(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		badRequest(w, err)
		return
	}
	line := stream(w)
	summary, err := s.reader.Crawl(r.Context(), req, func(result scrape.CrawlResult) error {
		s.metrics.observe(&result.Result)
		return line(result)
	})
	if err == nil {
		line(SummaryLine{Summary: *summary})
	}
}

// SummaryLine is the last line of a crawl.
type SummaryLine struct {
	Summary scrape.CrawlSummary `json:"summary"`
}

func (s *Server) batch(w http.ResponseWriter, r *http.Request) {
	req := scrape.BatchRequest{Options: scrape.DefaultOptions()}
	if !decode(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		badRequest(w, err)
		return
	}
	line := stream(w)
	s.reader.Batch(r.Context(), req, func(result scrape.BatchResult) error {
		s.metrics.observe(&result.Result)
		return line(result)
	})
}

// stream starts an answer with one JSON value per line. Its error stops the work.
func stream(w http.ResponseWriter) (line func(value any) error) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	control := http.NewResponseController(w)
	control.Flush()
	return func(value any) error {
		if err := encode(w, value); err != nil {
			return err
		}
		return control.Flush()
	}
}
