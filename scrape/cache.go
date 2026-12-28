package scrape

import (
	"container/list"
	"encoding/json"
	"sync"
	"time"
)

// cache keeps recent pages in memory, up to a number of bytes. The oldest go first.
type cache struct {
	max int64

	mu    sync.Mutex
	size  int64
	pages map[string]*list.Element
	order *list.List // newest first
}

type cachedPage struct {
	key    string
	result *Result
	doc    *document
	size   int64
	stored time.Time
}

func newCache(max int64) *cache {
	return &cache{max: max, pages: map[string]*list.Element{}, order: list.New()}
}

// cacheKey is everything that can change what a page looks like. Requests with their own headers
// are never kept, because those may hold a login.
func cacheKey(req Request) string {
	if len(req.Headers) > 0 {
		return ""
	}
	req.MaxAgeMS, req.TimeoutMS = 0, 0
	key, err := json.Marshal(req)
	if err != nil {
		return ""
	}
	return string(key)
}

func (c *cache) get(req Request) *cachedPage {
	if c.max <= 0 || req.MaxAgeMS <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.pages[cacheKey(req)]
	if e == nil {
		return nil
	}
	found := e.Value.(*cachedPage)
	if time.Since(found.stored) > time.Duration(req.MaxAgeMS)*time.Millisecond {
		return nil
	}
	result := *found.result
	result.Cached = true
	result.Attempts = []Attempt{}
	result.Usage = Usage{}
	return &cachedPage{result: &result, doc: found.doc}
}

func (c *cache) put(req Request, r *reading) {
	key := cacheKey(req)
	if c.max <= 0 || key == "" {
		return
	}
	// The parsed page takes several times the space of its source.
	size := int64(len(key) + 8*len(r.doc.source) + len(r.doc.screenshot))
	if size > c.max {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.pages[key]; old != nil {
		c.drop(old)
	}
	c.pages[key] = c.order.PushFront(&cachedPage{key: key, result: r.result, doc: r.doc, size: size, stored: time.Now()})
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
