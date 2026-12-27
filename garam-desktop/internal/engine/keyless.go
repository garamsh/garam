package engine

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

const (
	// keylessFresh is how long an answer of opencode's is used before it
	// is asked again.
	keylessFresh = time.Hour
	// keylessWait bounds how long a page waits for opencode's first
	// answer, and keylessRead how long opencode may take for one.
	keylessWait = 3 * time.Second
	keylessRead = 30 * time.Second
)

// keyless holds the models opencode last said need no key.
type keyless struct {
	models KeylessModels

	mu   sync.Mutex
	held []string
	// asked is when the last question ended, and asking is closed when
	// the one that runs does; nil while none runs.
	asked  time.Time
	asking chan struct{}
}

// list answers the models held, empty where opencode has said none yet.
// It asks again in the background where the answer is old, and waits
// only for the first one.
func (k *keyless) list(ctx context.Context) []string {
	k.mu.Lock()
	if k.asking == nil && (k.asked.IsZero() || time.Since(k.asked) > keylessFresh) {
		k.asking = make(chan struct{})
		// The answer is for every page after this one too.
		go k.ask(context.WithoutCancel(ctx), k.asking)
	}
	first, asking := k.asked.IsZero(), k.asking
	k.mu.Unlock()
	if first {
		wait := time.NewTimer(keylessWait)
		defer wait.Stop()
		select {
		case <-asking:
		case <-wait.C:
		case <-ctx.Done():
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.held)
}

func (k *keyless) ask(ctx context.Context, done chan struct{}) {
	ctx, cancel := context.WithTimeout(ctx, keylessRead)
	defer cancel()
	ids, err := k.models.List(ctx)
	if err != nil {
		slog.WarnContext(ctx, "opencode did not say which models need no key; those last known are listed", "error", err)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err == nil {
		k.held = ids
	}
	k.asked, k.asking = time.Now(), nil
	close(done)
}
