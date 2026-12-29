// Package scrape reads web pages safely and returns clean content.
//
//	s, err := scrape.New(scrape.Config{})
//	defer s.Close()
//	result, err := s.Scrape(ctx, scrape.NewRequest("https://example.com"))
package scrape

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/llm"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
	"github.com/piyush-gambhir/scraping-everything/internal/robots"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

// DefaultUserAgent says honestly who we are.
const DefaultUserAgent = "Mozilla/5.0 (compatible; ScrapingEverything/1.0; +https://github.com/piyush-gambhir/scraping-everything)"

// Config is what the operator decides. The zero value works, without a browser.
type Config struct {
	UserAgent string
	// Concurrency is how many pages are read at once. Default 8.
	Concurrency int
	// Browsers is how many browsers run at once. Default 2.
	Browsers int

	ChromiumPath      string
	ChromiumNoSandbox bool
	// BloodPath turns Blood Browser on. It is pre-alpha software without a sandbox.
	BloodPath string

	// ProxyURL is an http, socks5 or socks5h address. {country} and {session} are filled in.
	ProxyURL string
	// ProxyCountry is used for {country} when a request names none.
	ProxyCountry string
	// ProxyMaxBytes is after how many bytes no more reads begin through the proxy. 0 is no limit.
	ProxyMaxBytes int64

	// AllowedPorts are allowed besides 80 and 443.
	AllowedPorts []uint16
	// AllowPrivateNetworks opens loopback and private addresses, for local development.
	AllowPrivateNetworks bool

	// Worker is the command that does the work on a page, such as parsing it, in a process of its own:
	// this module's program with the argument "worker", as in {"/usr/local/bin/scrape", "worker"}. It is
	// ended when a read runs out of time, is cancelled or takes too much memory, whatever the page
	// holds. Without it, that work is done in this process. A hostile page can then keep a processor
	// busy after its time is up, because Go cannot stop a goroutine.
	Worker []string

	// CacheBytes is the memory for recent pages. 0 turns the cache off.
	CacheBytes int64

	AnthropicAPIKey string
	OpenAIAPIKey    string
	// LLMBaseURL and LLMAPIKey are for the openai_compatible provider.
	LLMBaseURL string
	LLMAPIKey  string
	// LLMModel is the default model of the openai and openai_compatible providers.
	LLMModel string
}

// Provider is the first model provider that has all it needs, or "".
func (c Config) Provider() string {
	switch {
	case c.AnthropicAPIKey != "":
		return llm.Anthropic
	case c.OpenAIAPIKey != "" && c.LLMModel != "":
		return llm.OpenAI
	case c.LLMBaseURL != "" && c.LLMModel != "":
		return llm.OpenAICompatible
	}
	return ""
}

// Scraper reads pages. It is safe for concurrent use.
type Scraper struct {
	config   Config
	guard    *netguard.Guard
	direct   *http.Transport
	robots   *robots.Checker
	pacer    *pace.Pacer
	browsers *browser.Pool
	workers  *worker.Pool
	blood    *browser.Engine
	chromium *browser.Engine
	cache    *cache
	// slots are the places for pages, and memory is what the pages and their results may take, with some
	// more for large ones. No caller gets all of any.
	slots, memory, large *places.Places
	// maps are the places for reading sitemaps. A caller needs only one.
	maps chan struct{}

	proxySpent atomic.Int64
	ctx        context.Context
	stop       context.CancelFunc
}

