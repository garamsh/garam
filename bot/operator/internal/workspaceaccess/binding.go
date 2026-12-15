package workspaceaccess

import (
	"context"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/pkg/placebinding"
)

// maxBindingFresh is the longest a credential's binding to its instance is kept (CRED-2's cache).
const maxBindingFresh = 10 * time.Second

// bindings keeps each Pod or marker Secret a credential names, as last read, for fresh at most, so the
// API server is not read for every request.
type bindings struct {
	pods  Pods
	fresh time.Duration
	now   func() time.Time

	mu   sync.Mutex
	held map[podKey]heldPod
}

// podKey is what a credential is bound to, by its namespace, kind and name.
type podKey struct {
	namespace string
	kind      placebinding.Kind
	name      string
}

type heldPod struct {
	pod    Pod
	exists bool
	readAt time.Time
}

func newBindings(pods Pods, fresh time.Duration, now func() time.Time) *bindings {
	if fresh <= 0 || fresh > maxBindingFresh {
		fresh = maxBindingFresh
	}
	return &bindings{pods: pods, fresh: fresh, now: now, held: map[podKey]heldPod{}}
}

// pod answers the Pod or marker Secret key names, from what was read within fresh unless again is set,
// when it is read from the API server.
func (b *bindings) pod(ctx context.Context, key podKey, again bool) (Pod, bool, error) {
	b.mu.Lock()
	held, ok := b.held[key]
	b.mu.Unlock()
	if ok && !again && b.now().Sub(held.readAt) < b.fresh {
		return held.pod, held.exists, nil
	}
	read := b.pods.Pod
	if key.kind == placebinding.KindSecret {
		read = b.pods.Marker
	}
	pod, exists, err := read(ctx, key.namespace, key.name)
	if err != nil {
		return Pod{}, false, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held[key] = heldPod{pod: pod, exists: exists, readAt: b.now()}
	return pod, exists, nil
}

// forget drops the reads no longer fresh, on Run's tick rather than per request.
func (b *bindings) forget() {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, h := range b.held {
		if now.Sub(h.readAt) >= b.fresh {
			delete(b.held, k)
		}
	}
}
