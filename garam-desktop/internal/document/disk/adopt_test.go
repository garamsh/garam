package disk_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

func TestAdoptMemory_KeepsTheIdentifierAndWritesOnce(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	drawer := document.Adopted{ID: uuid.NewString(), Name: "Projects", Type: document.NodeDrawer, Body: "about them"}
	page := document.Adopted{ID: uuid.NewString(), Under: drawer.ID, Name: "a / b", Type: document.NodePage, Body: "one"}
	for range 2 {
		require.NoError(t, s.AdoptMemory(ctx, "mira", drawer))
		require.NoError(t, s.AdoptMemory(ctx, "mira", page))
	}

	top, err := s.Memory(ctx, "mira", "", "")
	require.NoError(t, err)
	require.Len(t, top, 1)
	assert.Equal(t, drawer.ID, top[0].ID)
	under, err := s.Memory(ctx, "mira", "Projects", "")
	require.NoError(t, err)
	require.Len(t, under, 1)
	assert.Equal(t, page.ID, under[0].ID)
	assert.Equal(t, "a   b", under[0].Name)
}

func TestAdoptMemory_KeepsWhatTheBotWroteSince(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	a := document.Adopted{ID: uuid.NewString(), Name: "Owner", Type: document.NodePage, Body: "mornings"}
	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	_, err := s.ChangeMemory(ctx, "mira", a.ID, document.NodeChange{Body: ptr("evenings")})
	require.NoError(t, err)

	require.NoError(t, s.AdoptMemory(ctx, "mira", a), "the other copy is as it was adopted")
	assert.Equal(t, "evenings", mustNode(t, s, a.ID).Body)

	a.Body = "nights"
	assert.ErrorIs(t, s.AdoptMemory(ctx, "mira", a), document.ErrConflict, "both changed")
	assert.Equal(t, "evenings", mustNode(t, s, a.ID).Body)
}

func TestAdoptMemory_TakesAChangeOfTheOtherCopyWhereThisOneHasNone(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	a := document.Adopted{ID: uuid.NewString(), Name: "Owner", Type: document.NodePage, Body: "mornings"}
	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	a.Body = "nights"

	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	assert.Equal(t, "nights", mustNode(t, s, a.ID).Body)
}

func TestAdoptMemory_WritesNothingOfAnotherBotsOrTheOwners(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	theirs, err := s.Remember(ctx, "juno", document.NodeDraft{Name: "Note", Body: ptr("theirs")})
	require.NoError(t, err)
	mine, err := s.CreateNode(ctx, "owner", document.NodeDraft{Name: "Diary", Body: ptr("mine")})
	require.NoError(t, err)

	for _, id := range []string{theirs.ID, mine.ID} {
		err := s.AdoptMemory(ctx, "mira", document.Adopted{ID: id, Name: "x", Type: document.NodePage, Body: "planted"})
		assert.ErrorIs(t, err, document.ErrConflict)
	}
	assert.Equal(t, "theirs", mustNode(t, s, theirs.ID).Body)
	assert.Equal(t, "mine", mustNode(t, s, mine.ID).Body)
	assert.Error(t, s.AdoptMemory(ctx, "mira", document.Adopted{ID: "../../etc", Name: "x", Type: document.NodePage}))
}
