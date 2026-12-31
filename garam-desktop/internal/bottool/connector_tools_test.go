package bottool_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// askedCalls are the cards a connector's calls are asked with.
type askedCalls struct {
	bottool.Cards
	asked []cardask.CallDraft
}

func (a *askedCalls) AskCall(_ context.Context, _, _ string, d cardask.CallDraft) error {
	a.asked = append(a.asked, d)
	return nil
}

// asksFirst is a hub where github, given mira, asks before anything
// that is no certain read, search being one and add_comment none.
func asksFirst(options ...bottool.Option) (bottool.Service, *servers, *askedCalls, *messages) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	s := owned()
	s.asks = map[string]bool{"github": true}
	s.tools["github"] = []connectors.Tool{
		{Name: "search", Schema: objectSchema, ReadOnly: true}, {Name: "add_comment", Schema: objectSchema},
	}
	cards := &askedCalls{}
	return bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, s, nil, never,
		append(options, bottool.WithCards(cards))...), s, cards, checks
}

func TestCall_AsksForWhatIsNoCertainReadWhereTheOwnerChoseSo(t *testing.T) {
	for _, tool := range []string{"add_comment", "a_tool_that_left_the_list"} {
		t.Run(tool, func(t *testing.T) {
			s, servers, cards, _ := asksFirst()

			answer := s.Call(t.Context(), call("github__"+tool, `{"body":"Thanks"}`))

			require.False(t, answer.Failed, answer.Text)
			assert.Empty(t, servers.calls, "nothing goes before the press")
			require.Len(t, cards.asked, 1)
			assert.Equal(t, tool, cards.asked[0].Tool)
		})
	}
}

func TestCall_MakesAReadAtOnceAndMarksTheTurn(t *testing.T) {
	s, servers, cards, checks := asksFirst()

	answer := s.Call(t.Context(), call("github__search", `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Len(t, servers.calls, 1)
	assert.Empty(t, cards.asked)
	assert.True(t, anyOutside(checks.turns), "what a service answers is outside words")
}

func anyOutside(turns map[string]message.Marks) bool {
	for _, m := range turns {
		if m.Outside() {
			return true
		}
	}
	return false
}

func TestCall_AsksNothingOfABotWithoutIsolation(t *testing.T) {
	s, servers, cards, _ := asksFirst(bottool.WithUnisolated(func(context.Context, string) (bool, error) {
		return true, nil
	}))

	answer := s.Call(t.Context(), call("github__add_comment", `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Len(t, servers.calls, 1)
	assert.Empty(t, cards.asked)
}

func TestCall_SaysAChangeThatFailedIsNotKnownUnlessItWasNeverSent(t *testing.T) {
	for name, c := range map[string]struct {
		err     error
		unknown bool
	}{
		"no answer": {connectors.ErrTimeout, true},
		"refused":   {errors.Join(connectors.ErrNotSent, connectors.ErrCallRefused), false},
	} {
		t.Run(name, func(t *testing.T) {
			s, servers, _, _ := asksFirst()
			servers.asks, servers.fails = nil, c.err

			answer := s.Call(t.Context(), call("github__add_comment", `{}`))

			assert.True(t, answer.Failed)
			assert.Equal(t, c.unknown, strings.Contains(answer.Text, "not known"))
		})
	}
}

func TestCall_HoldsWhatItsOwnerChoseWhileTheToolsWereListed(t *testing.T) {
	s, servers, cards, _ := asksFirst()
	servers.asks = map[string]bool{}
	servers.listing = func() { servers.asks["github"] = true }

	answer := s.Call(t.Context(), call("github__add_comment", `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Empty(t, servers.calls)
	assert.Len(t, cards.asked, 1)
}

func TestCall_SaysAChangeTheToolFailedIsNotKnown(t *testing.T) {
	s, servers, _, _ := asksFirst()
	servers.asks, servers.answer = nil, connectors.Answer{Text: "half done", Failed: true}

	answer := s.Call(t.Context(), call("github__add_comment", `{}`))

	assert.Contains(t, answer.Text, "not known")
}

func TestCall_SaysAChangeThatCouldNotBeMarkedIsNotKnown(t *testing.T) {
	s, servers, _, checks := asksFirst()
	servers.asks, checks.turnFails = nil, errors.New("disk full")

	answer := s.Call(t.Context(), call("github__add_comment", `{}`))

	require.Len(t, servers.calls, 1)
	assert.Contains(t, answer.Text, "not known")
}
