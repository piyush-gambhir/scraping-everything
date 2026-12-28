package scrape

import (
	"bytes"
	"container/list"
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
	req.MaxAgeMS, req.TimeoutMS = 0, 0
	key, err := json.Marshal([]any{req, r.how.links, r.how.model})
	if err != nil {
		return ""
	}
	return string(key)
}

// get fills the reading in from a copy, if there is one that is new enough.
func (c *cache) get(r *reading) bool {
	if c.max <= 0 || r.req.MaxAgeMS <= 0 {
		return false
	}
	c.mu.Lock()
	var found *cachedPage
	if e := c.pages[cacheKey(r)]; e != nil {
		found = e.Value.(*cachedPage)
	}
	c.mu.Unlock()
	if found == nil || time.Since(found.stored) > time.Duration(r.req.MaxAgeMS)*time.Millisecond {
		return false
	}
	result := &Result{}
	d := json.NewDecoder(bytes.NewReader(found.result))
	d.UseNumber() // numbers in structured data stay as the page wrote them
	if d.Decode(result) != nil {
		return false
	}
	result.Cached = true
	result.Attempts = []Attempt{}
	result.Usage = Usage{}
	r.result, r.kept = result, found.kept
	return true
}

func (c *cache) put(r *reading) {
	key := cacheKey(r)
	if c.max <= 0 || key == "" {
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
	c.pages[key] = c.order.PushFront(&cachedPage{key: key, result: raw, kept: r.kept, size: size, stored: time.Now()})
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
