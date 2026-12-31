package secretservice

import (
	"errors"
	"sync"
)

// gate holds back a keyring whose own prompt the person refused, so
// that nothing but a step of theirs asks again: what reads in the
// background would otherwise show the prompt at every read. One call
// goes through at a time, so two never prompt side by side.
type gate struct {
	mu   sync.Mutex
	shut bool
}

// pass runs call, and answers locked without running it once a call
// answered locked, until [gate.open].
func (g *gate) pass(locked error, call func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.shut {
		return locked
	}
	err := call()
	if errors.Is(err, locked) {
		g.shut = true
	}
	return err
}

// open lets the next call ask.
func (g *gate) open() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.shut = false
}

func (g *gate) refused() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.shut
}