// New starts a scraper. Browsers start when a page needs one.
func New(c Config) (*Scraper, error) {
	if c.UserAgent == "" {
		c.UserAgent = DefaultUserAgent
	}
	if strings.ContainsAny(c.UserAgent, "\r\n") {
		return nil, errors.New("the user agent must be one line")
	}
	if c.Concurrency <= 0 {
		c.Concurrency = 8
	}
	if c.Browsers <= 0 {
		c.Browsers = 2
	}
	if c.ProxyURL != "" {
		if strings.Contains(c.ProxyURL, "{country}") && c.ProxyCountry == "" {
			return nil, errors.New("the proxy address holds {country}, so a default proxy country is needed")
		}
		if _, err := egress.ParseUpstream(fillProxy(c.ProxyURL, "us", "0")); err != nil {
			return nil, err
		}
	}
	s := &Scraper{
		config: c,
		guard:  &netguard.Guard{AllowPrivate: c.AllowPrivateNetworks, Ports: append([]uint16{80, 443}, c.AllowedPorts...)},
		// A page may need a robots.txt while it has its place, so those have places of their own.
		robots: robots.New(c.UserAgent, c.Concurrency),
		pacer:  &pace.Pacer{Gap: 250 * time.Millisecond, MaxWait: 30 * time.Second, PerHost: 2},
		cache:  newCache(c.CacheBytes),

		slots:  places.New(int64(c.Concurrency)),
		memory: places.New(int64(max(c.Concurrency, 2)) * memoryPerPlace), // a map holds some while it reads a page
		large:  places.New(max(largeMemory, int64(c.Concurrency)*memoryPerPlace/2)),
		// A sitemap is much larger than a page.
		maps: make(chan struct{}, max(1, c.Concurrency/2)),
	}
	if len(c.Worker) == 0 {
		slog.Warn("scrape.Config.Worker is not set, so a hostile page can keep this process busy after its time is up")
	}
	s.direct = egress.Route{Guard: s.guard}.Transport()
	if c.ChromiumPath != "" {
		s.chromium = browser.Chromium(c.ChromiumPath, c.ChromiumNoSandbox)
	}
	if c.BloodPath != "" {
		s.blood = browser.Blood(c.BloodPath)
	}
	var err error
	// More workers than processors would only wait for each other.
	if s.workers, err = worker.NewPool(c.Worker, min(c.Concurrency, runtime.GOMAXPROCS(0)), int64(c.Concurrency)*workMemory); err != nil {
		return nil, err
	}
	if s.browsers, err = browser.NewPool(c.Browsers, c.UserAgent); err != nil {
		s.workers.Close()
		return nil, err
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	return s, nil
}

// FindChromium looks for Chromium or Chrome in the usual places. It returns "" if there is none.
func FindChromium() string { return browser.FindChromium() }

// Close stops running reads and ends every browser.
func (s *Scraper) Close() {
	s.stop()
	s.browsers.Close()
	s.workers.Close()
	s.direct.CloseIdleConnections()
}

// ProxyBytes is how much went through the operator's proxy so far.
func (s *Scraper) ProxyBytes() int64 { return s.proxySpent.Load() }

// Active is how many pages are being read now.
func (s *Scraper) Active() int { return int(s.slots.Used()) }

func fillProxy(template, country, session string) string {
	return strings.NewReplacer("{country}", url.PathEscape(strings.ToLower(country)), "{session}", session).Replace(template)
}

// proxyBudget says no when finished reads have used up what the proxy may carry.
func (s *Scraper) proxyBudget() error {
	if s.config.ProxyMaxBytes > 0 && s.proxySpent.Load() >= s.config.ProxyMaxBytes {
		return fault.New(fault.ProxyUnavailable, "the proxy's byte limit is used up")
	}
	return nil
}

// proxyRoute returns the way through the operator's proxy, or why there is none.
func (s *Scraper) proxyRoute(country string, count *atomic.Int64) (egress.Route, error) {
	template := s.config.ProxyURL
	switch {
	case template == "":
		return egress.Route{}, fault.New(fault.ProxyUnavailable, "no proxy is set up")
	case country != "" && !strings.Contains(template, "{country}"):
		return egress.Route{}, fault.New(fault.ProxyUnavailable, "the proxy cannot choose a country")
	}
	if err := s.proxyBudget(); err != nil {
		return egress.Route{}, err
	}
	if country == "" {
		country = s.config.ProxyCountry
	}
	upstream, err := egress.ParseUpstream(fillProxy(template, country, strings.ToLower(rand.Text()[:12])))
	if err != nil {
		return egress.Route{}, fault.New(fault.ProxyUnavailable, "the proxy address is not valid")
	}
	return egress.Route{Guard: s.guard, Upstream: upstream, Bytes: count}, nil
}

// Scrape reads one page. The error is a *RequestError when the request makes no sense. A page that
// cannot be read is not an error here: see Result.OK and Result.Error.
func (s *Scraper) Scrape(ctx context.Context, req Request) (*Result, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	r := s.read(ctx, req, how{})
	defer r.deliver()
	return r.result, nil
}

// ScrapeFunc is Scrape for a program that passes results on to others, who may be slow to take them. It
// hands the result to use, and counts it among the pages in memory until use returns.
func (s *Scraper) ScrapeFunc(ctx context.Context, req Request, use func(*Result)) error {
	if err := req.Validate(); err != nil {
		return err
	}
	r := s.read(ctx, req, how{})
	defer r.deliver()
	use(r.result)
	return nil
}

// enter waits for one of the places. Give it back with leave.
func enter(ctx context.Context, places chan struct{}) (leave func(), err error) {
	select {
	case places <- struct{}{}:
		return func() { <-places }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
