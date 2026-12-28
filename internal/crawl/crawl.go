// Package crawl decides which links of a site to follow.
package crawl

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

// MaxPattern is the longest include or exclude pattern.
const MaxPattern = 500

// Scope says which addresses belong to a crawl or a map.
type Scope struct {
	site       string
	subdomains bool
	include    []*regexp.Regexp
	exclude    []*regexp.Regexp
}

// NewScope covers the site of start. With and without "www." is the same site.
func NewScope(start *url.URL, subdomains bool, include, exclude []string) *Scope {
	return &Scope{site: bare(start), subdomains: subdomains, include: compile(include), exclude: compile(exclude)}
}

func bare(u *url.URL) string {
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), "www.")
}

func compile(patterns []string) []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, p := range patterns {
		out = append(out, regexp.MustCompile("^"+strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*")+"$"))
	}
	return out
}

// Contains reports whether the address is on the site.
func (s *Scope) Contains(u *url.URL) bool {
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := bare(u)
	return host == s.site || s.subdomains && strings.HasSuffix(host, "."+s.site)
}

// files are not pages. Reading them would only waste the site's time.
var files = map[string]bool{}

func init() {
	for ext := range strings.FieldsSeq(`7z avi bmp css csv dmg doc docx eot epub exe gif gz ico iso jpeg jpg js mov mp3 mp4 mpeg ogg otf
		pdf png ppt pptx rar svg tar tgz tif tiff ttf wav webm webp woff woff2 xls xlsx zip`) {
		files["."+ext] = true
	}
}

// Follow reports whether a crawl should read the address.
func (s *Scope) Follow(u *url.URL) bool {
	if !s.Contains(u) || files[strings.ToLower(path.Ext(u.Path))] {
		return false
	}
	return (len(s.include) == 0 || matches(s.include, u)) && !matches(s.exclude, u)
}

// matches compares the path and query, or the whole address if the pattern starts with http.
func matches(patterns []*regexp.Regexp, u *url.URL) bool {
	target := u.EscapedPath()
	if u.RawQuery != "" {
		target += "?" + u.RawQuery
	}
	for _, p := range patterns {
		text := target
		if strings.HasPrefix(p.String(), "^http") {
			text = u.String()
		}
		if p.MatchString(text) {
			return true
		}
	}
	return false
}

// Normalize writes an address the way that two links to one page have in common.
func Normalize(u *url.URL) *url.URL {
	n := *u
	n.Fragment, n.RawFragment = "", ""
	n.Host = strings.ToLower(n.Host)
	if n.Scheme == "http" {
		n.Host = strings.TrimSuffix(n.Host, ":80")
	} else {
		n.Host = strings.TrimSuffix(n.Host, ":443")
	}
	if n.Path == "" {
		n.Path = "/"
	}
	if n.RawQuery != "" {
		var kept []string
		for part := range strings.SplitSeq(n.RawQuery, "&") {
			name, _, _ := strings.Cut(strings.ToLower(part), "=")
			if part != "" && !strings.HasPrefix(name, "utm_") && name != "gclid" && name != "fbclid" {
				kept = append(kept, part)
			}
		}
		n.RawQuery = strings.Join(kept, "&")
	}
	n.ForceQuery = false
	return &n
}

// Page is an address to read, and how many links away from the start it is.
type Page struct {
	URL   *url.URL
	Depth int
}

// Frontier is the queue of a crawl. It hands out each address once, nearest first.
type Frontier struct {
	Scope    *Scope
	MaxDepth int

	queue []Page
	seen  map[string]bool
	bytes int // the length of everything in seen
}

const (
	// maxQueue and MaxBytes bound the memory of a crawl on a site with endless links.
	maxQueue = 200_000
	MaxBytes = 32 << 20
	// MaxAddress is the longest address to follow or list.
	MaxAddress = 4000
)

// Start puts the first page in the queue, whatever the patterns say.
func (f *Frontier) Start(u *url.URL) {
	u = Normalize(u)
	f.seen = map[string]bool{u.String(): true}
	f.queue = []Page{{URL: u}}
}

// Seen marks an address as read, for example where a redirect ended.
func (f *Frontier) Seen(u *url.URL) { f.seen[Normalize(u).String()] = true }

// Add queues the links of a page.
func (f *Frontier) Add(from Page, links []string) {
	if from.Depth >= f.MaxDepth {
		return
	}
	for _, raw := range links {
		u, err := url.Parse(raw)
		if len(raw) > MaxAddress || err != nil || !f.Scope.Follow(u) {
			continue
		}
		u = Normalize(u)
		if key := u.String(); !f.seen[key] && len(f.seen) < maxQueue && f.bytes+len(key) <= MaxBytes {
			f.seen[key] = true
			f.bytes += len(key)
			f.queue = append(f.queue, Page{URL: u, Depth: from.Depth + 1})
		}
	}
}

// Next takes an address from the queue.
func (f *Frontier) Next() (Page, bool) {
	if len(f.queue) == 0 {
		return Page{}, false
	}
	next := f.queue[0]
	f.queue = f.queue[1:]
	return next, true
}

// Found is how many addresses the crawl knows of.
func (f *Frontier) Found() int { return len(f.seen) }
