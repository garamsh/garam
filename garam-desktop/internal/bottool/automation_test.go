package bottool_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// allowList is an automation that gave the task "t1" and allows the
// tools it names; every other task is no automation's.
type allowList struct {
	tools []string
	err   error
}

func (a allowList) Permits(_ context.Context, task, tool string) (bool, error) {
	if task != "t1" {
		return true, nil
	}
	return slices.Contains(a.tools, tool), a.err
}

// The task of an automation's firing calls only the tools the
// automation allows; a tool it allows goes on to the grant every call
// is checked for.
func TestCall_HoldsAnAutomationsTaskToItsAllowList(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	servers := owned()
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, servers, nil, never,
		bottool.WithAutomations(allowList{tools: []string{"github__search", "linear__search"}}))

	in := func(name, task string) bottool.Call {
		c := call(name, `{}`)
		c.Task = task
		return c
	}
	refused := s.Call(t.Context(), in("gitlab__search", "t1"))
	allowed := s.Call(t.Context(), in("github__search", "t1"))
	ungranted := s.Call(t.Context(), in("linear__search", "t1"))
	elsewhere := s.Call(t.Context(), in("linear__search", "t2"))

	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "allow list")
	assert.False(t, allowed.Failed, allowed.Text)
	assert.True(t, ungranted.Failed, "a tool on the list still needs its grant")
	assert.Contains(t, ungranted.Text, "needs-grant")
	assert.Contains(t, elsewhere.Text, "needs-grant", "another task is held to no allow list")
	assert.Equal(t, [][2]string{{"mira", "github"}, {"mira", "linear"}, {"mira", "linear"}}, checks.checked,
		"a tool off the list asks for no grant")
	require.Len(t, servers.calls, 1)
}

func TestCall_RefusesWhereTheAllowListCannotBeRead(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never,
		bottool.WithAutomations(allowList{tools: []string{"github__search"}, err: errors.New("unreadable")}))
	c := call("github__search", `{}`)
	c.Task = "t1"
	answer := s.Call(t.Context(), c)
	assert.True(t, answer.Failed)
	assert.Empty(t, checks.checked)
}
