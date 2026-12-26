package bot

import "sync"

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
