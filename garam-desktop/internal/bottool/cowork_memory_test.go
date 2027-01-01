package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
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

type askedPages struct{ spyCowork }

func (askedPages) PageQuestions(context.Context, string, string) ([]tasktool.Question, error) {
	return []tasktool.Question{{ID: "q1"}}, nil
}

// TestMemoryHere_ReadsThePageQuestionsOfTheCoworkItWraps holds that an
// organization's Cowork, wrapped for its memory, keeps saying what is
// asked on its pages.
func TestMemoryHere_ReadsThePageQuestionsOfTheCoworkItWraps(t *testing.T) {
	var reached []string
	var wrapped bottool.Cowork = bottool.MemoryHere{Cowork: askedPages{spyCowork{reached: &reached}}}

	pages, ok := wrapped.(bottool.PageQuestions)
	require.True(t, ok)
	asked, err := pages.PageQuestions(t.Context(), "b", "p")

	require.NoError(t, err)
	assert.Equal(t, []tasktool.Question{{ID: "q1"}}, asked)
}
