package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// maxInvocation stays under the 6 MB that Lambda allows for one answer.
const maxInvocation = 5_500_000

// Invocation is the event of a direct Lambda call: the path and body of an API request.
type Invocation struct {
	Path string          `json:"path"`
	Body json.RawMessage `json:"body"`
}

// Invoke answers a direct Lambda call. AWS has already checked who is asking. Streams come back as
// an array, and a refusal as {"status": ..., "error": ...}.
func (s *Server) Invoke(ctx context.Context, event Invocation) (json.RawMessage, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://lambda/", bytes.NewReader(event.Body))
	if err != nil {
		return nil, err
	}
	r.URL.Path = event.Path
	r.Header.Set("Content-Type", "application/json")
	w := &recorder{header: http.Header{}, status: http.StatusOK}
	if _, pattern := s.api.Handler(r); pattern == "" {
		refuse(w, http.StatusNotFound, "not_found", "path must be one of the /v1 endpoints")
	} else {
		s.api.ServeHTTP(w, r)
	}
	if w.full {
		status := http.StatusRequestEntityTooLarge
		w = &recorder{header: http.Header{}}
		refuse(w, status, "too_large", "the answer is larger than Lambda can return. Ask for fewer pages or formats")
	}
	body := bytes.TrimSpace(w.body.Bytes())
	switch {
	case w.status != http.StatusOK:
		var refusal struct {
			Status int             `json:"status"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(body, &refusal); err != nil {
			return nil, err
		}
		refusal.Status = w.status
		return json.Marshal(refusal)
	case strings.HasPrefix(w.header.Get("Content-Type"), "application/x-ndjson"):
		// JSON never holds a raw line break, so each one is the end of a value.
		body = append([]byte("["), bytes.ReplaceAll(body, []byte("\n"), []byte(","))...)
		return append(body, ']'), nil
	}
	return body, nil
}

// recorder keeps an answer in memory, up to the size that Lambda can return.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
	full   bool
}

var errFull = errors.New("the answer is too large")

func (r *recorder) Header() http.Header    { return r.header }
func (r *recorder) WriteHeader(status int) { r.status = status }
func (r *recorder) Flush()                 {}

func (r *recorder) Write(b []byte) (int, error) {
	if r.full = r.full || r.body.Len()+len(b) > maxInvocation; r.full {
		return 0, errFull
	}
	return r.body.Write(b)
}
