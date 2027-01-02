package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// bound binds the mail connection to mira alone.
type bound struct{}

func (bound) For(_ context.Context, bot string) ([]bottool.AppConnection, error) {
	if bot != "mira" {
		return nil, nil
	}
	return []bottool.AppConnection{{Name: "mail", Hosts: []string{"gmail.googleapis.com"}, StandIn: "{{connection:mail}}"}}, nil
}

func TestCall_ListsTheAppConnectionsBoundToTheCallingRegisteredBot(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always,
		bottool.WithAppConnections(bound{}))

	answer := s.Call(t.Context(), call(bottool.ListAppConnections, `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"connections":[{"name":"mail","hosts":["gmail.googleapis.com"],"standIn":"{{connection:mail}}"}]}`,
		string(answer.Structured))
	other := s.Call(t.Context(), bottool.Call{Bot: "noor", Name: bottool.ListAppConnections})
	require.False(t, other.Failed, other.Text)
	assert.JSONEq(t, `{"connections":[]}`, string(other.Structured), "another registered bot is bound none of mira's")
}

func TestCall_ServesListAppConnectionsOnlyToARegisteredBot(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithAppConnections(bound{}))

	answer := s.Call(t.Context(), call(bottool.ListAppConnections, `{}`))

	assert.True(t, answer.Failed, "the owner's bot has no organization to hold an app connection for it")
}

// [safety] A chat's side Bot is given no app connection, so it is told of
// none.
func TestCall_ListsNoAppConnectionsToAChatsSideBot(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always,
		bottool.WithAppConnections(bound{}))
	c := call(bottool.ListAppConnections, `{}`)
	c.As = "chat-1"

	answer := s.Call(t.Context(), c)

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"connections":[]}`, string(answer.Structured))
}
