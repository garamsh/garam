package screen

import (
	"context"
	"fmt"
	"time"
)

// The person's side of a Manager: what the Screen tab does with a target, which no tool of the Bot reaches.

// Clearer is a Source that can empty the profile of a target's browser: its cookies, its sign-ins and
// what it stored.
type Clearer interface {
	Clear(ctx context.Context, info Info) error
}

// Input is what a person does at a target they hold: a click at a point, text typed where the page has its
// focus, or a scroll.
type Input struct {
	Type string  `json:"type"`
	X    float64 `json:"x,omitempty"`
	Y    float64 `json:"y,omitempty"`
	Text string  `json:"text,omitempty"`
	DX   float64 `json:"dx,omitempty"`
	DY   float64 `json:"dy,omitempty"`
}

// The types of an Input.
const (
	InputClick  = "click"
	InputText   = "text"
	InputScroll = "scroll"
)

func (m *Manager) isHeld(kind string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.heldLocked(kind)
}

// renewLocked extends the lease of a take over from now. m.mu is held.
func (m *Manager) renewLocked(kind string) {
	if _, ok := m.held[kind]; ok {
		m.held[kind] = time.Now().Add(m.lease)
		m.handLocked(kind)
	}
}

// handLocked tells the running target of kind until when the person holds it, where it is one that is told. A
// person who has put no input to it is told of as none: one who watches or stops the Bot opens nothing.
// m.mu is held.
func (m *Manager) handLocked(kind string) {
	r, ok := m.running[kind]
	if !ok {
		return
	}
	t, ok := r.target.(Handed)
	if !ok {
		return
	}
	var until time.Time
	if m.opened[kind] {
		until = m.held[kind]
	}
	if err := t.HandedTo(until); err != nil {
		m.log.Warn("a target was not told who holds it", "target", kind, "error", err)
	}
}

func (m *Manager) declared(ctx context.Context, kind string) (Info, error) {
	for _, i := range m.src.Targets(ctx) {
		if i.Kind == kind {
			if !m.permit(ctx, ConnectorOf(kind)) {
				return Info{}, ErrStopped
			}
			return i, nil
		}
	}

	return Info{}, ErrNoTarget
}

// State is one target as the Screen tab lists it.
type State struct {
	Target string `json:"target"`
	// State is "ready" where no browser runs yet, "running", or "stopped" where the decision refuses the target.
	State string `json:"state"`
	Held  bool   `json:"held"`
}

// States lists the targets the Bot declares on.
func (m *Manager) States(ctx context.Context) []State {
	out := []State{}
	for _, info := range m.src.Targets(ctx) {
		state := "ready"
		m.mu.Lock()
		if _, ok := m.running[info.Kind]; ok {
			state = "running"
		}
		held := m.heldLocked(info.Kind)
		m.mu.Unlock()
		if !m.permit(ctx, ConnectorOf(info.Kind)) {
			state = CodeStopped
		}
		out = append(out, State{Target: info.Kind, State: state, Held: held})
	}

	return out
}

