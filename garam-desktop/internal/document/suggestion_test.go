package document_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

func TestSuggestion_IsPlacedAfterTheDocumentMovesAndAcceptedOverIt(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("Ship the hub on Friday.\n"))
	require.NoError(t, err)
	page := h.join(participant.OwnerID, d.ID)

	sg, err := h.Suggest(ctx, "mira", document.NewSuggestion{
		Document: d.ID, Version: 1, Old: "Friday", New: "Monday", Note: "the release moved",
	})
	require.NoError(t, err)
	assert.Equal(t, document.Range{Start: 16, End: 22}, sg.At)
	assert.Equal(t, &document.Range{Start: 16, End: 22}, sg.Place)

	require.NoError(t, page.push(page.edit(document.Op{Insert: "Plan: "})))
	all, err := h.Suggestions(ctx, d.ID)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, &document.Range{Start: 22, End: 28}, all[0].Place, "it moves with the text before it")

	_, err = h.DecideSuggestion(ctx, "juno", sg.ID, true)
	require.ErrorIs(t, err, document.ErrSuggestOnly, "a bot that only suggests accepts nothing")
	accepted, err := h.DecideSuggestion(ctx, participant.OwnerID, sg.ID, true)
	require.NoError(t, err)
	assert.Equal(t, document.StateAccepted, accepted.State)
	assert.Equal(t, participant.OwnerID, accepted.DecidedBy)
	page.deliver()
	assert.Equal(t, "Plan: Ship the hub on Monday.\n", page.text())

	history, err := h.History(ctx, d.ID)
	require.NoError(t, err)
	last := history[len(history)-1]
	assert.Equal(t, document.KindSuggestion, last.Kind)
	assert.Equal(t, participant.OwnerID, last.Author)
	assert.Equal(t, "mira", last.From)
	assert.Equal(t, sg.ID, last.Source)
	_, err = h.DecideSuggestion(ctx, participant.OwnerID, sg.ID, true)
	require.ErrorIs(t, err, document.ErrDecided)
	all, err = h.Suggestions(ctx, d.ID)
	require.NoError(t, err)
	assert.Empty(t, all)

	undone, err := h.Undo(ctx, participant.OwnerID, d.ID, last.Number)
	require.NoError(t, err)
	assert.Equal(t, "Plan: Ship the hub on Friday.\n", undone.Content, "an accepted suggestion is undone")
}

func TestSuggestion_ThatNoLongerMergesIsShownAndRefused(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("Ship the hub on Friday.\n"))
	require.NoError(t, err)
	sg, err := h.Suggest(ctx, "mira", document.NewSuggestion{Document: d.ID, Old: "Friday", New: "Monday"})
	require.NoError(t, err)
	_, err = h.Change(ctx, participant.OwnerID, d.ID, textDraft("Ship the hub on Sunday.\n"))
	require.NoError(t, err)

	all, err := h.Suggestions(ctx, d.ID)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Nil(t, all[0].Place)
	_, err = h.DecideSuggestion(ctx, participant.OwnerID, sg.ID, true)
	require.ErrorIs(t, err, document.ErrConflict)
	all, err = h.Suggestions(ctx, d.ID)
	require.NoError(t, err)
	assert.Len(t, all, 1, "a refused accept leaves it open")

	refused, err := h.DecideSuggestion(ctx, participant.OwnerID, sg.ID, false)
	require.NoError(t, err)
	assert.Equal(t, document.StateRefused, refused.State)
}

func TestSuggestion_ItsAuthorWithdrawsItAndOthersWhoOnlySuggestCannot(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("abc"))
	require.NoError(t, err)
	sg, err := h.Suggest(ctx, "mira", document.NewSuggestion{Document: d.ID, At: &document.Range{Start: 3, End: 3}, New: "d"})
	require.NoError(t, err)
	assert.Empty(t, sg.Old)

	_, err = h.DecideSuggestion(ctx, "juno", sg.ID, false)
	require.ErrorIs(t, err, document.ErrSuggestOnly)
	withdrawn, err := h.DecideSuggestion(ctx, "mira", sg.ID, false)
	require.NoError(t, err)
	assert.Equal(t, document.StateWithdrawn, withdrawn.State)
}

func TestSuggestion_RefusesWhatItCannotPlace(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("one one two"))
	require.NoError(t, err)

	for name, c := range map[string]struct {
		suggestion document.NewSuggestion
		want       error
	}{
		"old text twice":      {document.NewSuggestion{Old: "one", New: "1"}, document.ErrOld},
		"old text absent":     {document.NewSuggestion{Old: "three", New: "3"}, document.ErrOld},
		"no old text or span": {document.NewSuggestion{New: "x"}, document.ErrOld},
		"a span past the end": {document.NewSuggestion{At: &document.Range{Start: 5, End: 40}, New: "x"}, document.ErrOld},
		"a version it lacks":  {document.NewSuggestion{Version: 7, Old: "two", New: "2"}, document.ErrUnknownVersion},
		"no change":           {document.NewSuggestion{Old: "two", New: "two"}, document.ErrNoChange},
		"a control character": {document.NewSuggestion{Old: "two", New: "\x00"}, document.ErrEncoding},
	} {
		t.Run(name, func(t *testing.T) {
			c.suggestion.Document = d.ID
			_, err := h.Suggest(ctx, "mira", c.suggestion)
			require.ErrorIs(t, err, c.want)
		})
	}
	_, err = h.Suggest(ctx, "mira", document.NewSuggestion{Document: d.ID, Old: "one two", New: "1 2"})
	require.NoError(t, err, "control: text that stands once")
}

