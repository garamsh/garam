package bot

import (
	"context"
	"sync"
	"time"
)

// Wake is a Bot's count of the times its login came back, as its place says it (interface 9's ASSIGN-4).
// The zero value is none, and a Wake is safe for use by several goroutines.
type Wake struct {
	mu      sync.Mutex
	count   int64
	changed chan struct{}
}

// Set notes the place's count.
func (w *Wake) Set(count int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.count == count {
		return
	}
	w.count = count
	if w.changed != nil {
		close(w.changed)
		w.changed = nil
	}
}

// next is a channel closed at the count's next change. A nil Wake has none.
func (w *Wake) next() <-chan struct{} {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.changed == nil {
		w.changed = make(chan struct{})
	}

	return w.changed
}

// sleepUntil waits d with sleep, or until wake closes, and answers whether that ended it, and ctx's error where ctx
// ended first.
func sleepUntil(ctx context.Context, sleep func(context.Context, time.Duration) error, d time.Duration, wake <-chan struct{}) (woken bool, err error) {
	if wake == nil {
		return false, sleep(ctx, d)
	}
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := make(chan struct{})
	ended := make(chan bool, 1)
	go func() {
		select {
		case <-wake:
			cancel()
			ended <- true
		case <-stop:
			// Both may have come.
			select {
			case <-wake:
				ended <- true
			default:
				ended <- false
			}
		}
	}()
	_ = sleep(waitCtx, d)
	close(stop)

	return <-ended, ctx.Err()
}
