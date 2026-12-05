package bottoken

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// LIMIT-1's choice: a burst leaves room for a renewal's three
// exchanges, then one more each limitEvery.
const (
	limitBurst = 5
	limitEvery = 30 * time.Second
)

// limits bounds each bot's exchanges apart.
type limits struct {
	now func() time.Time

	mu   sync.Mutex
	each map[string]*rate.Limiter
}

func newLimits(now func() time.Time) *limits {
	return &limits{now: now, each: map[string]*rate.Limiter{}}
}

func (l *limits) take(bot string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	limiter, ok := l.each[bot]
	if !ok {
		limiter = rate.NewLimiter(rate.Every(limitEvery), limitBurst)
		l.each[bot] = limiter
	}
	now := l.now()
	reservation := limiter.ReserveN(now, 1)
	wait := reservation.DelayFrom(now)
	if wait == 0 {
		return nil
	}
	reservation.CancelAt(now)
	return &LimitedError{After: wait}
}
