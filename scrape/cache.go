package scrape

import (
	"bytes"
	"container/list"
	"context"
	"encoding/json"
	"sync"
	"time"
)

// cache keeps recent pages in memory, up to a number of bytes. The oldest go first. A page is kept
// as JSON, so that nobody can change the copy that the next caller gets.
type cache struct {
	max int64

	mu    sync.Mutex
	size  int64
	pages map[string]*list.Element
	order *list.List // newest first
}

type cachedPage struct {
	key    string
	result []byte
	kept   kept
	size   int64
	weight int // as it is when it is handed out
	stored time.Time
}

func newCache(max int64) *cache {
	return &cache{max: max, pages: map[string]*list.Element{}, order: list.New()}
}

// cacheKey is everything that can change what a read brings back. Requests with their own headers
// are never kept, because those may hold a login.
func cacheKey(r *reading) string {
	if len(r.req.Headers) > 0 {
		return ""
	}
	req := r.req
	req.MaxAgeMS, req.TimeoutMS, req.IfHash, req.ETag, req.LastModified = 0, 0, "", "", ""
	key, err := json.Marshal([]any{req, r.how.links, r.how.model})
	if err != nil {
		return ""
	}
	return string(key)
}

// fromCache fills the reading in from a copy, if there is one that is new enough.
func (s *Scraper) fromCache(ctx context.Context, r *reading) bool {
	found := s.cache.get(r)
	if found == nil {
		return false
	}
	if !r.how.patient {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.req.timeout())
		defer cancel()
	}
	var err error
	if r.memory, err = s.memory.Enter(ctx, r.who, copies*int64(found.weight)); err != nil {
		return false // the read will find the same
	}
	if found.fill(r) {
		return true
	}
	r.deliver()
	return false
}

// get finds a copy that is new enough, or returns nil.
func (c *cache) get(r *reading) *cachedPage {
	if c.max <= 0 || r.req.MaxAgeMS <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.pages[cacheKey(r)]; e != nil {
		if found := e.Value.(*cachedPage); time.Since(found.stored) <= time.Duration(r.req.MaxAgeMS)*time.Millisecond {
			return found
		}
	}
	return nil
}

func (p *cachedPage) fill(r *reading) bool {
	result := &Result{}
	d := json.NewDecoder(bytes.NewReader(p.result))
	d.UseNumber() // numbers in structured data stay as the page wrote them
	if d.Decode(result) != nil {
		return false
	}
	result.Cached = true
	result.Attempts = []Attempt{}
	result.Usage = Usage{}
	r.result, r.kept = result, p.kept
	return true
}

func (c *cache) put(r *reading) {
	key := cacheKey(r)
	if c.max <= 0 || key == "" || r.noStore || r.result.Unchanged {
		return
	}
	raw, err := json.Marshal(r.result)
	if err != nil {
		return
	}
	size := int64(len(key) + len(raw) + len(r.model))
	for _, l := range r.links {
		size += int64(len(l)) + 16
	}
	if size > c.max {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.pages[key]; old != nil {
		c.drop(old)
	}
	c.pages[key] = c.order.PushFront(&cachedPage{key: key, result: raw, kept: r.kept, size: size, weight: r.weight(), stored: time.Now()})
	c.size += size
	for c.size > c.max {
		c.drop(c.order.Back())
	}
}

func (c *cache) drop(e *list.Element) {
	old := c.order.Remove(e).(*cachedPage)
	delete(c.pages, old.key)
	c.size -= old.size
}
