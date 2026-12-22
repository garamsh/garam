// Package keypins keeps the key each credential or workload is pinned to, across a restart of the connector
// (interface 6's CRED-3, interface 7's PIN-1, ADR 0131).
package keypins

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"maps"
	"sync"
	"time"
)

// leeway is how far ahead of this process's clock the clock that issues the credentials may be.
const leeway = 30 * time.Second

// ErrUnavailable is a Store that could not be read or written. A caller refuses what it was asked for.
var ErrUnavailable = errors.New("the key pins cannot be kept")

// Container is a run of a Pod's runtime container.
type Container struct {
	ID       string    `json:"id,omitempty"`
	Started  time.Time `json:"started,omitzero"`
	Restarts int32     `json:"restarts,omitempty"`
}

// later is whether c is a run after earlier, both being known. Another ID alone does not say so: it may be
// an earlier run's, read late. The restart count says it before the start does, as a node's clock may be
// set back, and a lower count is never a later run's.
func (c Container) later(earlier Container) bool {
	if c.ID == "" || earlier.ID == "" || c.ID == earlier.ID {
		return false
	}
	return c.Restarts > earlier.Restarts || (c.Restarts == earlier.Restarts && c.Started.After(earlier.Started))
}

// Pin is the key one subject is pinned to.
type Pin struct {
	// Key is the RFC 7638 thumbprint of the key.
	Key string `json:"key"`
	// Container is the runtime container the pin was made in, and zero where it was not known.
	Container Container `json:"container,omitzero"`
	// Until is when the pin no longer matters, and zero for one its caller removes.
	Until time.Time `json:"until,omitzero"`
}

// Take answers whether key is served in the container named, and the pin as it is then. A later container
// than the pin's runs a new process, whose key takes the pin. A container that is not known takes none, and
// a pin made with none known adopts the first its key is seen in.
func (p Pin) Take(key string, in Container) (Pin, bool) {
	switch {
	case in.later(p.Container):
		p.Key, p.Container = key, in
	case key != p.Key:
		return p, false
	case p.Container.ID == "":
		p.Container = in
	}
	return p, true
}

// Entry is some of one interface's pins, by subject.
type Entry struct {
	// Since is when the entry began to hold every pin made. A credential issued before it may have been
	// pinned to a key the entry does not name. Zero, the entry has not begun.
	Since time.Time      `json:"since,omitzero"`
	Pins  map[string]Pin `json:"pins,omitempty"`
}

// Store keeps one Entry. Its errors wrap ErrUnavailable, but for the one a change answers.
type Store interface {
	// Change keeps what change makes of the entry, whose Pins is never nil. Where change answers false or
	// an error it has changed nothing, and the error is answered. change is called again, on the entry as
	// another process left it, where that process wrote first, and may still be called once ctx ended.
	Change(ctx context.Context, change func(*Entry) (bool, error)) error
}

// Stores divide an interface's pins by Bot, so that a write carries a part of them alone.
type Stores []Store

// Part is the index of the Store that holds the pins of bot.
func (s Stores) Part(bot string) int {
	digest := sha256.Sum256([]byte(bot))
	return int(binary.BigEndian.Uint64(digest[:8]) % uint64(len(s)))
}

// Open answers store's entry. One that had not begun does so the leeway from now, so a credential issued
// before now by a clock ahead of this one is before it too.
func Open(ctx context.Context, store Store, now func() time.Time) (Entry, error) {
	var entry Entry
	err := store.Change(ctx, func(kept *Entry) (bool, error) {
		begins := kept.Since.IsZero()
		if begins {
			// A credential's iat is in whole seconds.
			kept.Since = now().Add(leeway).UTC().Truncate(time.Second)
		}
		entry = Entry{Since: kept.Since, Pins: maps.Clone(kept.Pins)}
		return begins, nil
	})
	if err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// Memory is a Store of this process alone.
type Memory struct {
	mu    sync.Mutex
	entry Entry
}

var _ Store = (*Memory)(nil)

// NewMemory answers a Memory that began at since.
func NewMemory(since time.Time) *Memory {
	return &Memory{entry: Entry{Since: since.UTC().Truncate(time.Second), Pins: map[string]Pin{}}}
}

func (m *Memory) Change(_ context.Context, change func(*Entry) (bool, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, err := change(&m.entry)
	return err
}
