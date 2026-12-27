package bottool_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// hiddenAway begins what a list says in place of the words of an item that
// began on another of the owner's devices.
const hiddenAway = "[Hidden: it began on another of your owner's devices"

// itemsAway is a letter, a document and a page that began away, and the
// tools that read them.
type itemsAway struct {
	bottool.Service
	sent      *messages
	documents *documents
}

func newItemsAway(t *testing.T, kept func(context.Context, string) (bool, error)) itemsAway {
	t.Helper()
	sent := &messages{inbox: []message.Mail{{Message: message.Message{
		ID: "m1", Sender: "noor", Body: "rumour", Marks: message.MarkAway,
	}}}}
	held := newDocuments()
	s := bottool.NewService(sent, twoBots{}, held, newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalComments: &comments{}}, &servers{}, nil, never,
		bottool.WithKeptHere(kept))
	require.NoError(t, sent.MarkItems(t.Context(), []string{"d1", "p1"}, message.MarkAway))
	return itemsAway{Service: s, sent: sent, documents: held}
}

// TestCall_WhatBeganAwayIsGivenAndMarksTheTurn holds that a list gives such
// an item, and that the turn it was given to began away from then on.
func TestCall_WhatBeganAwayIsGivenAndMarksTheTurn(t *testing.T) {
	s := newItemsAway(t, never)
	for _, one := range []struct{ name, arguments, says string }{
		{bottool.ListInbox, `{}`, "rumour"},
		{bottool.ReadMail, `{"id":"m1"}`, "rumour"},
		{bottool.ListDocuments, `{}`, "next steps"},
		{bottool.ReadDocument, `{"id":"d1"}`, "next steps"},
	} {
		a := s.Call(t.Context(), in(one.name, one.name, one.arguments))

		succeeded(t, a)
		assert.Contains(t, a.Text, one.says, one.name)
		marks, err := s.sent.TurnMarked(t.Context(), "mira", one.name)
		require.NoError(t, err)
		assert.Equal(t, message.MarkAway, marks, one.name)
	}
}

// TestCall_ABotKeptHereIsGivenNothingThatBeganAway holds ADR-0457 decision
// 22 in a turn that began at the PC.
func TestCall_ABotKeptHereIsGivenNothingThatBeganAway(t *testing.T) {
	var unknown error
	s := newItemsAway(t, func(_ context.Context, bot string) (bool, error) { return bot == "mira", unknown })
	for _, one := range []struct{ name, arguments, hides string }{
		{bottool.ListInbox, `{}`, "rumour"},
		{bottool.ListInbox, `{}`, "Plan"},
		{bottool.ListDocuments, `{}`, "next steps"},
	} {
		a := s.Call(t.Context(), in("t1", one.name, one.arguments))

		succeeded(t, a)
		assert.Contains(t, a.Text, hiddenAway, one.name)
		assert.NotContains(t, a.Text, one.hides, one.name)
	}
	for name, arguments := range map[string]string{
		bottool.ReadMail: `{"id":"m1"}`, bottool.ReadDocument: `{"id":"d1"}`, bottool.ListVersions: `{"id":"d1"}`,
		bottool.ChangeDocument: `{"id":"d1","title":"Changed"}`, bottool.ListComments: `{"page":"p1"}`,
	} {
		a := s.Call(t.Context(), in("t1", name, arguments))

		assert.True(t, a.Failed, name)
		assert.Contains(t, a.Text, "it began on another of your owner's devices", name)
		assert.NotContains(t, a.Text, "rumour", name)
	}
	assert.Empty(t, s.documents.writers, "it wrote nothing of it")
	marks, err := s.sent.TurnMarked(t.Context(), "mira", "t1")
	require.NoError(t, err)
	assert.Zero(t, marks, "it was given nothing")

	// Where that is not known it is given nothing either.
	unknown = errors.New("not known now")
	for _, name := range []string{bottool.ListInbox, bottool.ListDocuments} {
		assert.True(t, s.Call(t.Context(), in("t1", name, `{}`)).Failed, name)
	}
}

// TestCall_ADrawerThatBeganAwayIsNamedAsItsItemsAreGiven holds that the
// path of what it holds gives a kept bot no name of it, and marks the turn
// of a bot that it gives the name to.
func TestCall_ADrawerThatBeganAwayIsNamedAsItsItemsAreGiven(t *testing.T) {
	for _, kept := range []bool{true, false} {
		s, store, sent := personalCowork(t,
			bottool.WithKeptHere(func(context.Context, string) (bool, error) { return kept, nil }))
		ctx := t.Context()
		drawer, err := store.CreateNode(ctx, "owner", document.NodeDraft{Name: "Rumour", Type: document.NodeDrawer})
		require.NoError(t, err)
		body := "tea"
		page, err := store.CreateNode(ctx, "owner",
			document.NodeDraft{Name: "Plan", Parent: "Rumour", Type: document.NodePage, Body: &body})
		require.NoError(t, err)
		require.NoError(t, sent.MarkItems(ctx, []string{drawer.ID}, message.MarkAway))

		for name, arguments := range map[string]string{
			hubtool.ReadNode: `{"id":"` + page.ID + `"}`, hubtool.FindInCowork: `{"query":"tea"}`,
			hubtool.EditNode: `{"id":"` + page.ID + `","version":1,"body":"green tea"}`,
		} {
			a := s.Call(ctx, in(name, name, arguments))

			succeeded(t, a)
			marks, err := sent.TurnMarked(ctx, "mira", name)
			require.NoError(t, err)
			if kept {
				assert.NotContains(t, a.Text, "Rumour", name)
				assert.Contains(t, a.Text, "~"+drawer.ID+"/Plan", name)
				assert.Zero(t, marks, name)
				continue
			}
			assert.Contains(t, a.Text, "Rumour/Plan", name)
			assert.Equal(t, message.MarkAway, marks, name)
		}
	}
}

// TestCall_AwayMarksWhatATurnWrites holds that the mark goes on by the
// Cowork and its tasks.
func TestCall_AwayMarksWhatATurnWrites(t *testing.T) {
	ctx := t.Context()
	pages, _, sent := personalCowork(t)
	require.NoError(t, sent.MarkTurn(ctx, "mira", "away", message.MarkAway))
	written(t, pages.Call(ctx, in("away", bottool.CreatePage, `{"name":"Heard","body":"rumour"}`)))
	found := pages.Call(ctx, in("t1", bottool.FindInCowork, `{"query":"rumour"}`))
	succeeded(t, found)
	assert.Contains(t, found.Text, "Heard")
	marks, err := sent.TurnMarked(ctx, "mira", "t1")
	require.NoError(t, err)
	assert.Equal(t, message.MarkAway, marks, "a search that gives it")

	tasks, _, _, sent := tasksOfMira(t)
	require.NoError(t, sent.MarkTurn(ctx, "mira", "away", message.MarkAway))
	answered(t, tasks.Call(ctx, in("away", tasktool.GiveTask, `{"to":"noor","title":"Pay"}`)))
	listed := tasks.Call(ctx, in("t1", tasktool.ListTasks, `{}`))
	succeeded(t, listed)
	assert.Contains(t, listed.Text, "Pay")
	marks, err = sent.TurnMarked(ctx, "mira", "t1")
	require.NoError(t, err)
	assert.Equal(t, message.MarkAway, marks, "a list that gives it")
}
