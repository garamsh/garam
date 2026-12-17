package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// applications records the asks a bot makes for an application.
type applications struct{ asked [][4]string }

func (a *applications) Ask(_ context.Context, caller, organization, bot, name string) (message.Ask, error) {
	a.asked = append(a.asked, [4]string{caller, organization, bot, name})
	return message.Ask{ID: "a1"}, nil
}

func TestApplyToRegister_OnlyAsksTheOwner(t *testing.T) {
	asks := &applications{}
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never, bottool.WithApplications(asks))

	own := s.Call(t.Context(), call(bottool.ApplyToRegister, `{"organization":"o1"}`))
	named := s.Call(t.Context(), call(bottool.ApplyToRegister, `{"organization":"o1","bot":"noor","name":"Support"}`))

	require.False(t, own.Failed, own.Text)
	require.False(t, named.Failed, named.Text)
	assert.JSONEq(t, `{"id":"a1","note":"the owner has been asked; nothing is sent until they send it"}`, string(own.Structured))
	assert.Equal(t, [][4]string{{"mira", "o1", "mira", "mira"}, {"mira", "o1", "noor", "Support"}}, asks.asked)
}

func TestApplyToRegister_FailsWhereThePCSendsNoApplication(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)

	result := s.Call(t.Context(), call(bottool.ApplyToRegister, `{"organization":"o1"}`))

	assert.True(t, result.Failed)
}
