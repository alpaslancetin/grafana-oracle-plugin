package plugin

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// errTooManyQueries is returned instead of queueing when the concurrency
// limit is saturated, so load pressure never builds up an unbounded queue.
var errTooManyQueries = errors.New("too many concurrent queries for this datasource; increase 'max concurrent queries' or reduce dashboard load")

// maxSlotWait bounds how long a query may wait for a free slot before the
// plugin returns a controlled error.
const maxSlotWait = 2 * time.Second

// concurrencyLimiter is a bounded semaphore with a short, bounded wait.
type concurrencyLimiter struct {
	slots   chan struct{}
	waiting int64
	mu      sync.Mutex
}

func newConcurrencyLimiter(size int) *concurrencyLimiter {
	if size < 1 {
		size = 1
	}
	return &concurrencyLimiter{slots: make(chan struct{}, size)}
}

// acquire blocks for at most maxSlotWait (or until ctx is done) for a slot.
func (l *concurrencyLimiter) acquire(ctx context.Context) error {
	select {
	case l.slots <- struct{}{}:
		return nil
	default:
	}

	l.mu.Lock()
	l.waiting++
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.waiting--
		l.mu.Unlock()
	}()

	timer := time.NewTimer(maxSlotWait)
	defer timer.Stop()
	select {
	case l.slots <- struct{}{}:
		return nil
	case <-timer.C:
		return errTooManyQueries
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *concurrencyLimiter) release() {
	select {
	case <-l.slots:
	default:
	}
}

func (l *concurrencyLimiter) active() int {
	return len(l.slots)
}

func (l *concurrencyLimiter) waitingCount() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.waiting
}

// inflightGroup merges duplicate in-flight queries (same datasource + same
// query key). The underlying Oracle query runs once with its own detached
// timeout context; every Grafana request waiting on it shares the result.
// When all waiters cancel, the Oracle query is cancelled too.
type inflightGroup struct {
	mu    sync.Mutex
	calls map[string]*inflightCall
}

type inflightCall struct {
	done    chan struct{}
	resp    backend.DataResponse
	waiters int
	cancel  context.CancelFunc
}

func newInflightGroup() *inflightGroup {
	return &inflightGroup{calls: make(map[string]*inflightCall)}
}

// do executes fn once per key. fn receives a context that is cancelled when
// either the timeout elapses or every waiter has gone away. The bool result
// reports whether this call was deduplicated onto an existing execution.
func (g *inflightGroup) do(ctx context.Context, key string, timeout time.Duration, fn func(ctx context.Context) backend.DataResponse) (backend.DataResponse, bool) {
	g.mu.Lock()
	if call, ok := g.calls[key]; ok {
		call.waiters++
		g.mu.Unlock()
		return g.wait(ctx, key, call), true
	}

	execCtx, cancel := context.WithTimeout(context.Background(), timeout)
	call := &inflightCall{
		done:    make(chan struct{}),
		waiters: 1,
		cancel:  cancel,
	}
	g.calls[key] = call
	g.mu.Unlock()

	go func() {
		defer cancel()
		resp := fn(execCtx)

		g.mu.Lock()
		call.resp = resp
		delete(g.calls, key)
		g.mu.Unlock()
		close(call.done)
	}()

	return g.wait(ctx, key, call), false
}

// wait blocks until the shared execution finishes or the caller's own
// context is cancelled. If this waiter was the last one, the shared Oracle
// query is cancelled as well.
func (g *inflightGroup) wait(ctx context.Context, key string, call *inflightCall) backend.DataResponse {
	select {
	case <-call.done:
		return call.resp
	case <-ctx.Done():
		g.mu.Lock()
		call.waiters--
		last := call.waiters <= 0
		g.mu.Unlock()
		if last {
			call.cancel()
		}
		return backend.ErrDataResponse(backend.StatusBadRequest, "query cancelled by client")
	}
}

// intervalTracker remembers when a query key last ran so callers can warn
// when a dashboard refreshes faster than the configured minimum interval.
// It is bounded: when full, it resets rather than growing without limit.
type intervalTracker struct {
	mu         sync.Mutex
	lastRun    map[string]time.Time
	maxEntries int
	now        func() time.Time
}

func newIntervalTracker(maxEntries int) *intervalTracker {
	if maxEntries < 16 {
		maxEntries = 16
	}
	return &intervalTracker{
		lastRun:    make(map[string]time.Time),
		maxEntries: maxEntries,
		now:        time.Now,
	}
}

// tooSoon records the execution and reports whether the previous execution of
// the same key was less than minInterval ago.
func (t *intervalTracker) tooSoon(key string, minInterval time.Duration) bool {
	if minInterval <= 0 {
		return false
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()

	prev, seen := t.lastRun[key]
	if !seen && len(t.lastRun) >= t.maxEntries {
		// Bounded memory: drop stale entries rather than growing forever.
		for k, v := range t.lastRun {
			if now.Sub(v) > 10*time.Minute {
				delete(t.lastRun, k)
			}
		}
		if len(t.lastRun) >= t.maxEntries {
			t.lastRun = make(map[string]time.Time, t.maxEntries)
		}
	}
	t.lastRun[key] = now
	return seen && now.Sub(prev) < minInterval
}
