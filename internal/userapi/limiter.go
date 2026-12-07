package userapi

import (
	"sync"
	"time"
)

// limiter counts recent failures per key. It is in memory and resets on restart.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
	now    func() time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}, now: time.Now}
}

func (l *limiter) recent(key string) []time.Time {
	cut := l.now().Add(-l.window)
	old := l.hits[key]
	keep := old[:0]
	for _, t := range old {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = keep
	return keep
}

func (l *limiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(key)) >= l.max
}

func (l *limiter) add(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 10000 {
		for k := range l.hits {
			l.recent(k)
		}
	}
	l.hits[key] = append(l.hits[key], l.now())
	return len(l.hits[key])
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// retryAfter reports how long until key is below the limit again (0 if it is not blocked).
func (l *limiter) retryAfter(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.recent(key)
	if len(r) < l.max {
		return 0
	}
	if d := r[len(r)-l.max].Add(l.window).Sub(l.now()); d > 0 {
		return d
	}
	return 0
}
