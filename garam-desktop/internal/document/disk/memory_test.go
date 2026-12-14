package disk_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// TestMemory_EachBotKeepsItsOwnDrawerThatNoOtherWrites holds ADR-0295
// on this PC: a bot's drawer is made on first use, holds what it
// remembers, and neither another bot nor the owner's route writes it,
// while the owner still reads it.
func TestMemory_EachBotKeepsItsOwnDrawerThatNoOtherWrites(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()

	none, err := s.Memory(ctx, "mira", "", "")
	require.NoError(t, err)
	assert.Empty(t, none)
	note, err := s.Remember(ctx, "mira", document.NodeDraft{Name: "Owner", Body: ptr("prefers mornings")})
	require.NoError(t, err)
	assert.Equal(t, ".memory/mira/Owner", note.Path)
	assert.Equal(t, "mira", note.Author)

	found, err := s.Memory(ctx, "mira", "", "MORNINGS")
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, note.ID, found[0].ID)

	_, err = s.MemoryNode(ctx, "juno", note.ID)
	assert.ErrorIs(t, err, document.ErrUnknownNode, "another bot does not reach it")
	_, err = s.ChangeMemory(ctx, "juno", note.ID, document.NodeChange{Body: ptr("x")})
	assert.ErrorIs(t, err, document.ErrUnknownNode)
	_, err = s.ChangeNode(ctx, "owner", note.ID, document.NodeChange{Body: ptr("x")})
	assert.ErrorIs(t, err, document.ErrReserved, "the owner's route does not write it")
	assert.Equal(t, "prefers mornings", mustNode(t, s, note.ID).Body, "but reads it")
	_, err = s.CreateNode(ctx, "owner", document.NodeDraft{Parent: ".memory/mira", Name: "Planted"})
	assert.ErrorIs(t, err, document.ErrReserved)

	changed, err := s.ChangeMemory(ctx, "mira", note.ID, document.NodeChange{Body: ptr("prefers evenings")})
	require.NoError(t, err)
	assert.Equal(t, 2, changed.Version)
	all, err := s.Children(ctx, ".memory/mira")
	require.NoError(t, err)
	require.Len(t, all, 1, "the owner lists it")

	require.NoError(t, s.Forget(ctx, "mira", note.ID))
	_, err = s.MemoryNode(ctx, "mira", note.ID)
	assert.ErrorIs(t, err, document.ErrUnknownNode)
	_, err = s.Memory(ctx, "../owner", "", "")
	assert.ErrorIs(t, err, document.ErrPath, "a bot is named as a node is")
}

// TestBacklinks_AnswersTheNodesThatLinkANodeOutsideTheMemory holds that
// a node answers the nodes whose body links it, but not one in a bot's
// memory or the trash.
func TestBacklinks_AnswersTheNodesThatLinkANodeOutsideTheMemory(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	plan := create(t, s, document.NodeDraft{Name: "Plan", Type: document.NodePage})
	notes := create(t, s, document.NodeDraft{Name: "Notes", Type: document.NodePage, Body: ptr("see [Plan](node:" + plan.ID + ")")})
	gone := create(t, s, document.NodeDraft{Name: "Old", Type: document.NodePage, Body: ptr("[Plan](node:" + plan.ID + ")")})
	_, err := s.TrashNode(ctx, "owner", gone.ID)
	require.NoError(t, err)
	_, err = s.Remember(ctx, "mira", document.NodeDraft{Name: "Mine", Body: ptr("[Plan](node:" + plan.ID + ")")})
	require.NoError(t, err)

	links, err := s.Backlinks(ctx, plan.ID)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, notes.ID, links[0].ID)
	assert.Empty(t, links[0].Body)
}
