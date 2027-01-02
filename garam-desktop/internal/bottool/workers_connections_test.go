package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

var mailSend = hubtool.ConnectionTool{
	Name: "team-mail__send", Connection: "team-mail", Tool: "send", InputSchema: objectSchema,
}

// registeredLead is newLead where an organization registered mira, whose
// turn is the run r1 with the tools of c.
func registeredLead(t *testing.T, c *connected, options ...bottool.Option) *lead {
	t.Helper()
	l := newLead(t)
	l.service = bottool.NewService(l.messages, participants{}, newDocuments(), newBoard(), bottool.Coworks{},
		l.grants.servers, nil, func(context.Context, string) (bool, error) { return true, nil },
		append([]bottool.Option{
			bottool.WithOrganizationConnections(c),
			bottool.WithRuns(func(ctx context.Context, _, _ string) (context.Context, error) {
				return botrun.WithID(ctx, "r1"), nil
			}),
		}, options...)...)
	return l
}

func orgTools() *connected {
	all := []hubtool.ConnectionTool{slackFind, slackPost, mailSend}
	return &connected{tools: map[string][]hubtool.ConnectionTool{"r1": all, "run-of-worker": all}}
}

func TestWorkers_ARegisteredBotHasTheToolsForThemOnlyWhereTheyAreMade(t *testing.T) {
	without := registeredLead(t, orgTools())
	lists, err := without.service.Lists(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, names(lists.For("mira")), bottool.StartWorker)
	assert.True(t, without.call("list_workers", `{}`).Failed)

	l := registeredLead(t, orgTools())
	with := registeredLead(t, orgTools(), bottool.WithWorkers(l.parts))
	lists, err = with.service.Lists(t.Context())
	require.NoError(t, err)
	assert.Contains(t, names(lists.For("mira")), bottool.StartWorker)
	answer := with.call("list_workers", `{}`)
	assert.False(t, answer.Failed, answer.Text)
}

// startConnected starts a worker of a registered mira with connectors
// named, and answers what it was given.
func startConnected(t *testing.T, change func(l *lead), connectors string) (bottool.Answer, []worker.Item) {
	t.Helper()
	l := newLead(t)
	if change != nil {
		change(l)
	}
	reg := registeredLead(t, orgTools(), bottool.WithWorkers(l.parts))
	answer := reg.call("start_worker", `{"name":"a","work":"w","connectors":`+connectors+`}`)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	if len(all) == 0 {
		return answer, nil
	}
	return answer, all[0].Given
}

func TestWorkers_ARegisteredBotGivesConnectionsOfItsOrganization(t *testing.T) {
	answer, given := startConnected(t, nil, `["team-slack"]`)

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []worker.Item{{Kind: worker.ItemConnection, ID: "acme/team-slack", Name: "team-slack"}}, given)
}

func TestWorkers_AConnectionThatMayNotBeGivenStartsNothing(t *testing.T) {
	for name, c := range map[string]struct {
		change func(l *lead)
		named  string
		says   string
	}{
		"one the organization gives it none of": {named: `["team-crm"]`, says: "none named"},
		"a connector of this PC's":              {named: `["GitHub"]`, says: "none named"},
		"one the owner keeps from workers": {
			change: func(l *lead) { l.grants.kept = []string{"team-slack"} }, named: `["team-slack"]`, says: "keeps the connection",
		},
		"one the automation lists no tool of": {
			change: func(l *lead) { l.turns.turn = turnBy(byAutomation) }, named: `["team-slack"]`, says: "allow list names no tool",
		},
	} {
		t.Run(name, func(t *testing.T) {
			answer, given := startConnected(t, c.change, c.named)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Nil(t, given)
		})
	}
}

func TestWorkers_AnAutomationGivesAConnectionItListsAToolOf(t *testing.T) {
	answer, given := startConnected(t, func(l *lead) {
		l.turns.turn = turnBy(byAutomation)
		l.allows["a1"] = []string{slackPost.Name}
	}, `["team-slack"]`)

	require.False(t, answer.Failed, answer.Text)
	assert.Len(t, given, 1)
}

