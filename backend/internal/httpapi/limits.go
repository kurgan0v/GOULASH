package httpapi

import (
	"context"
	"encoding/hex"
	"errors"
	"math"
	"sync"
	"time"

	"goulash/internal/storage"
)

// The limits of the API. Each says what behaviour of a person its number leaves room for.
//
// A search that is already running or fresh costs nothing: it is only counted by searchRequests.
// A new search pays for the maps, the web and the model, so it also counts against the visitor,
// the address and the daily budget of the whole service. A visitor is only a cookie that a
// script can drop, so the address and the budget are what actually cap the spending.
var (
	// Every API request per address: the interface polls a running search every 1.5 seconds and
	// a person clicks through results; 300 a minute is far beyond both, a scraper is stopped.
	apiRequests = limit{name: "api:ip", count: 300, window: time.Minute}
	// Searches asked for per address, new or not: a person refines a query a few times.
	searchRequests = limit{name: "search:ip", count: 30, window: time.Hour}
	// New, paid searches per visitor and per address.
	paidPerVisitor = limit{name: "paid:visitor", count: 6, window: time.Hour}
	paidPerIP      = limit{name: "paid:ip", count: 10, window: time.Hour}
	// paidDaily is the budget of all visitors together; its count comes from the configuration.
	paidDaily = limit{name: "paid:all", window: 24 * time.Hour}
)

type limit struct {
	name   string
	count  int
	window time.Duration
}

// errLimited is a request over a limit, with how long until it is allowed again.
type errLimited struct {
	rule  string
	after time.Duration
}

func (e *errLimited) Error() string { return "rate limit " + e.rule }

// errBudget is the daily budget of new searches spent.
var errBudget = errors.New("the daily search budget is spent")

// hitter counts events in the database, where the counters survive a restart.
type hitter interface {
	Hit(ctx context.Context, key string, window time.Duration) (storage.Counter, error)
}

func check(ctx context.Context, h hitter, l limit, subject string) error {
	c, err := h.Hit(ctx, l.name+":"+subject, l.window)
	if err != nil {
		return err
	}
	if c.Hits > l.count {
		return &errLimited{rule: l.name, after: c.RetryAfter}
	}
	return nil
}

// visitorSubject names a visitor in a counter key without the hash itself.
func visitorSubject(v storage.Visitor) string { return hex.EncodeToString(v[:8]) }

// memoryLimiter counts the frequent events in memory: no round trip to the database per request.
type memoryLimiter struct {
	limit limit
	now   func() time.Time

	mu      sync.Mutex
	windows map[string]*memoryWindow
}

type memoryWindow struct {
	hits int
	ends time.Time
}

// sweepAt is the number of keys at which expired windows are dropped, so the map stays small.
const sweepAt = 10000

func newMemoryLimiter(l limit, now func() time.Time) *memoryLimiter {
	return &memoryLimiter{limit: l, now: now, windows: map[string]*memoryWindow{}}
}

// allow counts an event of key and returns nil, or the error to answer with.
func (m *memoryLimiter) allow(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if len(m.windows) >= sweepAt {
		for k, w := range m.windows {
			if !now.Before(w.ends) {
				delete(m.windows, k)
			}
		}
	}
	w := m.windows[key]
	if w == nil || !now.Before(w.ends) {
		w = &memoryWindow{ends: now.Add(m.limit.window)}
		m.windows[key] = w
	}
	w.hits++
	if w.hits > m.limit.count {
		return &errLimited{rule: m.limit.name, after: time.Duration(math.Ceil(w.ends.Sub(now).Seconds())) * time.Second}
	}
	return nil
}