func TestCopy_IsShownAsItsDifferenceAndAppliedOverWhatCameAfter(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("The intro.\nBody\nThe end of it.\n"))
	require.NoError(t, err)

	c, err := h.WriteCopy(ctx, "mira", document.NewCopy{Document: d.ID, Note: "a rewrite"})
	require.NoError(t, err)
	assert.Equal(t, "The intro.\nBody\nThe end of it.\n", c.Content, "a copy starts as its version")
	c, err = h.WriteCopy(ctx, "mira", document.NewCopy{ID: c.ID, Content: "The intro.\nA new body\nThe end of it.\n"})
	require.NoError(t, err)
	_, err = h.WriteCopy(ctx, "juno", document.NewCopy{ID: c.ID, Content: "mine"})
	require.ErrorIs(t, err, document.ErrNotAuthor)

	_, err = h.Change(ctx, participant.OwnerID, d.ID, textDraft("The intro!\nBody\nThe end of it.\n"))
	require.NoError(t, err)
	view, err := h.ViewCopy(ctx, c.ID)
	require.NoError(t, err)
	assert.True(t, view.Merges)
	assert.Equal(t, []document.Hunk{
		{Op: "equal", Text: "The intro!\n"}, {Op: "delete", Text: "Body\n"}, {Op: "insert", Text: "A new body\n"},
		{Op: "equal", Text: "The end of it.\n"},
	}, view.Diff)
	listed, err := h.Copies(ctx, d.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Empty(t, listed[0].Content)

	_, err = h.DecideCopy(ctx, "mira", c.ID, true)
	require.ErrorIs(t, err, document.ErrSuggestOnly)
	applied, err := h.DecideCopy(ctx, participant.OwnerID, c.ID, true)
	require.NoError(t, err)
	assert.Equal(t, document.StateAccepted, applied.State)
	got, err := h.Get(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, "The intro!\nA new body\nThe end of it.\n", got.Content)
	history, err := h.History(ctx, d.ID)
	require.NoError(t, err)
	last := history[len(history)-1]
	assert.Equal(t, document.KindCopy, last.Kind)
	assert.Equal(t, "mira", last.From)

	undone, err := h.Undo(ctx, participant.OwnerID, d.ID, last.Number)
	require.NoError(t, err)
	assert.Equal(t, "The intro!\nBody\nThe end of it.\n", undone.Content)
}

func TestCopy_ThatNoLongerMergesIsShownAgainstItsVersion(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("Intro\nBody\nEnd\n"))
	require.NoError(t, err)
	c, err := h.WriteCopy(ctx, "mira", document.NewCopy{Document: d.ID, Content: "Intro\nA new body\nEnd\n"})
	require.NoError(t, err)
	_, err = h.Change(ctx, participant.OwnerID, d.ID, textDraft("Intro\nThe owner's body\nEnd\n"))
	require.NoError(t, err)

	view, err := h.ViewCopy(ctx, c.ID)
	require.NoError(t, err)
	assert.False(t, view.Merges)
	assert.Contains(t, view.Diff, document.Hunk{Op: "insert", Text: "A new body\n"})
	_, err = h.DecideCopy(ctx, participant.OwnerID, c.ID, true)
	require.ErrorIs(t, err, document.ErrConflict)

	c, err = h.WriteCopy(ctx, "mira", document.NewCopy{ID: c.ID, Version: 2, Content: "Intro\nA new body\nEnd\n"})
	require.NoError(t, err, "its author writes it again over the latest")
	_, err = h.DecideCopy(ctx, participant.OwnerID, c.ID, true)
	require.NoError(t, err)
	got, err := h.Get(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, "Intro\nA new body\nEnd\n", got.Content)
}

func TestSuggestionsAt_AnswersTheCheckpointVersionAndStateVectorTheirPlacesRefer(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("Ship the hub on Friday.\n"))
	require.NoError(t, err)
	page := h.join(participant.OwnerID, d.ID)
	_, err = h.Suggest(ctx, "mira", document.NewSuggestion{
		Document: d.ID, Version: 1, Old: "Friday", New: "Monday", Note: "the release moved",
	})
	require.NoError(t, err)

	require.NoError(t, page.push(page.edit(document.Op{Insert: "Plan: "})))
	first, err := h.SuggestionsAt(ctx, d.ID)
	require.NoError(t, err)
	vector, err := page.content.StateVector()
	require.NoError(t, err)
	assert.Equal(t, 2, first.Version, "the live edit is checkpointed with the places")
	assert.Equal(t, vector, first.StateVector, "the vector holds the edit the places include")
	assert.NotEmpty(t, first.Snapshot)
	require.Len(t, first.Suggestions, 1)
	assert.Equal(t, &document.Range{Start: 22, End: 28}, first.Suggestions[0].Place)

	require.NoError(t, page.push(page.edit(document.Op{Insert: "Hub "})))
	second, err := h.SuggestionsAt(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, second.Version)
	assert.NotEqual(t, first.StateVector, second.StateVector)
	assert.NotEqual(t, first.Snapshot, second.Snapshot)
	assert.Equal(t, &document.Range{Start: 26, End: 32}, second.Suggestions[0].Place)

	_, err = h.SuggestionsAt(ctx, "missing")
	assert.Equal(t, errorx.KindNotFound, errorx.KindOf(err))
}