// connectedWorker is a worker given team-slack, its turn in hand, and its
// tools over c, whose turn is the run "run-of-worker".
func connectedWorker(t *testing.T, c *connected, by worker.Beginner) (*lead, *bottool.WorkerSide, worker.Worker, string) {
	t.Helper()
	l := newLead(t)
	d := leadDraft(by)
	d.Given = []worker.Item{{Kind: worker.ItemConnection, ID: "acme/team-slack", Name: "team-slack"}}
	w := l.start(d)
	turn := l.begin(w)
	side := bottool.NewWorkerSide(l.workers, l.grants, l.allows, bottool.WithWorkerConnections(c,
		func(ctx context.Context, bot, of string) (context.Context, error) {
			if bot != "mira" || of != turn {
				return ctx, nil
			}
			return botrun.WithID(ctx, "run-of-worker"), nil
		}))
	return l, side, w, turn
}

func TestWorkerSide_ListsTheConnectionsItWasGivenAsItsRunHasThem(t *testing.T) {
	for name, c := range map[string]struct {
		by     worker.Beginner
		listed []string
		kept   []string
		want   []string
	}{
		"the owner's":     {by: byOwner, want: []string{"ask_lead", slackFind.Name, slackPost.Name}},
		"an automation's": {by: byAutomation, listed: []string{slackFind.Name}, want: []string{"ask_lead", slackFind.Name}},
		"one since kept":  {by: byOwner, kept: []string{"team-slack"}, want: []string{"ask_lead"}},
	} {
		t.Run(name, func(t *testing.T) {
			garam := orgTools()
			l, side, w, turn := connectedWorker(t, garam, c.by)
			l.allows["a1"], l.grants.kept = c.listed, c.kept

			list, err := side.Tools(t.Context(), w.SideBot, turn)

			require.NoError(t, err)
			assert.Equal(t, c.want, names(list))
			assert.Equal(t, []string{"run-of-worker mira"}, garam.listed)
		})
	}
}

func TestWorkerSide_CallsAConnectionUnderItsOwnRunOnceMarked(t *testing.T) {
	garam := orgTools()
	garam.answers = []garamAnswer{done("posted")}
	l, side, w, turn := connectedWorker(t, garam, byOwner)

	answer := side.Call(t.Context(), w.SideBot, turn, slackPost.Name, nil)

	assert.Equal(t, posted, answer)
	require.Len(t, garam.calls, 1)
	assert.Equal(t, "run-of-worker", garam.calls[0].run)
	assert.Equal(t, "team-slack", garam.calls[0].call.Connection)
	assert.Equal(t, message.MarkOutside, l.detail(w).Marks)
}

func TestWorkerSide_ACallItMayNotMakeReachesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		by   worker.Beginner
		kept []string
		tool string
	}{
		"of a connection it was not given": {by: byOwner, tool: mailSend.Name},
		"of one since kept from workers":   {by: byOwner, kept: []string{"team-slack"}, tool: slackPost.Name},
		"of a tool its automation does not list": {
			by: byAutomation, tool: slackPost.Name,
		},
	} {
		t.Run(name, func(t *testing.T) {
			garam := orgTools()
			garam.answers = []garamAnswer{done("posted")}
			l, side, w, turn := connectedWorker(t, garam, c.by)
			l.grants.kept = c.kept

			answer := side.Call(t.Context(), w.SideBot, turn, c.tool, nil)

			assert.True(t, answer.Failed, answer.Text)
			assert.Empty(t, garam.calls)
		})
	}
}

func TestWorkerSide_ACallAPersonIsAskedAboutIsRefusedAndMadeNoAsk(t *testing.T) {
	garam := orgTools()
	garam.answers = []garamAnswer{{err: bottool.ErrAskedFirst}}
	_, side, w, turn := connectedWorker(t, garam, byOwner)

	answer := side.Call(t.Context(), w.SideBot, turn, slackPost.Name, nil)

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "ask_lead to make this call itself")
	require.Len(t, garam.calls, 1)
	assert.True(t, garam.calls[0].call.RefuseAsked)
}

