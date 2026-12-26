// Package kube is the key pins' Stores over Kubernetes Secrets.
package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// conflicts is how a write another process preceded is tried again: 8 tries within about 2 seconds, after
// which the changes are unavailable.
var conflicts = wait.Backoff{Duration: 10 * time.Millisecond, Factor: 2, Jitter: 0.5, Steps: 8}

// writeTimeout bounds one batch of changes, its retries included.
const writeTimeout = 10 * time.Second

// errSince is an entry that says no Since, so nothing tells what it holds.
var errSince = errors.New("it does not say since when it is kept")

// NewStores answers the entries under key of the Secrets names of namespace, one for each. The chart creates
// each empty and the connector may only get and update it, so it never creates one.
func NewStores(kube kubernetes.Interface, namespace string, names []string, key string) keypins.Stores {
	stores := make(keypins.Stores, 0, len(names))
	for i, name := range names {
		stores = append(stores, &secret{
			kube: kube, namespace: namespace, name: name, key: key, part: fmt.Sprintf("%d/%d", i+1, len(names)),
		})
	}
	return stores
}

// secret keeps an entry as JSON under one key of a Secret.
type secret struct {
	kube                 kubernetes.Interface
	namespace, name, key string
	// part is which part of the pins the entry is, and of how many. An entry kept as another part has not
	// begun as this one: the pins of a Bot this part is given may be in another.
	part string

	mu sync.Mutex
	// waiting are the changes the next batch makes, and running whether a batch is being made.
	waiting []*waiting
	running bool
}

var _ keypins.Store = (*secret)(nil)

// waiting is one change and where its outcome is answered.
type waiting struct {
	change func(*keypins.Entry) (bool, error)
	done   chan error
}

// kept is an entry as the Secret holds it.
type kept struct {
	Part string `json:"part"`
	keypins.Entry
}

// Change makes change with every other change that waits, in one read and at most one write, so a process
// never conflicts with itself and many Bots at once cost a few writes.
func (s *secret) Change(ctx context.Context, change func(*keypins.Entry) (bool, error)) error {
	w := &waiting{change: change, done: make(chan error, 1)}
	s.mu.Lock()
	s.waiting = append(s.waiting, w)
	if !s.running {
		s.running = true
		// The batch is others' too, so it does not end with the call that began it.
		go s.run(context.WithoutCancel(ctx))
	}
	s.mu.Unlock()
	select {
	case err := <-w.done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", keypins.ErrUnavailable, ctx.Err())
	}
}

// run makes batches until no change waits.
func (s *secret) run(ctx context.Context) {
	for {
		s.mu.Lock()
		batch := s.waiting
		s.waiting = nil
		s.running = len(batch) > 0
		s.mu.Unlock()
		if len(batch) == 0 {
			return
		}
		for i, err := range s.changeAll(ctx, batch) {
			batch[i].done <- err
		}
	}
}

// changeAll makes batch, again where another process wrote first, and answers each change's outcome.
func (s *secret) changeAll(ctx context.Context, batch []*waiting) []error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	outcomes := make([]error, len(batch))
	var failed error
	err := wait.ExponentialBackoffWithContext(ctx, conflicts, func(ctx context.Context) (bool, error) {
		failed = s.changeOnce(ctx, batch, outcomes)
		return !apierrors.IsConflict(failed), nil
	})
	if failed == nil && err != nil {
		failed = s.unavailable("change", err)
	}
	if failed != nil {
		for i := range outcomes {
			outcomes[i] = failed
		}
	}
	return outcomes
}

func (s *secret) changeOnce(ctx context.Context, batch []*waiting, outcomes []error) error {
	secrets := s.kube.CoreV1().Secrets(s.namespace)
	held, err := secrets.Get(ctx, s.name, metav1.GetOptions{})
	if err != nil {
		return s.unavailable("read", err)
	}
	var entry kept
	if read := held.Data[s.key]; len(read) > 0 {
		if err := json.Unmarshal(read, &entry); err != nil {
			return s.unavailable("decode", err)
		}
		if entry.Since.IsZero() {
			return s.unavailable("decode", errSince)
		}
	}
	if entry.Part != s.part {
		entry = kept{Part: s.part}
	}
	if entry.Pins == nil {
		entry.Pins = map[string]keypins.Pin{}
	}
	var changed bool
	for i, w := range batch {
		made, err := w.change(&entry.Entry)
		outcomes[i] = err
		changed = changed || (made && err == nil)
	}
	if !changed {
		return nil
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return s.unavailable("encode", err)
	}
	if held.Data == nil {
		held.Data = map[string][]byte{}
	}
	held.Data[s.key] = encoded
	// The update carries the resourceVersion read, so it never writes over another process.
	if _, err := secrets.Update(ctx, held, metav1.UpdateOptions{}); err != nil {
		return s.unavailable("write", err)
	}
	return nil
}

func (s *secret) unavailable(verb string, err error) error {
	return fmt.Errorf("%w: %s %s of the Secret %s/%s: %w", keypins.ErrUnavailable, verb, s.key, s.namespace, s.name, err)
}
