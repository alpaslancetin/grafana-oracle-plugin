package plugin

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestLimiterAllowsUpToCapacity(t *testing.T) {
	l := newConcurrencyLimiter(2)
	ctx := context.Background()
	if err := l.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	if l.active() != 2 {
		t.Errorf("expected 2 active, got %d", l.active())
	}
	l.release()
	l.release()
	if l.active() != 0 {
		t.Errorf("expected 0 active after release, got %d", l.active())
	}
}

func TestLimiterRejectsWhenSaturated(t *testing.T) {
	l := newConcurrencyLimiter(1)
	ctx := context.Background()
	if err := l.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err := l.acquire(ctx)
	if !errors.Is(err, errTooManyQueries) {
		t.Fatalf("expected errTooManyQueries, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > maxSlotWait+time.Second {
		t.Errorf("bounded wait exceeded: %v", elapsed)
	}
	l.release()
}

func TestLimiterRespectsContextCancel(t *testing.T) {
	l := newConcurrencyLimiter(1)
	if err := l.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	if err := l.acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	l.release()
}

func TestLimiterConcurrentStress(t *testing.T) {
	// Run with -race: many goroutines fighting over few slots must never
	// exceed capacity.
	const capacity = 4
	l := newConcurrencyLimiter(capacity)
	var current, max int64
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := l.acquire(context.Background()); err != nil {
				return // controlled rejection is fine
			}
			n := atomic.AddInt64(&current, 1)
			for {
				old := atomic.LoadInt64(&max)
				if n <= old || atomic.CompareAndSwapInt64(&max, old, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			atomic.AddInt64(&current, -1)
			l.release()
		}()
	}
	wg.Wait()
	if atomic.LoadInt64(&max) > capacity {
		t.Errorf("concurrency exceeded capacity: max=%d cap=%d", max, capacity)
	}
}

func TestInflightDeduplicatesConcurrentQueries(t *testing.T) {
	g := newInflightGroup()
	var executions int64
	var wg sync.WaitGroup
	release := make(chan struct{})

	const waiters = 8
	dedupCount := int64(0)
	for i := 0; i < waiters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, deduped := g.do(context.Background(), "same-key", 5*time.Second, func(ctx context.Context) backend.DataResponse {
				atomic.AddInt64(&executions, 1)
				<-release
				return backend.DataResponse{}
			})
			if deduped {
				atomic.AddInt64(&dedupCount, 1)
			}
			if resp.Error != nil {
				t.Errorf("unexpected error: %v", resp.Error)
			}
		}()
	}
	time.Sleep(100 * time.Millisecond) // let all goroutines join the flight
	close(release)
	wg.Wait()

	if got := atomic.LoadInt64(&executions); got != 1 {
		t.Errorf("expected exactly 1 execution, got %d", got)
	}
	if got := atomic.LoadInt64(&dedupCount); got != waiters-1 {
		t.Errorf("expected %d deduplicated calls, got %d", waiters-1, got)
	}
}

func TestInflightDifferentKeysRunIndependently(t *testing.T) {
	g := newInflightGroup()
	var executions int64
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		key := string(rune('a' + i))
		go func() {
			defer wg.Done()
			g.do(context.Background(), key, time.Second, func(ctx context.Context) backend.DataResponse {
				atomic.AddInt64(&executions, 1)
				return backend.DataResponse{}
			})
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt64(&executions); got != 4 {
		t.Errorf("expected 4 executions, got %d", got)
	}
}

func TestInflightCancelsOracleWhenAllWaitersGone(t *testing.T) {
	g := newInflightGroup()
	execCancelled := make(chan struct{})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		g.do(ctx, "k", 5*time.Second, func(execCtx context.Context) backend.DataResponse {
			<-execCtx.Done() // must fire when the only waiter cancels
			close(execCancelled)
			return backend.DataResponse{}
		})
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-execCancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("execution context was not cancelled after all waiters left")
	}
	<-done
}

func TestInflightTimeout(t *testing.T) {
	g := newInflightGroup()
	start := time.Now()
	resp, _ := g.do(context.Background(), "slow", 100*time.Millisecond, func(ctx context.Context) backend.DataResponse {
		select {
		case <-ctx.Done():
			return backend.ErrDataResponse(backend.StatusTimeout, "timed out")
		case <-time.After(5 * time.Second):
			return backend.DataResponse{}
		}
	})
	if resp.Error == nil {
		t.Error("expected timeout error")
	}
	if time.Since(start) > 2*time.Second {
		t.Error("timeout was not enforced promptly")
	}
}

func TestIntervalTracker(t *testing.T) {
	tr := newIntervalTracker(16)
	now := time.Unix(1000, 0)
	tr.now = func() time.Time { return now }

	if tr.tooSoon("q1", 5*time.Second) {
		t.Error("first run must never be too soon")
	}
	now = now.Add(2 * time.Second)
	if !tr.tooSoon("q1", 5*time.Second) {
		t.Error("re-run after 2s with 5s min interval must be too soon")
	}
	now = now.Add(10 * time.Second)
	if tr.tooSoon("q1", 5*time.Second) {
		t.Error("re-run after 10s must be fine")
	}
	if tr.tooSoon("q2", 0) {
		t.Error("zero interval disables the check")
	}
}

func TestIntervalTrackerBounded(t *testing.T) {
	tr := newIntervalTracker(16)
	for i := 0; i < 1000; i++ {
		tr.tooSoon(string(rune(i)), time.Second)
	}
	tr.mu.Lock()
	size := len(tr.lastRun)
	tr.mu.Unlock()
	if size > 32 {
		t.Errorf("interval tracker grew unbounded: %d entries", size)
	}
}

func BenchmarkLimiterAcquireRelease(b *testing.B) {
	l := newConcurrencyLimiter(4)
	ctx := context.Background()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if err := l.acquire(ctx); err == nil {
				l.release()
			}
		}
	})
}