func TestWorkerSide_HasNoConnectionWhereGaramCannotRefuseAnAsk(t *testing.T) {
	garam := orgTools()
	garam.old = true
	_, side, w, turn := connectedWorker(t, garam, byOwner)

	list, err := side.Tools(t.Context(), w.SideBot, turn)
	answer := side.Call(t.Context(), w.SideBot, turn, slackPost.Name, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"ask_lead"}, names(list))
	assert.True(t, answer.Failed)
	assert.Empty(t, garam.calls)
}

func TestWorkerSide_AWorkerStoppedWhileItsToolsWereReadCallsNothing(t *testing.T) {
	garam := orgTools()
	garam.answers = []garamAnswer{done("posted")}
	l, side, w, turn := connectedWorker(t, garam, byOwner)
	garam.onListed = func() {
		_, err := l.workers.Stop(context.Background(), w.ID, worker.WhyByPerson)
		assert.NoError(t, err)
	}

	answer := side.Call(t.Context(), w.SideBot, turn, slackPost.Name, nil)

	assert.True(t, answer.Failed)
	assert.Empty(t, garam.calls)
}

// Telling garam of the mark may end the run and begin another.
func TestWorkerSide_CallsUnderTheRunThatStandsAfterTheMark(t *testing.T) {
	garam := orgTools()
	garam.answers = []garamAnswer{done("posted")}
	l, _, w, turn := connectedWorker(t, garam, byOwner)
	run := "run-of-worker"
	garam.tools["run-2"] = garam.tools[run]
	l.flaky.onMark = func() { run = "run-2" }
	side := bottool.NewWorkerSide(l.flaky, l.grants, l.allows, bottool.WithWorkerConnections(garam,
		func(ctx context.Context, _, _ string) (context.Context, error) {
			return botrun.WithID(ctx, run), nil
		}))

	answer := side.Call(t.Context(), w.SideBot, turn, slackPost.Name, nil)

	assert.Equal(t, posted, answer)
	require.Len(t, garam.calls, 1)
	assert.Equal(t, "run-2", garam.calls[0].run)
}

func TestWorkers_AConnectionOnlyAPersonsWorkMayUseIsRefusedWhenPicked(t *testing.T) {
	c := orgTools()
	c.personOnly = []string{slackPost.Name}
	l := newLead(t)
	reg := registeredLead(t, c, bottool.WithWorkers(l.parts))

	answer := reg.call("start_worker", `{"name":"a","work":"w","connectors":["team-slack"]}`)

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, `"team-slack" is only for what a person asked`)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestWorkerSide_UsesNoConnectionOfAnotherOrganizationUnderTheSameName(t *testing.T) {
	garam := orgTools()
	l := newLead(t)
	d := leadDraft(byOwner)
	d.Given = []worker.Item{{Kind: worker.ItemConnection, ID: "other/team-slack", Name: "team-slack"}}
	w := l.start(d)
	turn := l.begin(w)
	side := bottool.NewWorkerSide(l.workers, l.grants, l.allows, bottool.WithWorkerConnections(garam,
		func(ctx context.Context, _, _ string) (context.Context, error) {
			return botrun.WithID(ctx, "run-of-worker"), nil
		}))

	list, err := side.Tools(t.Context(), w.SideBot, turn)

	require.NoError(t, err)
	assert.Equal(t, []string{"ask_lead"}, names(list))
}

func TestWorkerSide_NothingIsCalledWhereTheWorkerCannotBeMarked(t *testing.T) {
	garam := orgTools()
	l, _, w, turn := connectedWorker(t, garam, byOwner)
	l.flaky.mark = context.DeadlineExceeded
	side := bottool.NewWorkerSide(l.flaky, l.grants, l.allows, bottool.WithWorkerConnections(garam,
		func(ctx context.Context, _, _ string) (context.Context, error) {
			return botrun.WithID(ctx, "run-of-worker"), nil
		}))

	answer := side.Call(t.Context(), w.SideBot, turn, slackPost.Name, nil)

	assert.True(t, answer.Failed)
	assert.Empty(t, garam.calls)
}
