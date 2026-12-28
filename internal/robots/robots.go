// Package robots answers whether a site's robots.txt lets us read a page.
package robots

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

const (
	keepFor        = time.Hour
	keepFailureFor = 30 * time.Second
	maxSites       = 2000
	// maxKept is the memory for the rules of all sites together. Ordinary rules take a few kilobytes.
	maxKept = 32 << 20
	// maxSitemaps is more than anyone reads.
	maxSitemaps = 100
	// MaxBytes is how much of a robots.txt counts. Google reads the same.
	MaxBytes = 500 << 10
)

// Rules are one site's rules for our user agent.
type Rules struct {
	// CrawlDelay is how long the site asks us to wait between two reads, or 0.
	CrawlDelay time.Duration
	// Sitemaps are the addresses the file names.
	Sitemaps []string

	rules []rule
}

// Allowed reports whether the page may be read.
func (r *Rules) Allowed(u *url.URL) bool {
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if path == "/robots.txt" {
		return true
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return allowed(r.rules, path)
}

// Fetch downloads a robots.txt and returns its status and body.
type Fetch func(ctx context.Context, u *url.URL) (status int, body []byte, err error)

// Checker keeps the rules of recently seen sites.
type Checker struct {
	token     string
	downloads *places.Places

	mu    sync.Mutex
	sites map[string]*site
	kept  int // the sizes of all sites
}

type site struct {
	rules   *Rules
	err     error
	expires time.Time
	// loading is true while somebody downloads the file. Waiting for a place to do so does not count,
	// because the next caller may get one sooner.
	loading bool
	// news is closed when a download has ended, well or not. Then there is a new one.
	news chan struct{}
	size int
}

// New returns a checker for a user agent string. It downloads a number of files at once.
func New(userAgent string, downloads int) *Checker {
	return &Checker{token: Token(userAgent), downloads: places.New(int64(downloads)), sites: map[string]*site{}}
}

var compatible = regexp.MustCompile(`(?i)compatible;\s*([^/;)\s]+)`)

// Token is the name a site uses for us in robots.txt.
func Token(userAgent string) string {
	if m := compatible.FindStringSubmatch(userAgent); m != nil {
		return m[1]
	}
	name, _, _ := strings.Cut(userAgent, "/")
	name, _, _ = strings.Cut(name, " ")
	return name
}

// ErrBusy is the cause when robots.txt answered 429.
var ErrBusy = errors.New("too many requests")

// Rules returns the rules for the site of u, downloading them if needed. The error is
// robots_unavailable when the site could not say. Answers through a proxy are kept apart, because a
// site may answer another address differently. who shares the places for downloads with others.
func (c *Checker) Rules(ctx context.Context, who any, u *url.URL, proxied bool, fetch Fetch) (*Rules, error) {
	key := u.Scheme + "://" + strings.ToLower(u.Host)
	if proxied {
		key = "proxied " + key
	}
	s := c.site(key)
	for {
		c.mu.Lock()
		if time.Now().Before(s.expires) {
			defer c.mu.Unlock()
			return s.rules, s.err
		}
		loading, news := s.loading, s.news
		c.mu.Unlock()
		if loading {
			select {
			case <-news:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		place := c.downloads.Ask(who, 1)
		select {
		case <-place.Granted():
		case <-news:
			place.Leave()
			continue
		case <-ctx.Done():
			place.Leave()
			return nil, ctx.Err()
		}
		rules, done, err := c.download(ctx, key, s, u, fetch)
		place.Leave()
		if done {
			return rules, err
		}
	}
}

// download reads the file, unless somebody else has begun to or is done. Then it is not done.
func (c *Checker) download(ctx context.Context, key string, s *site, u *url.URL, fetch Fetch) (rules *Rules, done bool, err error) {
	c.mu.Lock()
	if s.loading || time.Now().Before(s.expires) {
		c.mu.Unlock()
		return nil, false, nil
	}
	s.loading = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		close(s.news)
		s.loading, s.news = false, make(chan struct{})
	}()
	rules, err = c.load(ctx, u, fetch)
	if ctx.Err() != nil {
		return nil, true, ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s.rules, s.err, s.expires = rules, err, time.Now().Add(keepFor)
	if err != nil {
		s.expires = time.Now().Add(keepFailureFor)
	}
	c.weigh(key, s, rules)
	return rules, true, err
}

// weigh counts what a site takes, and forgets others when it is too much together. The caller has the
// lock.
func (c *Checker) weigh(key string, s *site, rules *Rules) {
	size := len(key) + 200
	if rules != nil {
		for _, r := range rules.rules {
			size += len(r.pattern) + 32
		}
		for _, address := range rules.Sitemaps {
			size += len(address) + 16
		}
	}
	if c.sites[key] != s {
		return // it was forgotten while we read it
	}
	c.kept += size - s.size
	s.size = size
	for old := range c.sites {
		if c.kept <= maxKept {
			break
		}
		if old != key {
			c.forget(old)
		}
	}
}

func (c *Checker) forget(key string) {
	c.kept -= c.sites[key].size
	delete(c.sites, key)
}

func (c *Checker) site(key string) *site {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sites[key]
	if s == nil {
		if len(c.sites) >= maxSites {
			for old := range c.sites {
				c.forget(old)
				break
			}
		}
		s = &site{news: make(chan struct{})}
		c.sites[key] = s
	}
	return s
}

func (c *Checker) load(ctx context.Context, u *url.URL, fetch Fetch) (*Rules, error) {
	status, body, err := fetch(ctx, &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/robots.txt"})
	if err != nil {
		e := fault.From(err, fault.ConnectFailed)
		switch e.Code {
		case fault.AddressNotAllowed, fault.InvalidURL, fault.DNSFailed, fault.TLSFailed, fault.ProxyFailed:
			// The page would fail for the same reason, which says more than "robots_unavailable".
			return nil, e
		case fault.TooManyRedirects:
			return &Rules{}, nil
		}
		return nil, fault.Wrap(err, fault.RobotsUnavailable, "robots.txt could not be read: %s", e.Message)
	}
	switch {
	case status == 429:
		return nil, fault.Wrap(ErrBusy, fault.RobotsUnavailable, "robots.txt answered 429")
	case status >= 500:
		return nil, fault.New(fault.RobotsUnavailable, "robots.txt answered %d", status)
	case status < 200 || status >= 300:
		return &Rules{}, nil
	}
	return c.parse(u, body), nil
}

func (c *Checker) parse(u *url.URL, body []byte) *Rules {
	if len(body) >= MaxBytes {
		// The last line may be cut in half, and half of a path refuses more than the whole.
		body = body[:bytes.LastIndexAny(body[:MaxBytes], "\r\n")+1]
	}
	f := parseFile(body, c.token)
	rules := &Rules{CrawlDelay: f.crawlDelay, rules: f.rules}
	for _, s := range f.sitemaps {
		if abs, err := u.Parse(s); err == nil && len(rules.Sitemaps) < maxSitemaps {
			rules.Sitemaps = append(rules.Sitemaps, abs.String())
		}
	}
	return rules
}
