package screen

import (
	"context"
	"fmt"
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
	return m.held[kind]
}

func (m *Manager) declared(ctx context.Context, kind string) (Info, error) {
	for _, i := range m.src.Targets(ctx) {
		if i.Kind == kind {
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
		held := m.held[info.Kind]
		m.mu.Unlock()
		if !m.permit(ctx, ConnectorOf(info.Kind)) {
			state = CodeStopped
		}
		out = append(out, State{Target: info.Kind, State: state, Held: held})
	}

	return out
}

// Hold takes the target over: the Bot's calls of it answer taken-over until Release. The target's browser is
// started where it does not run, so that the person has a screen to see.
func (m *Manager) Hold(ctx context.Context, kind string) error {
	info, err := m.declared(ctx, kind)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.held[kind] {
		return ErrHeld
	}
	if _, ok := m.running[kind]; !ok {
		t, err := m.src.Start(ctx, info)
		if err != nil {
			return err
		}
		m.running[kind] = &running{target: t, refs: map[string]map[string]int64{}}
	}
	m.held[kind] = true

	return nil
}

// Release hands the target back to the Bot.
func (m *Manager) Release(ctx context.Context, kind string) error {
	if _, err := m.declared(ctx, kind); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.held[kind] {
		return ErrNotHeld
	}
	delete(m.held, kind)
	// The page may have changed under the Bot's refs, so none of them is valid after.
	if r, ok := m.running[kind]; ok {
		r.refs = map[string]map[string]int64{}
	}

	return nil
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

// Frame is the target's current tab as a PNG, for the person watching.
func (m *Manager) Frame(ctx context.Context, kind string) ([]byte, error) {
	r, err := m.runningOf(ctx, kind)
	if err != nil {
		return nil, err
	}
	tab, err := m.tab(ctx, r, "")
	if err != nil {
		return nil, err
	}

	return r.target.Screenshot(ctx, tab)
}

// Do passes the person's input to a target they hold.
func (m *Manager) Do(ctx context.Context, kind string, in Input) error {
	r, err := m.runningOf(ctx, kind)
	if err != nil {
		return err
	}
	if !m.isHeld(kind) {
		return ErrNotHeld
	}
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

// Clear ends the target's browser and empties its profile.
func (m *Manager) Clear(ctx context.Context, kind string) error {
	info, err := m.declared(ctx, kind)
	if err != nil {
		return err
	}
	c, ok := m.src.(Clearer)
	if !ok {
		return ErrNoClear
	}
	m.mu.Lock()
	if r, ok := m.running[kind]; ok {
		_ = r.target.Close()
		delete(m.running, kind)
	}
	m.mu.Unlock()

	return c.Clear(ctx, info)
}
