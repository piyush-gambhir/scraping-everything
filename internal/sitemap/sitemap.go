// Package sitemap reads XML and plain text sitemaps.
package sitemap

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"io"
	"net/url"
	"strings"

	"golang.org/x/net/html/charset"
)

const (
	maxFiles = 50
	maxDepth = 3
	// MaxBytes is the largest sitemap that the standard allows, after unpacking.
	MaxBytes = 50 << 20
)

// Entry is one page of a sitemap.
type Entry struct {
	URL          string
	LastModified string
}

// Fetch downloads a sitemap file. It returns nil when there is none.
type Fetch func(ctx context.Context, u *url.URL) []byte

// Walk reads the sitemaps and the ones they point to. It calls found for each page until found
// returns false.
func Walk(ctx context.Context, start []string, fetch Fetch, found func(Entry) bool) {
	type file struct {
		url   string
		depth int
	}
	var queue []file
	for _, u := range start {
		queue = append(queue, file{u, 1})
	}
	seen := map[string]bool{}
	for len(queue) > 0 && len(seen) < maxFiles && ctx.Err() == nil {
		next := queue[0]
		queue = queue[1:]
		u, err := url.Parse(next.url)
		if err != nil || seen[next.url] {
			continue
		}
		seen[next.url] = true
		more := true
		parse(ctx, fetch(ctx, u), func(e Entry, isSitemap bool) bool {
			if !isSitemap {
				more = found(e)
				return more
			}
			if next.depth < maxDepth && len(queue) < maxFiles {
				queue = append(queue, file{e.URL, next.depth + 1})
			}
			return true
		})
		if !more {
			return
		}
	}
}

func parse(ctx context.Context, body []byte, yield func(e Entry, isSitemap bool) bool) {
	if bytes.HasPrefix(body, []byte{0x1f, 0x8b}) {
		z, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return
		}
		// A cut or broken file still gives the entries before the break.
		body, _ = io.ReadAll(io.LimitReader(z, MaxBytes))
	}
	if trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))); !bytes.HasPrefix(trimmed, []byte("<")) {
		parseText(trimmed, yield)
		return
	}
	d := xml.NewDecoder(untilDone{ctx, bytes.NewReader(body)})
	d.Strict = false
	d.CharsetReader = charset.NewReaderLabel
	for {
		token, err := d.Token()
		if err != nil {
			return
		}
		start, ok := token.(xml.StartElement)
		if !ok || (start.Name.Local != "url" && start.Name.Local != "sitemap") {
			continue
		}
		var item struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		}
		if err := d.DecodeElement(&item, &start); err != nil {
			return
		}
		e := Entry{URL: strings.TrimSpace(item.Loc), LastModified: strings.TrimSpace(item.LastMod)}
		if e.URL != "" && !yield(e, start.Name.Local == "sitemap") {
			return
		}
	}
}

func parseText(body []byte, yield func(Entry, bool) bool) {
	lines := bufio.NewScanner(bytes.NewReader(body))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if strings.HasPrefix(line, "http://") || strings.HasPrefix(line, "https://") {
			if !yield(Entry{URL: line}, false) {
				return
			}
		}
	}
}

// untilDone ends when the context does, because a long file takes seconds to read.
type untilDone struct {
	ctx context.Context
	r   io.Reader
}

func (u untilDone) Read(p []byte) (int, error) {
	if err := u.ctx.Err(); err != nil {
		return 0, err
	}
	return u.r.Read(p)
}
