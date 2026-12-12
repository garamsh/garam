package document_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// editor is the page's editor joined to a document: a Yjs copy of its
// own, which takes the updates the hub sends other sessions once they
// are delivered.
type editor struct {
	h       *hub
	session document.Session
	content document.Content
	inbox   [][]byte
}

func (h *hub) join(who, id string) *editor {
	h.t.Helper()
	session, err := h.Join(h.t.Context(), who, id)
	require.NoError(h.t, err)
	content, err := h.engine.Open(session.State)
	require.NoError(h.t, err)
	h.t.Cleanup(content.Close)
	e := &editor{h: h, session: session, content: content}
	h.see = append(h.see, func(ev document.Event) {
		if ev.Kind == document.EventUpdate && ev.Document == session.Document && ev.Session != session.ID {
			e.inbox = append(e.inbox, ev.Update)
		}
	})
	return e
}

// edit makes delta in the editor's copy and answers the update, which
// is not yet pushed.
func (e *editor) edit(delta ...document.Op) []byte {
	e.h.t.Helper()
	update, err := e.content.Edit(delta)
	require.NoError(e.h.t, err)
	return update
}

func (e *editor) push(update []byte) error {
	return e.h.Push(e.h.t.Context(), e.session.ID, update)
}

// deliver applies the updates the hub sent the editor.
func (e *editor) deliver() {
	e.h.t.Helper()
	for _, u := range e.inbox {
		require.NoError(e.h.t, e.content.Apply(u))
	}
	e.inbox = nil
}

func (e *editor) text() string {
	e.h.t.Helper()
	text, err := e.content.Text()
	require.NoError(e.h.t, err)
	return text
}

func textDraft(content string) document.Draft {
	return document.Draft{Title: "Plan", Content: content, Format: document.FormatText}
}

func TestEditing_APersonAndABotEditAtOnceAndConverge(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, "mira", textDraft("Goals\nShip the hub\n"))
	require.NoError(t, err)
	page := h.join(participant.OwnerID, d.ID)
	second := h.join(participant.OwnerID, d.ID)
	read, err := h.Get(ctx, d.ID)
	require.NoError(t, err)

	// The person types at the top while the bot, which read version 1,
	// writes its change over it; neither has seen the other's.
	typed := page.edit(document.Op{Insert: "# "})
	changed, err := h.Change(ctx, "mira", d.ID, document.Draft{
		Title: read.Title, Format: read.Format, Version: read.Version,
		Content: "Goals\nShip the hub\nTest the hub\n",
	})
	require.NoError(t, err)
	assert.Equal(t, "Goals\nShip the hub\nTest the hub\n", changed.Content, "the person's typing is not recorded yet")
	require.NoError(t, page.push(typed))
	page.deliver()
	second.deliver()

	want := "# Goals\nShip the hub\nTest the hub\n"
	assert.Equal(t, want, page.text())
	assert.Equal(t, want, second.text())
	got, err := h.Get(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, want, got.Content)

	h.open()
	again := h.join(participant.OwnerID, d.ID)
	assert.Equal(t, want, again.text(), "the state outlives a restart")
}

func TestEditing_ABotChangeOverAnOldVersionIsMergedOrRefused(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, "mira", textDraft("one\ntwo\nthree\n"))
	require.NoError(t, err)
	_, err = h.Change(ctx, participant.OwnerID, d.ID, textDraft("one\ntwo\nthree\nfour\n"))
	require.NoError(t, err)

	merged, err := h.Change(ctx, "mira", d.ID, document.Draft{
		Title: "Plan", Format: document.FormatText, Version: 1, Content: "ONE\ntwo\nthree\n",
	})
	require.NoError(t, err)
	assert.Equal(t, "ONE\ntwo\nthree\nfour\n", merged.Content, "the owner's line stays")

	_, err = h.Change(ctx, "mira", d.ID, document.Draft{
		Title: "Plan", Format: document.FormatText, Version: 2, Content: "one?\ntwo\nthree\nfour\n",
	})
	require.ErrorIs(t, err, document.ErrConflict, "the line it changed has changed since")
	got, err := h.Get(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, merged, got, "a refused change keeps nothing")

	over, err := h.Change(ctx, "mira", d.ID, textDraft("written over"))
	require.NoError(t, err, "control: without a version, the change is written over the latest")
	assert.Equal(t, "written over", over.Content)
}

