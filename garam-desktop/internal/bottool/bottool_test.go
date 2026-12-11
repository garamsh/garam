package bottool_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// messages records the drafts it is given and refuses them as it is
// told.
type messages struct {
	drafts []message.Draft
	refuse error
}

func (m *messages) Send(_ context.Context, d message.Draft) (message.Message, error) {
	m.drafts = append(m.drafts, d)
	if m.refuse != nil {
		return message.Message{}, m.refuse
	}
	return message.Message{ID: "m1", State: message.StateSent}, nil
}

func (m *messages) Inbox(context.Context, string) ([]message.Mail, error) { return nil, nil }

func (m *messages) MarkRead(context.Context, string, string) error { return nil }

type participants struct{}

func (participants) List(context.Context) ([]participant.Participant, error) { return nil, nil }

// documents holds the one document d1, records who writes what, and
// refuses as it is told.
type documents struct {
	held    document.Document
	writers []string
	drafts  []document.Draft
	refuse  error
}

func newDocuments() *documents {
	return &documents{held: document.Document{
		Summary: document.Summary{
			ID: "d1", Title: "Plan", Description: "next steps", Format: document.FormatMarkdown,
			Author: "owner", Editor: "owner",
		},
		Content: "# Plan",
	}}
}

func (d *documents) List(context.Context) ([]document.Summary, error) {
	return []document.Summary{d.held.Summary}, nil
}

func (d *documents) Get(_ context.Context, id string) (document.Document, error) {
	if id != d.held.ID {
		return document.Document{}, document.ErrUnknown
	}
	return d.held, nil
}

func (d *documents) write(writer string, draft document.Draft) (document.Document, error) {
	d.writers, d.drafts = append(d.writers, writer), append(d.drafts, draft)
	if d.refuse != nil {
		return document.Document{}, d.refuse
	}
	return document.Document{Summary: document.Summary{ID: "d2", Title: draft.Title, Author: writer}}, nil
}

func (d *documents) Create(_ context.Context, author string, draft document.Draft) (document.Document, error) {
	return d.write(author, draft)
}

func (d *documents) Change(_ context.Context, editor, _ string, draft document.Draft) (document.Document, error) {
	return d.write(editor, draft)
}

func call(name, arguments string) bottool.Call {
	return bottool.Call{Bot: "mira", Task: "t1", Name: name, Arguments: json.RawMessage(arguments)}
}

func TestTools_AreObjectsTheDaemonAdmits(t *testing.T) {
	tools := bottool.NewService(&messages{}, participants{}, newDocuments()).Tools()
	names := []string{}
	for _, tool := range tools {
		names = append(names, tool.Name)
		var schema struct{ Type string }
		require.NoError(t, json.Unmarshal(tool.Schema, &schema), tool.Name)
		assert.Equal(t, "object", schema.Type, tool.Name)
		assert.NotEmpty(t, tool.Description, tool.Name)
	}
	assert.Equal(t, []string{
		bottool.SendChat, bottool.SendMail, bottool.ListInbox, bottool.ReadMail, bottool.ListParticipants,
		bottool.ListDocuments, bottool.ReadDocument, bottool.CreateDocument, bottool.ChangeDocument,
	}, names)
}

func TestCall_SendsAsTheCallFromItsTask(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, newDocuments())

	answer := s.Call(t.Context(), call(bottool.SendChat, `{"to":"noor","text":"hi","replyTo":"m0"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []message.Draft{{
		Kind: message.KindChat, Sender: "mira", Recipient: "noor", Body: "hi", RepliedTo: "m0", Task: "t1",
	}}, sent.drafts)
	assert.JSONEq(t, `{"id":"m1","state":"sent"}`, string(answer.Structured))
}

func TestCall_TellsTheBotWhyItFailed(t *testing.T) {
	for name, c := range map[string]struct {
		call   bottool.Call
		refuse error
		says   string
	}{
		"an unknown tool":    {call("delete_everything", `{}`), nil, `no tool "delete_everything"`},
		"a member not named": {call(bottool.SendMail, `{"to":"noor","text":"hi","sender":"owner"}`), nil, "schema"},
		"no object":          {call(bottool.SendMail, `"hi"`), nil, "schema"},
		"a denied send":      {call(bottool.SendMail, `{"to":"noor","text":"hi"}`), message.ErrDenied, "denied"},
		"no task in hand":    {call(bottool.SendChat, `{"to":"noor","text":"hi"}`), message.ErrNoTask, "in hand"},
	} {
		t.Run(name, func(t *testing.T) {
			s := bottool.NewService(&messages{refuse: c.refuse}, participants{}, newDocuments())

			answer := s.Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}

func TestCall_WritesADocumentAsTheCallingBot(t *testing.T) {
	docs := newDocuments()
	s := bottool.NewService(&messages{}, participants{}, docs)

	created := s.Call(t.Context(), call(bottool.CreateDocument,
		`{"title":"Notes","description":"what I found","format":"html","content":"<p>a & b</p>"}`))
	changed := s.Call(t.Context(), call(bottool.ChangeDocument, `{"id":"d1","content":"# Plan, done"}`))

	require.False(t, created.Failed, created.Text)
	require.False(t, changed.Failed, changed.Text)
	assert.Equal(t, []string{"mira", "mira"}, docs.writers)
	assert.Equal(t, []document.Draft{
		{Title: "Notes", Description: "what I found", Format: document.FormatHTML, Content: "<p>a & b</p>"},
		{Title: "Plan", Description: "next steps", Format: document.FormatMarkdown, Content: "# Plan, done"},
	}, docs.drafts, "what a change leaves out stays")
	assert.Contains(t, created.Text, `"author":"mira"`)
}

func TestCall_ReadsDocuments(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments())

	list := s.Call(t.Context(), call(bottool.ListDocuments, `{}`))
	one := s.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d1"}`))

	require.False(t, list.Failed, list.Text)
	assert.NotContains(t, list.Text, "# Plan", "a list carries no content")
	assert.Contains(t, list.Text, `"title":"Plan"`)
	require.False(t, one.Failed, one.Text)
	assert.Contains(t, one.Text, `"content":"# Plan"`)
	assert.Empty(t, one.Structured, "the content is carried once")
}

func TestCall_TellsTheBotWhyADocumentIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		call   bottool.Call
		refuse error
		says   string
	}{
		"an author named":     {call(bottool.CreateDocument, `{"title":"t","format":"md","content":"","author":"owner"}`), nil, "schema"},
		"an editor named":     {call(bottool.ChangeDocument, `{"id":"d1","title":"t","editor":"owner"}`), nil, "schema"},
		"a refusal":           {call(bottool.CreateDocument, `{"title":"t","format":"pdf","content":""}`), document.ErrFormat, "md, html or txt"},
		"too large":           {call(bottool.ChangeDocument, `{"id":"d1","content":"x"}`), document.ErrTooLarge, "128 KiB"},
		"nothing to change":   {call(bottool.ChangeDocument, `{"id":"d1"}`), nil, "at least one"},
		"no such document":    {call(bottool.ReadDocument, `{"id":"d9"}`), nil, `no such document: "d9"`},
		"no document changed": {call(bottool.ChangeDocument, `{"id":"d9","title":"t"}`), nil, `no such document: "d9"`},
	} {
		t.Run(name, func(t *testing.T) {
			docs := newDocuments()
			docs.refuse = c.refuse
			s := bottool.NewService(&messages{}, participants{}, docs)

			answer := s.Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}
