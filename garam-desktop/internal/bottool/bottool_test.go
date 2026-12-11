package bottool_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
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

func call(name, arguments string) bottool.Call {
	return bottool.Call{Bot: "mira", Task: "t1", Name: name, Arguments: json.RawMessage(arguments)}
}

func TestTools_AreObjectsTheDaemonAdmits(t *testing.T) {
	tools := bottool.NewService(&messages{}, participants{}).Tools()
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
	}, names)
}

func TestCall_SendsAsTheCallFromItsTask(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{})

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
			s := bottool.NewService(&messages{refuse: c.refuse}, participants{})

			answer := s.Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}
