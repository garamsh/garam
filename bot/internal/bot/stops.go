package bot

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// Stops are the messages a Bot's place has stopped, whose task runs no further and is never begun
// (interface 9's STEPS-4). The zero value holds none, and it is safe for use by several goroutines.
type Stops struct {
	mu       sync.Mutex
	messages []string
	changed  chan struct{}
}

// Set notes the messages the place names now.
func (s *Stops) Set(messages []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Equal(s.messages, messages) {
		return
	}
	s.messages = slices.Clone(messages)
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
}

// has reports whether the place stopped message. A nil Stops stopped none.
func (s *Stops) has(message string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.messages, message)
}

// next is a channel closed at the next change. A nil Stops has none.
func (s *Stops) next() <-chan struct{} {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changed == nil {
		s.changed = make(chan struct{})
	}
	return s.changed
}

// stopTask has the adapter end the current run (interface 2's TASK-2), and reports false where the
// session holds no such task.
func (d *Driver) stopTask(ctx context.Context) (bool, error) {
	_, err := d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/tasks/"+d.run+"/stop", nil, nil)
	var refused *adapterRefusal
	if errors.As(err, &refused) && refused.Code == agent.CodeNotFound {
		return false, nil
	}
	return err == nil, err
}

// runOver is whether the place says that the current run stands no more, which ends it as a stop does.
func (d *Driver) runOver() bool {
	select {
	case <-d.cfg.Place.RunOver():
		d.ranOver = true
	default:
	}
	return d.ranOver
}

// readUntilStopped is read, ended early once the place's stops change or over or halt is closed, so that a
// stop does not wait for the harness's next event.
func (d *Driver) readUntilStopped(ctx context.Context, changed, over, halt <-chan struct{}, wait int) error {
	call, cancel := context.WithCancel(ctx)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		select {
		case <-changed:
			cancel()
		case <-over:
			cancel()
		case <-halt:
			cancel()
		case <-call.Done():
		}
	}()
	err := d.read(call, wait)
	cut := call.Err() != nil && ctx.Err() == nil
	cancel()
	<-watched
	if err != nil && cut {
		return nil
	}
	return err
}
