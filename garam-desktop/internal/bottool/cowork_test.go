package bottool_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// personalCowork is a bot of the owner's tools over a personal Cowork
// in a new folder, with the messages it sends.
func personalCowork(t *testing.T) (bottool.Service, *disk.Store, *messages) {
	t.Helper()
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{Nodes: store}}, &servers{}, nil, never)
	return s, store, sent
}

// written reads a write's answer.
func written(t *testing.T, a bottool.Answer) (out struct {
	ID      string   `json:"id"`
	Path    string   `json:"path"`
	Version int      `json:"version"`
	Woke    []string `json:"woke"`
}) {
	t.Helper()
	require.False(t, a.Failed, a.Text)
	require.NoError(t, json.Unmarshal([]byte(a.Text), &out))
	return out
}

// TestCowork_ABotFindsActsAndWakesInThePersonalCowork holds ADR-0295 on
// this PC: a bot of the owner's makes and finds nodes as itself, reads
// one as markdown with its links and backlinks, and a node that newly
// names another bot wakes it with a chat from the bot that wrote it.
func TestCowork_ABotFindsActsAndWakesInThePersonalCowork(t *testing.T) {
	s, store, sent := personalCowork(t)
	ctx := t.Context()

	plan := written(t, s.Call(ctx, call(bottool.CreatePage, `{"name":"Plan","body":"Ship it."}`)))
	assert.Equal(t, "Plan", plan.Path)
	n, err := store.Node(ctx, plan.ID)
	require.NoError(t, err)
	assert.Equal(t, "mira", n.Author, "the bot writes as itself")

	notes := written(t, s.Call(ctx, call(bottool.CreatePage,
		`{"name":"Notes","body":"See [Plan](node:`+plan.ID+`), [@Noor](person:noor) and [@Owner](person:owner)."}`)))
	assert.Equal(t, []string{"noor"}, notes.Woke, "a bot is woken, the owner is not")
	require.Len(t, sent.drafts, 1)
	assert.Equal(t, message.Draft{
		Kind: message.KindChat, Sender: "mira", Recipient: "noor", Task: "t1",
		Body: `You are mentioned in "Notes" (Notes), Cowork node ` + notes.ID + ".",
	}, sent.drafts[0])

	found := s.Call(ctx, call(bottool.FindInCowork, `{"query":"ship"}`))
	require.False(t, found.Failed, found.Text)
	assert.Contains(t, found.Text, "[Plan](node:"+plan.ID+") · page · Plan")

	read := s.Call(ctx, call(bottool.ReadNode, `{"id":"`+plan.ID+`","follow":true}`))
	require.False(t, read.Failed, read.Text)
	assert.Contains(t, read.Text, "# Plan")
	assert.Contains(t, read.Text, "Ship it.")
	assert.Contains(t, read.Text, "## Backlinks\n\n- [Notes](node:"+notes.ID+")")
	assert.Contains(t, read.Text, "### Notes\n\nSee [Plan]", "a followed backlink is read whole")

	edited := written(t, s.Call(ctx, call(bottool.EditNode, `{"id":"`+notes.ID+`","body":"Again [@Noor](person:noor)."}`)))
	assert.Empty(t, edited.Woke, "a bot already mentioned is not woken again")
	assert.Equal(t, 2, edited.Version)
}

// TestCowork_TypedToolsWriteAMeetingATodoAndARoom holds the typed
// tools: a meeting takes notes, a to-do is assigned and finished
// through its drawer's fields, and a post is added to a room as the
// bot's.
func TestCowork_TypedToolsWriteAMeetingATodoAndARoom(t *testing.T) {
	s, store, sent := personalCowork(t)
	ctx := t.Context()
	_, err := store.CreateNode(ctx, "owner", document.NodeDraft{Name: "Tasks", Type: document.NodeDrawer, Drawer: &document.Drawer{
		DefaultType: document.NodeTodo, View: document.ViewList, Fields: []document.Field{
			{Name: "Owner", Kind: document.FieldPerson}, {Name: "State", Kind: document.FieldSelect, Options: []string{"Open", "Done"}},
		},
	}})
	require.NoError(t, err)

	todo := written(t, s.Call(ctx, call(bottool.AddTodo, `{"parent":"Tasks","name":"Ship","properties":{"State":"Open"}}`)))
	n, err := store.Node(ctx, todo.ID)
	require.NoError(t, err)
	assert.Equal(t, "mira", n.Todo.Accountable, "a to-do assigned to no one answers through its writer")

	assigned := written(t, s.Call(ctx, call(bottool.AssignTodo, `{"id":"`+todo.ID+`","who":"noor"}`)))
	assert.Equal(t, []string{"noor"}, assigned.Woke)
	assert.Contains(t, sent.drafts[0].Body, "names you")
	n, err = store.Node(ctx, todo.ID)
	require.NoError(t, err)
	assert.Equal(t, "noor", n.Todo.Accountable, "the accountable follows the new assignee")

	written(t, s.Call(ctx, call(bottool.FinishTodo, `{"id":"`+todo.ID+`"}`)))
	n, err = store.Node(ctx, todo.ID)
	require.NoError(t, err)
	assert.Equal(t, document.Properties{"Owner": "noor", "State": "Done"}, n.Properties)

	mine := written(t, s.Call(ctx, call(bottool.AssignTodo, `{"id":"`+todo.ID+`","who":"me"}`)))
	assert.Empty(t, mine.Woke, "the bot does not wake itself")
	n, err = store.Node(ctx, todo.ID)
	require.NoError(t, err)
	assert.Equal(t, "mira", n.Todo.Accountable, "a to-do given to the bot makes the bot answer for it")

	meeting := written(t, s.Call(ctx, call(bottool.ScheduleMeeting, `{"name":"Standup","body":"Agenda"}`)))
	written(t, s.Call(ctx, call(bottool.WriteMeetingNotes, `{"id":"`+meeting.ID+`","notes":"We ship Friday."}`)))
	n, err = store.Node(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, "Agenda\n\n## Notes\n\nWe ship Friday.\n", n.Body)
	wrong := s.Call(ctx, call(bottool.PostInRoom, `{"id":"`+meeting.ID+`","text":"hi"}`))
	assert.True(t, wrong.Failed, "a meeting is no room")

	room, err := store.CreateNode(ctx, "owner", document.NodeDraft{Name: "Lobby", Type: document.NodeChatRoom})
	require.NoError(t, err)
	written(t, s.Call(ctx, call(bottool.PostInRoom, `{"id":"`+room.ID+`","text":"Hello"}`)))
	n, err = store.Node(ctx, room.ID)
	require.NoError(t, err)
	assert.Equal(t, "[@mira](person:mira): Hello\n", n.Body)
}

