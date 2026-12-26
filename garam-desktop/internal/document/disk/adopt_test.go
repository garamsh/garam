package disk_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestAdoptMemory_DoesNotWriteAgainWhatWasForgotten(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	a := document.Adopted{ID: uuid.NewString(), Name: "Owner", Type: document.NodePage, Body: "mornings", Moved: true}
	assert.ErrorIs(t, s.AdoptMemory(ctx, "mira", a), document.ErrMissing,
		"a page this folder never held is not said to be forgotten")

	a.Moved = false
	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	a.Moved = true
	require.NoError(t, s.AdoptMemory(ctx, "mira", a), "one still held is written as before")
	require.NoError(t, s.Forget(ctx, "mira", a.ID))

	assert.ErrorIs(t, s.AdoptMemory(ctx, "mira", a), document.ErrForgotten)
	top, err := s.Memory(ctx, "mira", "", "")
	require.NoError(t, err)
	assert.Empty(t, top)
}

func TestAdoptMemory_TakesANewTitleWhereThisCopyHasNoChange(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	a := document.Adopted{ID: uuid.NewString(), Name: "Owner", Type: document.NodePage, Body: "mornings"}
	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	a.Name = "Boss"

	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	assert.Equal(t, "Boss", mustNode(t, s, a.ID).Name)
	require.NoError(t, s.AdoptMemory(ctx, "mira", a), "written again it changes nothing")

	a.Name = "Chief"
	assert.ErrorIs(t, s.AdoptMemory(ctx, "mira", a), document.ErrConflict, "this copy changed since")
	assert.Equal(t, "Boss", mustNode(t, s, a.ID).Name)
}

func TestAdoptMemory_NumbersCutsAndKeepsToTheDepthOfTheTree(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	add := func(a document.Adopted) document.Node {
		a.ID = uuid.NewString()
		require.NoError(t, s.AdoptMemory(ctx, "mira", a))
		return mustNode(t, s, a.ID)
	}
	first := add(document.Adopted{Name: "Note", Type: document.NodePage, Body: "one"})
	second := add(document.Adopted{Name: "Note", Type: document.NodePage, Body: "two"})
	assert.Equal(t, "Note", first.Name)
	assert.Equal(t, "Note (2)", second.Name)

	long := add(document.Adopted{Name: strings.Repeat("가", document.MaxNameRunes+1), Type: document.NodePage})
	assert.Equal(t, document.MaxNameRunes-8, utf8.RuneCountInString(long.Name))
	assert.Equal(t, "page", add(document.Adopted{Name: " .. ", Type: document.NodePage}).Name)

	drawer := add(document.Adopted{Name: "Work", Type: document.NodeDrawer})
	under := add(document.Adopted{Under: drawer.ID, Name: "Deeper", Type: document.NodeDrawer})
	assert.Equal(t, document.NodeDrawer, drawer.Type)
	assert.Equal(t, document.NodePage, under.Type, "a drawer in a drawer is past the depth")
	assert.Equal(t, drawer.Path, under.Parent)
}

func TestForget_KeepsThatAPageWasDeletedForMemoryAlone(t *testing.T) {
	s, root := open(t)
	ctx := t.Context()
	deleted := func() []os.DirEntry {
		kept, err := os.ReadDir(filepath.Join(root, "forgotten"))
		if !errors.Is(err, fs.ErrNotExist) {
			require.NoError(t, err)
		}
		return kept
	}
	mine := create(t, s, document.NodeDraft{Name: "Diary", Body: ptr("mine")})
	_, err := s.TrashNode(ctx, "owner", mine.ID)
	require.NoError(t, err)
	require.NoError(t, s.PurgeNode(ctx, mine.ID))
	require.Empty(t, deleted())

	a := document.Adopted{ID: uuid.NewString(), Name: "Owner", Type: document.NodePage, Body: "mornings"}
	require.NoError(t, s.AdoptMemory(ctx, "mira", a))
	require.NoError(t, s.Forget(ctx, "mira", a.ID))

	assert.Len(t, deleted(), 1)
}
