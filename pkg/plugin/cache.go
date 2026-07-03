package plugin

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// queryCache is a small, bounded, TTL-based LRU cache for query responses.
// It is optional and disabled by default. Cache stampedes are prevented by
// the inflightGroup: concurrent identical queries are merged before they
// reach the database, so at most one execution fills a given cache entry.
//
// Keys are derived from datasource UID, SQL text, bind values, format and row
// limit. Credentials and connection details are never part of the key.
type queryCache struct {
	mu         sync.Mutex
	ttl        time.Duration
	maxEntries int
	ll         *list.List
	items      map[string]*list.Element
	now        func() time.Time
}

type cacheEntry struct {
	key     string
	resp    backend.DataResponse
	expires time.Time
}

func newQueryCache(ttl time.Duration, maxEntries int) *queryCache {
	if maxEntries < 1 {
		maxEntries = 64
	}
	return &queryCache{
		ttl:        ttl,
		maxEntries: maxEntries,
		ll:         list.New(),
		items:      make(map[string]*list.Element),
		now:        time.Now,
	}
}

func (c *queryCache) get(key string) (backend.DataResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	el, ok := c.items[key]
	if !ok {
		return backend.DataResponse{}, false
	}
	entry := el.Value.(*cacheEntry)
	if c.now().After(entry.expires) {
		c.ll.Remove(el)
		delete(c.items, key)
		return backend.DataResponse{}, false
	}
	c.ll.MoveToFront(el)
	return entry.resp, true
}

func (c *queryCache) put(key string, resp backend.DataResponse) {
	// Never cache errors.
	if resp.Error != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if el, ok := c.items[key]; ok {
		entry := el.Value.(*cacheEntry)
		entry.resp = resp
		entry.expires = c.now().Add(c.ttl)
		c.ll.MoveToFront(el)
		return
	}
	el := c.ll.PushFront(&cacheEntry{key: key, resp: resp, expires: c.now().Add(c.ttl)})
	c.items[key] = el

	for c.ll.Len() > c.maxEntries {
		oldest := c.ll.Back()
		if oldest == nil {
			break
		}
		c.ll.Remove(oldest)
		delete(c.items, oldest.Value.(*cacheEntry).key)
	}
}

func (c *queryCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

// queryKey builds a stable cache/dedupe key. SQL text is hashed, never stored
// or logged in clear form alongside identifiers.
func queryKey(dsUID, sqlText, format string, rowLimit int, from, to time.Time, binds []interface{}) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%s|%s|%d|%d|%d|", dsUID, sqlText, format, rowLimit, from.UnixNano(), to.UnixNano())
	for _, b := range binds {
		_, _ = fmt.Fprintf(h, "%v|", b)
	}
	return hex.EncodeToString(h.Sum(nil))
}
