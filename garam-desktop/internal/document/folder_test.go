package document_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestAccess_FolderRulesHoldForPeopleAndBotsAlike(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	team, err := h.CreateFolder(ctx, participant.OwnerID, document.NewFolder{Name: " Team "})
	require.NoError(t, err)
	assert.Equal(t, "Team", team.Name)
	notes, err := h.CreateFolder(ctx, participant.OwnerID, document.NewFolder{Name: "Notes", Parent: team.ID})
	require.NoError(t, err)
	top, err := h.Create(ctx, participant.OwnerID, textDraft("top"))
	require.NoError(t, err)
	inside, err := h.Create(ctx, participant.OwnerID, document.Draft{
		Title: "Inside", Content: "inside", Format: document.FormatText, Folder: notes.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, notes.ID, inside.Folder)

	level := func(who, id string) document.Level {
		t.Helper()
		l, err := h.Access(ctx, who, id)
		require.NoError(t, err)
		return l
	}
	assert.Equal(t, document.LevelEdit, level(participant.OwnerID, inside.ID), "the owner edits by default")
	assert.Equal(t, document.LevelSuggest, level("mira", inside.ID), "a bot suggests by default")

	require.NoError(t, h.SetRule(ctx, participant.OwnerID, document.Rule{
		Folder: team.ID, Participant: "mira", Level: document.LevelEdit,
	}))
	assert.Equal(t, document.LevelEdit, level("mira", inside.ID), "a rule holds in the folders inside")
	assert.Equal(t, document.LevelSuggest, level("mira", top.ID), "and nowhere else")
	_, err = h.Change(ctx, "mira", inside.ID, document.Draft{
		Title: "Inside", Content: "mira's", Format: document.FormatText,
	})
	require.NoError(t, err)

	require.NoError(t, h.SetRule(ctx, participant.OwnerID, document.Rule{
		Folder: notes.ID, Participant: participant.OwnerID, Level: document.LevelSuggest,
	}))
	assert.Equal(t, document.LevelSuggest, level(participant.OwnerID, inside.ID), "the nearest rule wins")
	_, err = h.Change(ctx, participant.OwnerID, inside.ID, textDraft("the owner's"))
	require.ErrorIs(t, err, document.ErrSuggestOnly, "the owner is held to a rule as a bot is")
	page := h.join(participant.OwnerID, inside.ID)
	assert.Equal(t, document.LevelSuggest, page.session.Level)
	require.ErrorIs(t, page.push(page.edit(document.Op{Insert: "x"})), document.ErrSuggestOnly)

	require.NoError(t, h.SetRule(ctx, participant.OwnerID, document.Rule{
		Folder: notes.ID, Participant: participant.OwnerID,
	}))
	assert.Equal(t, document.LevelEdit, level(participant.OwnerID, inside.ID), "a rule removed holds no more")

	folders, rules, err := h.Folders(ctx)
	require.NoError(t, err)
	assert.Empty(t, rules)
	require.Len(t, folders, 2)
	assert.Equal(t, []document.Rule{{Folder: team.ID, Participant: "mira", Level: document.LevelEdit}},
		folders[1].Rules)
}

func TestAccess_ABotEditsWhatItCreated(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	own, err := h.CreateFolder(ctx, "mira", document.NewFolder{Name: "mira's"})
	require.NoError(t, err)
	inOwn, err := h.Create(ctx, participant.OwnerID, document.Draft{
		Title: "In mira's", Content: "x", Format: document.FormatText, Folder: own.ID,
	})
	require.NoError(t, err)
	written, err := h.Create(ctx, "mira", textDraft("mira wrote"))
	require.NoError(t, err)

	for _, id := range []string{inOwn.ID, written.ID} {
		l, err := h.Access(ctx, "mira", id)
		require.NoError(t, err)
		assert.Equal(t, document.LevelEdit, l)
		l, err = h.Access(ctx, "juno", id)
		require.NoError(t, err)
		assert.Equal(t, document.LevelSuggest, l, "control: another bot only suggests there")
	}
	require.NoError(t, h.SetRule(ctx, participant.OwnerID, document.Rule{
		Participant: "mira", Level: document.LevelSuggest,
	}))
	l, err := h.Access(ctx, "mira", written.ID)
	require.NoError(t, err)
	assert.Equal(t, document.LevelSuggest, l, "a rule at the top outweighs having written it")
}

func TestFolders_OnlyTheOwnerArrangesThem(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	a, err := h.CreateFolder(ctx, participant.OwnerID, document.NewFolder{Name: "A"})
	require.NoError(t, err)
	b, err := h.CreateFolder(ctx, participant.OwnerID, document.NewFolder{Name: "B", Parent: a.ID})
	require.NoError(t, err)
	d, err := h.Create(ctx, participant.OwnerID, textDraft("x"))
	require.NoError(t, err)

	require.ErrorIs(t, h.SetRule(ctx, "mira", document.Rule{Participant: "mira", Level: document.LevelEdit}),
		document.ErrOwnerOnly)
	_, err = h.Move(ctx, "mira", d.ID, a.ID)
	require.ErrorIs(t, err, document.ErrOwnerOnly)
	_, err = h.ChangeFolder(ctx, "mira", a.ID, document.NewFolder{Name: "A2"})
	require.ErrorIs(t, err, document.ErrOwnerOnly)
	require.ErrorIs(t, h.RemoveFolder(ctx, "mira", b.ID), document.ErrOwnerOnly)
	require.ErrorIs(t, h.Remove(ctx, "mira", d.ID), document.ErrOwnerOnly)

	_, err = h.ChangeFolder(ctx, participant.OwnerID, a.ID, document.NewFolder{Name: "A", Parent: b.ID})
	require.ErrorIs(t, err, document.ErrFolderLoop)
	_, err = h.ChangeFolder(ctx, participant.OwnerID, a.ID, document.NewFolder{Name: " "})
	require.ErrorIs(t, err, document.ErrFolderName)
	require.ErrorIs(t, h.SetRule(ctx, participant.OwnerID, document.Rule{Participant: "mira", Level: "all"}),
		document.ErrLevel)
	require.ErrorIs(t, h.SetRule(ctx, participant.OwnerID, document.Rule{
		Folder: "none", Participant: "mira", Level: document.LevelEdit,
	}), document.ErrUnknownFolder)
	_, err = h.Create(ctx, participant.OwnerID, document.Draft{
		Title: "x", Format: document.FormatText, Folder: "none",
	})
	require.ErrorIs(t, err, document.ErrUnknownFolder)

	moved, err := h.Move(ctx, participant.OwnerID, d.ID, b.ID)
	require.NoError(t, err)
	assert.Equal(t, b.ID, moved.Folder)
	require.ErrorIs(t, h.RemoveFolder(ctx, participant.OwnerID, b.ID), document.ErrFolderNotEmpty)
	renamed, err := h.ChangeFolder(ctx, participant.OwnerID, b.ID, document.NewFolder{Name: "B2"})
	require.NoError(t, err)
	assert.Equal(t, document.Folder{
		ID: b.ID, Name: "B2", Creator: participant.OwnerID, CreatedAt: start,
	}, renamed, "moved to the top")
	_, err = h.Move(ctx, participant.OwnerID, d.ID, "")
	require.NoError(t, err)
	require.NoError(t, h.RemoveFolder(ctx, participant.OwnerID, b.ID))
	folders, _, err := h.Folders(ctx)
	require.NoError(t, err)
	assert.Len(t, folders, 1)
}
