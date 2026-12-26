package bottool_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// Every bot may name its work, a registered one and one whose standing is
// not known included, in an automation's task whatever it allows, and the
// call is no use of a tool.
func TestCall_NamesTheWorkOfAnyBotAndKeepsItAsNoStep(t *testing.T) {
	unknown := func(context.Context, string) (bool, error) { return false, assert.AnError }
	for name, restricted := range map[string]bottool.Restricted{
		"a bot of the owner's": never, "a registered bot": onlyGuest, "a bot of unknown standing": unknown,
	} {
		t.Run(name, func(t *testing.T) {
			checks := &messages{}
			s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, restricted,
				bottool.WithAutomations(allowList{}))

			answer := s.Call(t.Context(), bottool.Call{Bot: "guest", Task: "t1", Name: hubtool.NameWork, Arguments: []byte(`{"name":"sorting"}`)})

			assert.False(t, answer.Failed, answer.Text)
			assert.Empty(t, checks.used)
			assert.Equal(t, [][3]string{{"guest", "t1", "sorting"}}, checks.named)
		})
	}
}

func TestCall_TellsTheModelOfANameNoPlaceTakes(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)

	answer := s.Call(t.Context(), call(hubtool.NameWork, `{"name":"password: swordfish"}`))

	assert.True(t, answer.Failed)
	assert.NotContains(t, answer.Text, "swordfish")
}

func TestLists_GivesEveryBotTheToolThatNamesItsWork(t *testing.T) {
	lists, err := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, onlyGuest).Lists(t.Context())
	require.NoError(t, err)

	for _, bot := range []string{"mira", "guest"} {
		tools := lists.For(bot)
		at := slices.IndexFunc(tools, func(one bottool.Tool) bool { return one.Name == hubtool.NameWork })
		require.GreaterOrEqual(t, at, 0, bot)
		assert.JSONEq(t, hubtool.WorkAnnotations, string(tools[at].Annotations))
	}
}
