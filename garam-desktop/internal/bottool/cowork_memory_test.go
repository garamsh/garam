package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// spyCowork notes which of its memory methods were reached.
type spyCowork struct {
	bottool.Cowork
	reached *[]string
}

func (s spyCowork) note(name string) { *s.reached = append(*s.reached, name) }

func (s spyCowork) Memory(context.Context, string, string, string) ([]document.Node, error) {
	s.note("list")
	return nil, nil
}

func (s spyCowork) MemoryNode(context.Context, string, string) (document.Node, error) {
	s.note("read")
	return document.Node{}, nil
}

func (s spyCowork) Remember(context.Context, string, document.NodeDraft) (document.Node, error) {
	s.note("remember")
	return document.Node{}, nil
}

func (s spyCowork) ChangeMemory(context.Context, string, string, document.NodeChange) (document.Node, error) {
	s.note("change")
	return document.Node{}, nil
}

func (s spyCowork) Forget(context.Context, string, string) error {
	s.note("forget")
	return nil
}

func TestMemoryHere_ReachesTheMemoryHereInAllItsWays(t *testing.T) {
	var here, there []string
	m := bottool.MemoryHere{Cowork: spyCowork{reached: &there}, Here: spyCowork{reached: &here}}

	_, _ = m.Memory(t.Context(), "b", "", "")
	_, _ = m.MemoryNode(t.Context(), "b", "n")
	_, _ = m.Remember(t.Context(), "b", document.NodeDraft{})
	_, _ = m.ChangeMemory(t.Context(), "b", "n", document.NodeChange{})
	_ = m.Forget(t.Context(), "b", "n")

	assert.Equal(t, []string{"list", "read", "remember", "change", "forget"}, here)
	assert.Empty(t, there)
}