func TestEditing_LiveEditsBecomeAVersionAndShowWhoIsEditing(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("abc"))
	require.NoError(t, err)
	page := h.join(participant.OwnerID, d.ID)
	h.now = start.Add(time.Minute)

	require.NoError(t, page.push(page.edit(document.Op{Retain: 3}, document.Op{Insert: "d"})))
	require.NoError(t, page.push(page.edit(document.Op{Retain: 4}, document.Op{Insert: "e"})))
	editors, err := h.Editors(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, []document.Editor{{Participant: participant.OwnerID, Since: start}}, editors)

	h.now = start.Add(2 * time.Minute)
	_, err = h.Change(ctx, "mira", d.ID, document.Draft{
		Title: "Plan", Format: document.FormatText, Version: 1, Content: "abc!",
	})
	require.ErrorIs(t, err, document.ErrSuggestOnly, "mira did not write it")
	_, err = h.Suggest(ctx, "mira", document.NewSuggestion{Document: d.ID, Old: "abcde", New: "ABCDE"})
	require.NoError(t, err)

	history, err := h.History(ctx, d.ID)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, document.Version{
		Number: 2, Kind: document.KindEdit, Author: participant.OwnerID, AuthorKind: "person",
		At: start.Add(2 * time.Minute), Title: "Plan", Format: document.FormatText,
	}, history[1], "the live edits are one version, recorded as the suggestion read it")
	editors, err = h.Editors(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, []document.Editor{
		{Participant: participant.OwnerID, Since: start},
		{Participant: "mira", Since: start.Add(2 * time.Minute)},
	}, editors)

	h.now = start.Add(2*time.Minute + document.EditingWindow + time.Second)
	require.NoError(t, h.Leave(ctx, page.session.ID))
	editors, err = h.Editors(ctx, d.ID)
	require.NoError(t, err)
	assert.Empty(t, editors)
	require.ErrorIs(t, page.push(page.edit(document.Op{Insert: "x"})), document.ErrUnknownSession)
}

func TestEditing_OneReadAnswersEveryDocumentBeingEdited(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	open, err := h.Create(ctx, participant.OwnerID, textDraft("abc"))
	require.NoError(t, err)
	_, err = h.Create(ctx, participant.OwnerID, textDraft("def"))
	require.NoError(t, err)
	// Writing a document makes its writer an editor for a while, so the
	// one nobody joins is listed only until that has passed.
	joined := start.Add(document.EditingWindow + time.Second)
	h.now = joined
	page := h.join(participant.OwnerID, open.ID)

	editing, err := h.Editing(ctx)
	require.NoError(t, err)
	assert.Equal(t, []document.Editing{
		{Document: open.ID, Editors: []document.Editor{{Participant: participant.OwnerID, Since: joined}}},
	}, editing, "the document nobody edits is not listed")

	h.now = joined.Add(document.EditingWindow + time.Second)
	require.NoError(t, h.Leave(ctx, page.session.ID))
	editing, err = h.Editing(ctx)
	require.NoError(t, err)
	assert.Empty(t, editing)
}

func TestEditing_SeveralDocumentsAreListedByIDAndTheirEditorsByWhenTheyJoined(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	first, err := h.Create(ctx, participant.OwnerID, textDraft("abc"))
	require.NoError(t, err)
	second, err := h.Create(ctx, participant.OwnerID, textDraft("def"))
	require.NoError(t, err)
	h.now = start.Add(document.EditingWindow + time.Second)
	late := h.now.Add(time.Minute)

	// Mira joins the second document before the owner, and the owner joins the
	// first twice: the earlier join is the one that counts.
	h.now = late
	h.join("mira", second.ID)
	h.now = late.Add(time.Minute)
	h.join(participant.OwnerID, second.ID)
	h.now = late.Add(2 * time.Minute)
	h.join(participant.OwnerID, first.ID)
	h.now = late.Add(3 * time.Minute)
	h.join(participant.OwnerID, first.ID)

	editing, err := h.Editing(ctx)
	require.NoError(t, err)
	want := []document.Editing{
		{Document: first.ID, Editors: []document.Editor{{Participant: participant.OwnerID, Since: late.Add(2 * time.Minute)}}},
		{Document: second.ID, Editors: []document.Editor{
			{Participant: "mira", Since: late},
			{Participant: participant.OwnerID, Since: late.Add(time.Minute)},
		}},
	}
	slices.SortFunc(want, func(a, b document.Editing) int { return cmp.Compare(a.Document, b.Document) })
	assert.Equal(t, want, editing, "by document, and within one by who joined first")
	one, err := h.Editors(ctx, second.ID)
	require.NoError(t, err)
	assert.Equal(t, want[slices.IndexFunc(want, func(e document.Editing) bool { return e.Document == second.ID })].Editors, one)
}