// TestCowork_ABotKeepsItsOwnMemory holds that a bot remembers, recalls,
// revises and forgets in its own drawer, and finds nothing of
// another's.
func TestCowork_ABotKeepsItsOwnMemory(t *testing.T) {
	s, store, _ := personalCowork(t)
	ctx := t.Context()
	secret := "noor's"
	theirs, err := store.Remember(ctx, "noor", document.NodeDraft{Name: "Secret", Body: &secret})
	require.NoError(t, err)

	kept := written(t, s.Call(ctx, call(bottool.Remember, `{"name":"Owner","body":"prefers mornings"}`)))
	assert.Equal(t, ".memory/mira/Owner", kept.Path)
	recalled := s.Call(ctx, call(bottool.Recall, `{"query":"mornings"}`))
	require.False(t, recalled.Failed, recalled.Text)
	assert.Contains(t, recalled.Text, "[Owner](node:"+kept.ID+")")
	written(t, s.Call(ctx, call(bottool.ReviseMemory, `{"id":"`+kept.ID+`","body":"prefers evenings"}`)))
	assert.Contains(t, s.Call(ctx, call(bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)).Text, "prefers evenings")

	assert.True(t, s.Call(ctx, call(bottool.ReadMemory, `{"id":"`+theirs.ID+`"}`)).Failed, "another bot's memory")
	assert.True(t, s.Call(ctx, call(bottool.ReadNode, `{"id":"`+theirs.ID+`"}`)).Failed, "is not read as a node")
	assert.True(t, s.Call(ctx, call(bottool.FindInCowork, `{"under":".memory/noor"}`)).Failed, "nor listed")
	assert.NotContains(t, s.Call(ctx, call(bottool.FindInCowork, `{"query":"noor"}`)).Text, "Secret", "nor found")

	forgot := s.Call(ctx, call(bottool.Forget, `{"id":"`+kept.ID+`"}`))
	require.False(t, forgot.Failed, forgot.Text)
	assert.True(t, s.Call(ctx, call(bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)).Failed)
}

// orgCowork is an organization's Cowork that records whom it was asked
// as.
type orgCowork struct {
	bottool.Cowork
	asked []string
}

func (o *orgCowork) Search(_ context.Context, bot, _, _ string) ([]document.Node, error) {
	o.asked = append(o.asked, bot)
	return []document.Node{{ID: "n1", Name: "Roadmap", Type: document.NodePage, Path: "Plans/Roadmap"}}, nil
}

// TestCowork_ARegisteredBotWorksInItsOrganizationsCowork holds that a
// bot registered with an organization is served the Cowork's tools over
// the organization's Cowork, and a bot of the owner's over the personal
// one.
func TestCowork_ARegisteredBotWorksInItsOrganizationsCowork(t *testing.T) {
	org := &orgCowork{}
	s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Organization: org}, &servers{}, nil, always)
	found := s.Call(t.Context(), call(bottool.FindInCowork, `{"query":"road"}`))
	require.False(t, found.Failed, found.Text)
	assert.Contains(t, found.Text, "[Roadmap](node:n1) · page · Plans/Roadmap")
	assert.Equal(t, []string{"mira"}, org.asked)

	owners := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Organization: org}, &servers{}, nil, never)
	assert.True(t, owners.Call(t.Context(), call(bottool.FindInCowork, `{"query":"road"}`)).Failed,
		"a bot of the owner's is not served the organization's Cowork")
}