// Hold takes the target over: the call the Bot has in hand of it is cancelled at once, and its later calls
// answer taken-over until Release, or until the lease ends where the person's frames and input do not
// renew it. The target's browser is started where it does not run, so that the person has a screen to see.
// It returns once the Bot's call has ended, so that nothing of the Bot's is under the person's hand.
func (m *Manager) Hold(ctx context.Context, kind string) error {
	info, err := m.declared(ctx, kind)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if m.heldLocked(kind) {
		m.mu.Unlock()
		return ErrHeld
	}
	r, ok := m.running[kind]
	if !ok {
		t, err := m.src.Start(ctx, info)
		if err != nil {
			m.mu.Unlock()
			return err
		}
		r = newRunning(t)
		m.running[kind] = r
	}
	m.held[kind] = time.Now().Add(m.lease)
	for call := range r.calls {
		call.record.takenOver.Store(true)
		call.cancel()
	}
	m.mu.Unlock()
	m.keep(ctx, kind, r)
	select {
	case r.sem <- struct{}{}:
		<-r.sem
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// Release hands the target back to the Bot.
func (m *Manager) Release(ctx context.Context, kind string) error {
	for _, i := range m.src.Targets(ctx) {
		if i.Kind == kind {
			m.mu.Lock()
			held := m.heldLocked(kind)
			if held {
				// The page may have changed under the Bot's refs, so none of them is valid after.
				m.releaseLocked(kind)
			}
			r := m.running[kind]
			m.mu.Unlock()
			if !held {
				return ErrNotHeld
			}
			if r != nil {
				m.keep(ctx, kind, r)
			}

			return nil
		}
	}

	return ErrNoTarget
}

func (m *Manager) runningOf(ctx context.Context, kind string) (*running, error) {
	if _, err := m.declared(ctx, kind); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.running[kind]; ok {
		return r, nil
	}

	return nil, ErrNotRunning
}

// FrameEvery is the least time between two frames of a target: a person asking sooner is given the last.
const FrameEvery = 500 * time.Millisecond

// Frame is the target's current tab as a PNG, for the person watching. A watch of a held target renews
// its lease, and a frame larger than MaxScreenshot is not given.
func (m *Manager) Frame(ctx context.Context, kind string) ([]byte, error) {
	r, err := m.runningOf(ctx, kind)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.renewLocked(kind)
	if r.frame != nil && time.Since(r.frameAt) < FrameEvery {
		png := r.frame
		m.mu.Unlock()

		return png, nil
	}
	m.mu.Unlock()
	tab, err := m.tab(ctx, r, "")
	if err != nil {
		return nil, err
	}
	png, err := r.target.Screenshot(ctx, tab)
	if err != nil {
		return nil, err
	}
	if len(png) > MaxScreenshot {
		return nil, ErrFrameTooLarge
	}
	m.mu.Lock()
	r.frame, r.frameAt = png, time.Now()
	m.mu.Unlock()

	return png, nil
}

// Do passes the person's input to a target they hold.
func (m *Manager) Do(ctx context.Context, kind string, in Input) error {
	r, err := m.runningOf(ctx, kind)
	if err != nil {
		return err
	}
	m.mu.Lock()
	held := m.heldLocked(kind)
	m.mu.Unlock()
	if !held {
		return ErrNotHeld
	}
	// The input waits for the Bot's call to end, so that none of it passes as the person's.
	select {
	case r.sem <- struct{}{}:
		<-r.sem
	case <-ctx.Done():
		return ctx.Err()
	}
	m.mu.Lock()
	if !m.heldLocked(kind) {
		m.mu.Unlock()
		return ErrNotHeld
	}
	m.opened[kind] = true
	m.renewLocked(kind)
	m.mu.Unlock()
	m.keep(ctx, kind, r)
	tab, err := m.tab(ctx, r, "")
	if err != nil {
		return err
	}
	switch in.Type {
	case InputClick:
		_, err = r.target.ClickAt(ctx, tab, in.X, in.Y)
	case InputText:
		err = r.target.Insert(ctx, tab, in.Text)
	case InputScroll:
		err = r.target.Scroll(ctx, tab, in.DX, in.DY)
	default:
		err = fmt.Errorf("an input is a click, text or a scroll, not %q", in.Type)
	}

	return err
}

// Clear ends the target's browser and empties its profile, where guard allows it. guard is called with the
// Manager's lock held, so that what it checks is what the clear is made on: no call of the Bot starts a
// browser between the check and the clearing.
func (m *Manager) Clear(ctx context.Context, kind string, guard func() error) error {
	info, err := m.declared(ctx, kind)
	if err != nil {
		return err
	}
	c, ok := m.src.(Clearer)
	if !ok {
		return ErrNoClear
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if guard != nil {
		if err := guard(); err != nil {
			return err
		}
	}
	if r, ok := m.running[kind]; ok {
		_ = r.target.Close()
		delete(m.running, kind)
	}

	return c.Clear(ctx, info)
}
