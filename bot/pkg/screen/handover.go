package screen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"
)

// A browser may run on while the program that drives it is replaced. What the program that ends knows of it is
// kept with the browser, by itself, so that the next one goes on where the Bot and the person were.

// Outliving is a Target that runs on when the Manager is replaced.
type Outliving interface {
	// Keep has note with the target, for the Manager that adopts it.
	Keep(note json.RawMessage) error
	// Leave lets the target run on. Nothing more is asked of it here.
	Leave()
	// Outdated reports whether the target is of an earlier version than one started now.
	Outdated() bool
}

// Granting is a Confirming source whose confirmations outlive it with a target.
type Granting interface {
	// Granted names the Bot's task in hand where it is confirmed, and is empty where it is not.
	Granted(ctx context.Context) string
	// Grant confirms the task again.
	Grant(task string)
}

// Idling is a Source that knows whether the Bot has no task in hand.
type Idling interface {
	Idle(ctx context.Context) bool
}

// keptNote is what a target keeps for the next Manager. It holds nothing of a page but the numbers its elements
// have, and nothing that was typed.
type keptNote struct {
	Tab  string                      `json:"tab,omitempty"`
	Refs map[string]map[string]int64 `json:"refs,omitempty"`
	Held bool                        `json:"held,omitempty"`
	// Opened is set once the person who holds the target put an input to it.
	Opened bool   `json:"opened,omitempty"`
	Task   string `json:"task,omitempty"`
	// Driver is the turn whose calls came last, and Foreign that another Bot's came before it.
	Driver  Turn `json:"driver,omitzero"`
	Foreign bool `json:"foreign,omitempty"`
}

// keep writes the note of the running target anew where it changed.
func (m *Manager) keep(ctx context.Context, kind string, r *running) {
	t, ok := r.target.(Outliving)
	if !ok {
		return
	}
	r.keeping.Lock()
	defer r.keeping.Unlock()
	var note keptNote
	if g, ok := m.src.(Granting); ok {
		note.Task = g.Granted(ctx)
	}
	m.mu.Lock()
	if m.running[kind] != r {
		m.mu.Unlock()
		return
	}
	note.Tab, note.Refs, note.Held = r.current, r.refs, m.heldLocked(kind)
	note.Opened = m.opened[kind]
	note.Driver, note.Foreign = r.driver, r.foreign
	raw, err := json.Marshal(note)
	m.mu.Unlock()
	if err != nil || bytes.Equal(raw, r.kept) {
		return
	}
	if err := t.Keep(raw); err != nil {
		m.log.Warn("what is known of a target is not kept; the next daemon starts with less", "target", kind, "error", err)
		return
	}
	r.kept = raw
}

// Note writes the notes of the targets that run anew, after a change that no call here made.
func (m *Manager) Note(ctx context.Context) {
	m.mu.Lock()
	all := make(map[string]*running, len(m.running))
	for kind, r := range m.running {
		all[kind] = r
	}
	m.mu.Unlock()
	for kind, r := range all {
		m.keep(ctx, kind, r)
	}
}

// Adopt takes over the target of kind that ran on since a Manager before, with the note it kept. A person who
// held it holds it for a lease more. It refuses one that the Bot does not declare on or that is forbidden, or
// where another runs already.
func (m *Manager) Adopt(ctx context.Context, kind string, t Target, note json.RawMessage) error {
	if _, err := m.declared(ctx, kind); err != nil {
		return err
	}
	var kept keptNote
	if len(note) > 0 {
		if err := json.Unmarshal(note, &kept); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.running[kind]; ok {
		return errors.New("a target of the kind runs already")
	}
	r := newRunning(t)
	r.current, r.driver, r.foreign = kept.Tab, kept.Driver, kept.Foreign
	if kept.Refs != nil {
		r.refs = kept.Refs
	}
	m.running[kind] = r
	if kept.Held {
		m.held[kind] = time.Now().Add(m.lease)
		m.opened[kind] = kept.Opened
		m.handLocked(kind)
	}
	if g, ok := m.src.(Granting); ok && kept.Task != "" {
		g.Grant(kept.Task)
	}

	return nil
}

// Leave ends the Manager's work and lets the targets that can run on do so. Every other is closed.
func (m *Manager) Leave() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for kind, r := range m.running {
		if t, ok := r.target.(Outliving); ok {
			t.Leave()
		} else {
			_ = r.target.Close()
		}
		delete(m.running, kind)
	}
}

// outdatedLocked reports whether the target is closed for a newer one to start at the next call: it is of an
// earlier version, and neither the Bot nor the person is at it. m.mu is held.
func (m *Manager) outdatedLocked(ctx context.Context, kind string, r *running) bool {
	t, ok := r.target.(Outliving)
	if !ok || m.heldLocked(kind) || len(r.calls) > 0 || !t.Outdated() {
		return false
	}
	i, ok := m.src.(Idling)

	return ok && i.Idle(ctx)
}
