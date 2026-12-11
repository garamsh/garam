package bottool_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// messages records the drafts it is given and refuses them as it is
// told. It allows a connector's call to the bots given it, and asks the
// owner for any other.
type messages struct {
	drafts []message.Draft
	refuse error
	// given holds the connectors each bot is given.
	given map[string][]string
	// checked holds each call checked, as bot and connector.
	checked [][2]string
}

func (m *messages) UseTool(_ context.Context, bot, tool string) error {
	m.checked = append(m.checked, [2]string{bot, tool})
	if slices.Contains(m.given[bot], tool) {
		return nil
	}
	return message.ErrNeedsGrant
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

// called is one call a connector's server was given.
type called struct {
	id   string
	call connectors.Call
}

// servers is the owner's connectors, each offering the tools it is
// given, or failing to list them where down names it.
type servers struct {
	connectors []connectors.Connector
	tools      map[string][]connectors.Tool
	down       map[string]bool
	answer     connectors.Answer
	calls      []called
}

func (s *servers) List(context.Context) ([]connectors.Connector, error) {
	return slices.Clone(s.connectors), nil
}

func (s *servers) Tools(_ context.Context, id string) ([]connectors.Tool, error) {
	if s.down[id] {
		return nil, connectors.ErrUnreachable
	}
	return s.tools[id], nil
}

func (s *servers) Call(_ context.Context, id string, c connectors.Call) (connectors.Answer, error) {
	s.calls = append(s.calls, called{id: id, call: c})
	return s.answer, nil
}

var objectSchema = json.RawMessage(`{"type":"object"}`)

// owned is the owner's connectors github, given mira, and linear, given
// noor, each offering a tool search.
func owned() *servers {
	return &servers{
		connectors: []connectors.Connector{
			{ID: "github", Name: "GitHub", Bots: []string{"mira"}},
			{ID: "linear", Name: "Linear", Bots: []string{"noor"}},
		},
		tools: map[string][]connectors.Tool{
			"github": {{Name: "search", Description: "Searches issues.", Schema: objectSchema}},
			"linear": {{Name: "search", Description: "Searches tickets.", Schema: objectSchema}},
		},
		answer: connectors.Answer{Text: "found 2", Structured: json.RawMessage(`{"count":2}`)},
	}
}

func names(tools []bottool.Tool) []string {
	listed := []string{}
	for _, tool := range tools {
		listed = append(listed, tool.Name)
	}
	return listed
}

// hubTools is the names of the hub's own tools.
var hubTools = []string{
	bottool.SendChat, bottool.SendMail, bottool.ListInbox, bottool.ReadMail, bottool.ListParticipants,
	bottool.ListConnectors, bottool.AskForConnector,
}

func call(name, arguments string) bottool.Call {
	return bottool.Call{Bot: "mira", Task: "t1", Name: name, Arguments: json.RawMessage(arguments)}
}

func TestTools_AreObjectsTheDaemonAdmits(t *testing.T) {
	lists, err := bottool.NewService(&messages{}, participants{}, &servers{}).Lists(t.Context())
	require.NoError(t, err)
	tools := lists.For("mira")
	for _, tool := range tools {
		var schema struct{ Type string }
		require.NoError(t, json.Unmarshal(tool.Schema, &schema), tool.Name)
		assert.Equal(t, "object", schema.Type, tool.Name)
		assert.NotEmpty(t, tool.Description, tool.Name)
	}
	assert.Equal(t, hubTools, names(tools))
}

func TestLists_HoldTheToolsOfEachConnectorTheBotIsGiven(t *testing.T) {
	lists, err := bottool.NewService(&messages{}, participants{}, owned()).Lists(t.Context())
	require.NoError(t, err)

	mira := lists.For("mira")
	assert.Equal(t, append(slices.Clone(hubTools), "github__search"), names(mira))
	assert.Equal(t, append(slices.Clone(hubTools), "linear__search"), names(lists.For("noor")),
		"two connectors' tools of one name do not collide")
	assert.Equal(t, hubTools, names(lists.For("ines")), "a bot given nothing lists the hub's tools")
	assert.Contains(t, mira[len(mira)-1].Description, "GitHub")
	assert.Contains(t, mira[len(mira)-1].Description, "Searches issues.")
	assert.Equal(t, bottool.Given{"mira": {"github"}, "noor": {"linear"}}, lists.Given())
	assert.NoError(t, lists.Unlisted())
}

func TestLists_LeaveOutAConnectorWhoseServerFails(t *testing.T) {
	down := owned()
	down.down = map[string]bool{"github": true}

	lists, err := bottool.NewService(&messages{}, participants{}, down).Lists(t.Context())

	require.NoError(t, err)
	assert.Equal(t, hubTools, names(lists.For("mira")))
	assert.Equal(t, append(slices.Clone(hubTools), "linear__search"), names(lists.For("noor")))
	assert.ErrorIs(t, lists.Unlisted(), connectors.ErrUnreachable)
	assert.ErrorContains(t, lists.Unlisted(), "github")
}

func TestGiven_ComparesTheConnectorsOfEachBot(t *testing.T) {
	given, err := bottool.NewService(&messages{}, participants{}, owned()).Given(t.Context())
	require.NoError(t, err)

	assert.True(t, given.Equal(bottool.Given{"mira": {"github"}, "noor": {"linear"}}))
	assert.False(t, given.Equal(bottool.Given{"mira": {"github"}}))
	assert.False(t, given.Equal(bottool.Given{"mira": {"github", "linear"}, "noor": {"linear"}}))
}

func TestCall_CallsAConnectorAsTheCallingBot(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	servers := owned()
	s := bottool.NewService(checks, participants{}, servers)

	answer := s.Call(t.Context(), call("github__search", `{"query":"bug","bot":"noor"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, "found 2", answer.Text)
	assert.JSONEq(t, `{"count":2}`, string(answer.Structured))
	assert.Equal(t, [][2]string{{"mira", "github"}}, checks.checked, "checked as the bot the call came from")
	require.Len(t, servers.calls, 1)
	assert.Equal(t, "github", servers.calls[0].id)
	assert.Equal(t, "search", servers.calls[0].call.Tool)
	assert.JSONEq(t, `{"query":"bug","bot":"noor"}`, string(servers.calls[0].call.Arguments))
}

func TestCall_RefusesAConnectorNotGivenWithTheReason(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}, "noor": {"linear"}}}
	servers := owned()
	s := bottool.NewService(checks, participants{}, servers)

	refused := s.Call(t.Context(), call("linear__search", `{"bot":"noor"}`))
	allowed := s.Call(t.Context(), call("github__search", `{}`))

	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "needs-grant")
	assert.False(t, allowed.Failed, "the control: a connector mira is given is called")
	require.Len(t, servers.calls, 1, "only the allowed call reaches a server")
	assert.Equal(t, "github", servers.calls[0].id)
}

func TestCall_RefusesARemovedConnectorAskingNobody(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"gitlab"}}}
	servers := owned()
	s := bottool.NewService(checks, participants{}, servers)

	answer := s.Call(t.Context(), call("gitlab__search", `{}`))

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "no such connector")
	assert.Empty(t, checks.checked, "no grant is asked for a connector the hub does not hold")
	assert.Empty(t, servers.calls)
}

func TestCall_PassesOnAFailedAnswerAndNoStructureButAnObject(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	servers := owned()
	servers.answer = connectors.Answer{Text: "the repository is archived", Failed: true}
	s := bottool.NewService(checks, participants{}, servers)

	answer := s.Call(t.Context(), call("github__search", `{}`))
	assert.Equal(t, bottool.Answer{Text: "the repository is archived", Failed: true}, answer)

	servers.answer = connectors.Answer{Text: "[1,2]", Structured: json.RawMessage(`[1,2]`)}
	answer = s.Call(t.Context(), call("github__search", `{}`))
	assert.Equal(t, bottool.Answer{Text: "[1,2]"}, answer, "a structure that is no object is left out")
}

func TestListConnectors_SaysWhichTheBotIsGiven(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, owned())

	answer := s.Call(t.Context(), call(bottool.ListConnectors, `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"connectors":[`+
		`{"id":"github","name":"GitHub","given":true},{"id":"linear","name":"Linear","given":false}]}`,
		string(answer.Structured))
}

func TestAskForConnector_AsksTheOwnerForOneNotGiven(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	s := bottool.NewService(checks, participants{}, owned())

	refused := s.Call(t.Context(), call(bottool.AskForConnector, `{"connector":"linear"}`))
	given := s.Call(t.Context(), call(bottool.AskForConnector, `{"connector":"github"}`))
	unknown := s.Call(t.Context(), call(bottool.AskForConnector, `{"connector":"gitlab"}`))

	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "needs-grant")
	assert.False(t, given.Failed, given.Text)
	assert.Contains(t, given.Text, "github__")
	assert.True(t, unknown.Failed)
	assert.Equal(t, [][2]string{{"mira", "linear"}, {"mira", "github"}}, checks.checked)
}

func TestCall_SendsAsTheCallFromItsTask(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, &servers{})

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
			s := bottool.NewService(&messages{refuse: c.refuse}, participants{}, &servers{})

			answer := s.Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}
