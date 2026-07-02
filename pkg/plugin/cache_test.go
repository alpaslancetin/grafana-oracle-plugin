package plugin

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func testResponse(name string) backend.DataResponse {
	return backend.DataResponse{Frames: data.Frames{data.NewFrame(name)}}
}

func TestCacheHitAndTTLExpiry(t *testing.T) {
	c := newQueryCache(10*time.Second, 8)
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }

	c.put("k", testResponse("v"))
	if _, ok := c.get("k"); !ok {
		t.Fatal("expected cache hit")
	}

	now = now.Add(9 * time.Second)
	if _, ok := c.get("k"); !ok {
		t.Fatal("expected hit before TTL")
	}

	now = now.Add(2 * time.Second)
	if _, ok := c.get("k"); ok {
		t.Fatal("expected miss after TTL expiry")
	}
	if c.len() != 0 {
		t.Errorf("expired entry must be evicted, len=%d", c.len())
	}
}

func TestCacheLRUEviction(t *testing.T) {
	c := newQueryCache(time.Minute, 3)
	c.put("a", testResponse("a"))
	c.put("b", testResponse("b"))
	c.put("c", testResponse("c"))

	// Touch "a" so "b" becomes least recently used.
	if _, ok := c.get("a"); !ok {
		t.Fatal("expected hit for a")
	}
	c.put("d", testResponse("d"))

	if c.len() != 3 {
		t.Fatalf("cache exceeded max size: %d", c.len())
	}
	if _, ok := c.get("b"); ok {
		t.Error("LRU entry b should have been evicted")
	}
	for _, k := range []string{"a", "c", "d"} {
		if _, ok := c.get(k); !ok {
			t.Errorf("expected %s to survive eviction", k)
		}
	}
}

func TestCacheNeverStoresErrors(t *testing.T) {
	c := newQueryCache(time.Minute, 8)
	c.put("err", backend.DataResponse{Error: errors.New("boom")})
	if _, ok := c.get("err"); ok {
		t.Error("error responses must not be cached")
	}
}

func TestCacheBounded(t *testing.T) {
	c := newQueryCache(time.Minute, 16)
	for i := 0; i < 500; i++ {
		c.put(fmt.Sprintf("k%d", i), testResponse("x"))
	}
	if c.len() > 16 {
		t.Errorf("cache grew past its bound: %d", c.len())
	}
}

func TestQueryKeyComposition(t *testing.T) {
	from := time.Unix(100, 0)
	to := time.Unix(200, 0)
	base := queryKey("uid1", "SELECT 1", "table", 100, from, to, nil)

	same := queryKey("uid1", "SELECT 1", "table", 100, from, to, nil)
	if base != same {
		t.Error("identical inputs must produce identical keys")
	}
	variants := []string{
		queryKey("uid2", "SELECT 1", "table", 100, from, to, nil),        // different datasource
		queryKey("uid1", "SELECT 2", "table", 100, from, to, nil),        // different SQL
		queryKey("uid1", "SELECT 1", "timeseries", 100, from, to, nil),   // different format
		queryKey("uid1", "SELECT 1", "table", 200, from, to, nil),        // different row limit
		queryKey("uid1", "SELECT 1", "table", 100, from.Add(1), to, nil), // different range
		queryKey("uid1", "SELECT 1", "table", 100, from, to, []interface{}{1}),
	}
	for i, v := range variants {
		if v == base {
			t.Errorf("variant %d must produce a different key", i)
		}
	}
	// Keys are hashes: raw SQL or credentials must not appear.
	if len(base) != 64 {
		t.Errorf("expected sha256 hex key, got %q", base)
	}
}

func BenchmarkCacheHit(b *testing.B) {
	c := newQueryCache(time.Minute, 128)
	c.put("k", testResponse("v"))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := c.get("k"); !ok {
			b.Fatal("miss")
		}
	}
}