func TestEditing_AnUpdateTheHubCannotKeepEndsTheSession(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("abc"))
	require.NoError(t, err)

	for name, update := range map[string]func(*editor) []byte{
		"bytes Yjs cannot decode": func(*editor) []byte { return []byte{0xff, 0xff, 0xff} },
		"content over the limit": func(e *editor) []byte {
			return e.edit(document.Op{Insert: strings.Repeat("x", document.MaxContentBytes)})
		},
		"a control character": func(e *editor) []byte { return e.edit(document.Op{Insert: "\x00"}) },
	} {
		t.Run(name, func(t *testing.T) {
			page := h.join(participant.OwnerID, d.ID)
			require.NoError(t, page.push(page.edit(document.Op{Insert: "-"})), "control: an update it keeps")

			require.ErrorIs(t, page.push(update(page)), document.ErrResync)
			require.ErrorIs(t, page.push(page.edit(document.Op{Insert: "y"})), document.ErrUnknownSession)
			again := h.join(participant.OwnerID, d.ID)
			assert.True(t, strings.HasSuffix(again.text(), "abc"), again.text())
			assert.NotContains(t, again.text(), "x")
			require.NoError(t, h.Leave(ctx, again.session.ID))
		})
	}
}

func TestEditing_ManyUpdatesAreFoldedIntoTheState(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft(""))
	require.NoError(t, err)
	page := h.join(participant.OwnerID, d.ID)
	for i := range 250 {
		require.NoError(t, page.push(page.edit(document.Op{Retain: i}, document.Op{Insert: "x"})))
	}
	var kept int
	require.NoError(t, h.db.QueryRowContext(ctx, "SELECT count(*) FROM document_updates").Scan(&kept))
	assert.Less(t, kept, 200)

	h.open()
	assert.Equal(t, strings.Repeat("x", 250), h.join(participant.OwnerID, d.ID).text())
}

func TestEditing_AnUndoTakesOutOneVersionOverWhatCameAfter(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, textDraft("one\ntwo\nthree\n"))
	require.NoError(t, err)
	page := h.join(participant.OwnerID, d.ID)
	_, err = h.Change(ctx, participant.OwnerID, d.ID, document.Draft{
		Title: "Plan v2", Format: document.FormatText, Content: "one\n2\nthree\n",
	})
	require.NoError(t, err)
	_, err = h.Change(ctx, participant.OwnerID, d.ID, document.Draft{
		Title: "Plan v2", Format: document.FormatText, Content: "one\n2\nthree\nfour\n",
	})
	require.NoError(t, err)

	undone, err := h.Undo(ctx, participant.OwnerID, d.ID, 2)
	require.NoError(t, err)
	assert.Equal(t, "one\ntwo\nthree\nfour\n", undone.Content)
	assert.Equal(t, "Plan", undone.Title, "the title it changed is put back")
	page.deliver()
	assert.Equal(t, undone.Content, page.text(), "the live editor is sent the undo")
	history, err := h.History(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, document.KindUndo, history[3].Kind)
	assert.Equal(t, 2, history[3].Undoes)

	redone, err := h.Undo(ctx, participant.OwnerID, d.ID, 4)
	require.NoError(t, err, "an undo is undone like any version")
	assert.Equal(t, "one\n2\nthree\nfour\n", redone.Content)

	_, err = h.Change(ctx, participant.OwnerID, d.ID, textDraft("rewritten"))
	require.NoError(t, err)
	_, err = h.Undo(ctx, participant.OwnerID, d.ID, 3)
	require.ErrorIs(t, err, document.ErrConflict, "the line version 3 added is gone")
	_, err = h.Undo(ctx, participant.OwnerID, d.ID, 1)
	require.ErrorIs(t, err, document.ErrFirstVersion)
	_, err = h.Undo(ctx, participant.OwnerID, d.ID, 99)
	require.ErrorIs(t, err, document.ErrUnknownVersion)
	_, err = h.Undo(ctx, "juno", d.ID, 6)
	require.ErrorIs(t, err, document.ErrSuggestOnly)
}
