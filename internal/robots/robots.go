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
	token string

	mu    sync.Mutex
	sites map[string]*site
	kept  int // the sizes of all sites
}

type site struct {
	// busy is a lock that one can stop waiting for: whoever has it may be downloading.
	busy    chan struct{}
	rules   *Rules
	err     error
	expires time.Time

	size int // belongs to the checker's lock
}

// New returns a checker for a user agent string.
func New(userAgent string) *Checker {
	return &Checker{token: Token(userAgent), sites: map[string]*site{}}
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
// site may answer another address differently.
func (c *Checker) Rules(ctx context.Context, u *url.URL, proxied bool, fetch Fetch) (*Rules, error) {
	key := u.Scheme + "://" + strings.ToLower(u.Host)
	if proxied {
		key = "proxied " + key
	}
	s := c.site(key)
	select {
	case s.busy <- struct{}{}:
		defer func() { <-s.busy }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if time.Now().Before(s.expires) {
		return s.rules, s.err
	}
	rules, err := c.load(ctx, u, fetch)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	s.rules, s.err, s.expires = rules, err, time.Now().Add(keepFor)
	if err != nil {
		s.expires = time.Now().Add(keepFailureFor)
	}
	c.weigh(key, s, rules)
	return rules, err
}

// weigh counts what a site takes, and forgets others when it is too much together.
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
	c.mu.Lock()
	defer c.mu.Unlock()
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
		s = &site{busy: make(chan struct{}, 1)}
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
