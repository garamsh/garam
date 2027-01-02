package bottool_test

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// messages records the drafts it is given and refuses them as it is
// told. It allows a connector's call to the bots given it, and asks the
// owner for any other.
type messages struct {
	happened []string
	// woken says the turn is one a wake started.
	woken bool
	// stopAsked says the turn in hand is asked to stop.
	stopAsked bool
	// work says the turn is of work given to the bot.
	work bool
	// turns are the turns marked, by bot and task, and items what was.
	turns, items map[string]message.Marks
	// writers narrows the mark of outside words of a turn.
	writers map[string]int64
	// markFails is what keeping an item's mark answers.
	markFails error
	// turnFails is what keeping a turn's mark answers.
	turnFails error
	exchanged []message.Mail
	inbox     []message.Mail
	// pressed are the requests the turn's press started.
	pressed map[string]bool
	// inboxFails is what reading the inbox answers beside what was read.
	inboxFails error
	// handles is the message of the turn in hand, nil for none.
	handles *message.Message
	// askers are whose words each request is given with.
	askers map[string][]string
	// read holds what was marked read.
	read []string
	// kept guards what calls at once record.
	kept   sync.Mutex
	drafts []message.Draft
	refuse error
	// allowFails is what keeping a grant for good answers.
	allowFails error
	// given holds the connectors each bot is given.
	given map[string][]string
	// checked holds each call checked, as bot and connector.
	checked [][2]string
	// named holds each work name kept, as bot, task and name.
	named [][3]string
	// nameFails is what keeping a work name answers.
	nameFails error
	// used holds each tool use kept, as bot, task and tool.
	used [][3]string
	// recordFails is what keeping a tool use answers.
	recordFails error
	// owners is the task that is the owner's own chat.
	owners string
	// reached holds each reach checked, as bot and whom.
	reached [][2]string
	// pause is how long each reach takes, so that calls at once overlap.
	pause time.Duration
	// hold has what reaches anyone but the owner wait for them.
	hold bool
	// held is what waits, and allowed whom approving it for good let each
	// bot reach, as bot and whom.
	held    *bottool.HeldTasks
	allowed [][2]string
	// state is what a send is kept as, sent where empty.
	state message.State
}

func (m *messages) allow(_ context.Context, bot, to string) error {
	m.allowed = append(m.allowed, [2]string{bot, to})
	return m.allowFails
}

func (m *messages) OwnersChat(_ context.Context, _, task string) (bool, error) {
	return m.owners != "" && m.owners == task, nil
}

func (m *messages) ReachInTask(_ context.Context, bot, to string) (bool, error) {
	time.Sleep(m.pause)
	m.kept.Lock()
	defer m.kept.Unlock()
	m.reached = append(m.reached, [2]string{bot, to})
	return m.hold && to != participant.OwnerID, m.refuse
}

func (m *messages) RecordToolUse(_ context.Context, bot, task, tool string) error {
	m.kept.Lock()
	defer m.kept.Unlock()
	m.used = append(m.used, [3]string{bot, task, tool})
	return m.recordFails
}

func (m *messages) MarkTurn(_ context.Context, bot, task string, marks message.Marks) error {
	m.kept.Lock()
	defer m.kept.Unlock()
	if m.turnFails != nil {
		return m.turnFails
	}
	if m.turns == nil {
		m.turns = map[string]message.Marks{}
	}
	m.turns[bot+"/"+task] |= marks
	if marks.Outside() {
		delete(m.writers, bot+"/"+task)
	}
	return nil
}

func (m *messages) MarkWriters(_ context.Context, bot, task string, repository int64) error {
	m.kept.Lock()
	defer m.kept.Unlock()
	if m.turnFails != nil {
		return m.turnFails
	}
	if m.turns == nil {
		m.turns = map[string]message.Marks{}
	}
	if m.writers == nil {
		m.writers = map[string]int64{}
	}
	key := bot + "/" + task
	if m.turns[key].Outside() && m.writers[key] != repository {
		repository = 0
	}
	m.writers[key], m.turns[key] = repository, m.turns[key]|message.MarkOutside
	return nil
}

func (m *messages) TurnBearing(_ context.Context, bot, task string) (message.Bearing, error) {
	m.kept.Lock()
	defer m.kept.Unlock()
	return message.Bearing{Marks: m.turns[bot+"/"+task], Writers: m.writers[bot+"/"+task]}, nil
}

func (m *messages) TurnMarked(_ context.Context, bot, task string) (message.Marks, error) {
	m.kept.Lock()
	defer m.kept.Unlock()
	return m.turns[bot+"/"+task], nil
}

func (m *messages) MarkItems(_ context.Context, items []string, marks message.Marks) error {
	m.kept.Lock()
	defer m.kept.Unlock()
	if m.markFails != nil {
		return m.markFails
	}
	if m.items == nil {
		m.items = map[string]message.Marks{}
	}
	for _, i := range items {
		if i != "" {
			m.items[i] |= marks
		}
	}
	return nil
}

func (m *messages) AddWait(context.Context, string, string, message.When) (message.Wait, error) {
	return message.Wait{}, nil
}

func (m *messages) Waits(context.Context, string, string) ([]message.Wait, error) { return nil, nil }

func (m *messages) CancelWait(context.Context, string, string, string) error { return nil }

func (m *messages) PressedFor(_ context.Context, _, _, ref string) (bool, error) {
	return m.pressed[ref], nil
}

func (m *messages) AskersOf(_ context.Context, _, ref string) ([]string, error) {
	return m.askers[ref], nil
}

func (m *messages) Woken(context.Context, string, string) (bool, error) {
	return m.woken, nil
}

func (m *messages) GivenWork(context.Context, string, string) (bool, error) {
	return m.work, nil
}

func (m *messages) ItemsMarked(_ context.Context, items []string) (message.Marks, error) {
	m.kept.Lock()
	defer m.kept.Unlock()
	var all message.Marks
	for _, i := range items {
		all |= m.items[i]
	}
	return all, nil
}

func (m *messages) NameWork(_ context.Context, bot, task, name string, _, _ *int) error {
	m.named = append(m.named, [3]string{bot, task, name})
	return m.nameFails
}

func (m *messages) InHandOf(context.Context, string) (message.Message, bool, error) {
	if m.handles == nil {
		return message.Message{}, false, nil
	}
	return *m.handles, true, nil
}

func (m *messages) StopAsked(context.Context, string) (bool, error) {
	return m.stopAsked, nil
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
	return message.Message{ID: "m1", State: cmp.Or(m.state, message.StateSent)}, nil
}

func (m *messages) Origin(context.Context, string, string) (message.Origin, error) {
	return message.Origin{}, nil
}

func (m *messages) Happened(_ context.Context, from, to, page string, _ message.Origin) error {
	m.happened = append(m.happened, from+" "+to+" "+page)
	return nil
}

func (m *messages) Seen(context.Context, string, string, int64) error { return nil }
func (m *messages) Changes(context.Context) (int64, error)            { return 0, nil }

func (m *messages) Inbox(context.Context, string) ([]message.Mail, error) {
	return m.inbox, m.inboxFails
}

func (m *messages) Exchanged(context.Context, string) ([]message.Mail, error) {
	return m.exchanged, nil
}

func (m *messages) MarkRead(_ context.Context, _, id string) error {
	m.read = append(m.read, id)
	return nil
}

type participants struct{}

// twoBots are two bots, mira and noor.
type twoBots struct{}

func (twoBots) List(context.Context) ([]participant.Participant, error) {
	return []participant.Participant{
		{ID: "mira", Kind: participant.KindBot}, {ID: "noor", Kind: participant.KindBot},
	}, nil
}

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
	// asks names the connectors whose calls ask first, and fails fails
	// every call.
	asks  map[string]bool
	fails error
	// listing is run as a connector's tools are listed.
	listing func()
}

func (s *servers) Asks(_ context.Context, id, _ string) (bool, error) { return s.asks[id], nil }

func (s *servers) List(context.Context) ([]connectors.Connector, error) {
	return slices.Clone(s.connectors), nil
}

func (s *servers) Tools(_ context.Context, id string) ([]connectors.Tool, error) {
	if s.listing != nil {
		s.listing()
	}
	if s.down[id] {
		return nil, connectors.ErrUnreachable
	}
	return s.tools[id], nil
}

func (s *servers) Call(_ context.Context, id string, c connectors.Call) (connectors.Answer, error) {
	s.calls = append(s.calls, called{id: id, call: c})
	return s.answer, s.fails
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
var hubTools = append([]string{
	bottool.SendChat, bottool.SendMail, bottool.ListInbox, bottool.ReadMail, bottool.MarkNoticesRead, bottool.ListContacts, bottool.FindContacts,
	hubtool.ListSkills, hubtool.ReadSkill,
	bottool.ListConnectors, hubtool.AskInChat, hubtool.FindSkills, bottool.ApplyForSeat, bottool.ListSecrets, bottool.SendWithSecret,
	bottool.ListDocuments, bottool.ReadDocument, bottool.CreateDocument, bottool.ChangeDocument,
	bottool.SuggestChange, bottool.ListSuggestions, bottool.DecideSuggestion,
	bottool.WriteDraft, bottool.ReadDraft, bottool.DecideDraft, bottool.ListVersions, bottool.UndoVersion, bottool.ReadCanvas, bottool.ExportCanvasPage,
}, append(slices.Clone(coworkTools), bottool.MakeWait, bottool.ListWaits, bottool.CancelWait, hubtool.NameWork)...)

// coworkTools are the Cowork's tools, which every bot is served in its
// own Cowork.
var coworkTools = []string{
	bottool.FindInCowork, bottool.ReadNode, bottool.CreatePage, bottool.EditNode, bottool.ScheduleMeeting,
	bottool.WriteMeetingNotes, bottool.PostInRoom,
	bottool.Recall, bottool.ReadMemory, bottool.Remember, bottool.ReviseMemory, bottool.Forget,
	bottool.ListComments, bottool.CommentOnPage, bottool.ResolveConversation,
	tasktool.ListTasks, tasktool.ReadTask, tasktool.GiveTask, tasktool.TakeTask, tasktool.UpdateTask,
	tasktool.AskAboutTask, tasktool.AnswerTask, tasktool.ReturnTask, tasktool.FinishTask, tasktool.CommentOnTask,
}

// documents holds the one document d1 in the folder f1, which bots
// only suggest changes to, records who writes what, and refuses as it
// is told.
type documents struct {
	// suggested is the document each suggestion is of.
	suggested map[string]string
	document.Service
	held    document.Document
	writers []string
	drafts  []document.Draft
	refuse  error
	images  []document.Image
}

func newDocuments() *documents {
	return &documents{held: document.Document{
		Summary: document.Summary{
			ID: "d1", Title: "Plan", Description: "next steps", Format: document.FormatMarkdown,
			Folder: "f1", Author: "owner", Editor: "owner", Version: 3,
		},
		Content: "# Plan",
	}}
}

func (d *documents) List(context.Context) ([]document.Summary, error) {
	return []document.Summary{d.held.Summary}, nil
}

func (d *documents) Images(context.Context, string) ([]document.Image, error) {
	return d.images, nil
}

func (d *documents) Suggestion(_ context.Context, id string) (document.Suggestion, error) {
	if of, ok := d.suggested[id]; ok {
		return document.Suggestion{ID: id, Document: of}, nil
	}
	return document.Suggestion{}, document.ErrUnknown
}

func (d *documents) Suggestions(context.Context, string) ([]document.Suggestion, error) {
	return nil, nil
}

func (d *documents) Copies(context.Context, string) ([]document.Copy, error) { return nil, nil }

func (d *documents) History(context.Context, string) ([]document.Version, error) {
	return nil, nil
}

func (d *documents) Get(_ context.Context, id string) (document.Document, error) {
	if id != d.held.ID {
		return document.Document{}, document.ErrUnknown
	}
	return d.held, nil
}

func (d *documents) Access(context.Context, string, string) (document.Level, error) {
	return document.LevelSuggest, nil
}

func (d *documents) Folders(context.Context) ([]document.Folder, []document.Rule, error) {
	return []document.Folder{{ID: "f1", Name: "Plans"}}, nil, nil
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
	lists, err := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never).Lists(t.Context())
	require.NoError(t, err)
	tools := lists.For("mira")
	for _, tool := range tools {
		var schema struct {
			Type                 string
			AdditionalProperties *bool
		}
		require.NoError(t, json.Unmarshal(tool.Schema, &schema), tool.Name)
		assert.Equal(t, "object", schema.Type, tool.Name)
		if assert.NotNil(t, schema.AdditionalProperties, tool.Name) {
			assert.False(t, *schema.AdditionalProperties, "%s admits no member it does not name", tool.Name)
		}
		assert.NotEmpty(t, tool.Description, tool.Name)
	}
	assert.Equal(t, hubTools, names(tools))
}

func TestLists_HoldTheToolsOfEachConnectorTheBotIsGiven(t *testing.T) {
	lists, err := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never).Lists(t.Context())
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

	lists, err := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, down, nil, never).Lists(t.Context())

	require.NoError(t, err)
	assert.Equal(t, hubTools, names(lists.For("mira")))
	assert.Equal(t, append(slices.Clone(hubTools), "linear__search"), names(lists.For("noor")))
	assert.ErrorIs(t, lists.Unlisted(), connectors.ErrUnreachable)
	assert.ErrorContains(t, lists.Unlisted(), "github")
}

func TestGiven_ComparesTheConnectorsOfEachBot(t *testing.T) {
	given, err := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never).Given(t.Context())
	require.NoError(t, err)

	assert.True(t, given.Equal(bottool.Given{"mira": {"github"}, "noor": {"linear"}}))
	assert.False(t, given.Equal(bottool.Given{"mira": {"github"}}))
	assert.False(t, given.Equal(bottool.Given{"mira": {"github", "linear"}, "noor": {"linear"}}))
}

func TestCall_CallsAConnectorAsTheCallingBot(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	servers := owned()
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, servers, nil, never)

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
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, servers, nil, never)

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
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, servers, nil, never)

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
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, servers, nil, never)

	answer := s.Call(t.Context(), call("github__search", `{}`))
	assert.Equal(t, bottool.Answer{
		Text:   "the repository is archived\nIt is not known whether it was done: look before you try again.",
		Failed: true, Unknown: true,
	}, answer)

	servers.answer = connectors.Answer{Text: "[1,2]", Structured: json.RawMessage(`[1,2]`)}
	answer = s.Call(t.Context(), call("github__search", `{}`))
	assert.Equal(t, bottool.Answer{Text: "[1,2]"}, answer, "a structure that is no object is left out")
}

func TestListConnectors_SaysWhichTheBotIsGiven(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)

	answer := s.Call(t.Context(), call(bottool.ListConnectors, `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"connectors":[`+
		`{"id":"github","name":"GitHub","given":true},{"id":"linear","name":"Linear","given":false}]}`,
		string(answer.Structured))
}

func TestAskForConnector_AsksTheOwnerForOneNotGiven(t *testing.T) {
	checks := &messages{given: map[string][]string{"mira": {"github"}}}
	s := bottool.NewService(checks, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)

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
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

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
			s := bottool.NewService(&messages{refuse: c.refuse}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

			answer := s.Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}

func TestCall_WritesADocumentAsTheCallingBot(t *testing.T) {
	docs := newDocuments()
	s := bottool.NewService(&messages{}, participants{}, docs, newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	created := s.Call(t.Context(), call(bottool.CreateDocument,
		`{"title":"Notes","description":"what I found","format":"html","content":"<p>a & b</p>"}`))
	changed := s.Call(t.Context(), call(bottool.ChangeDocument, `{"id":"d1","version":2,"content":"# Plan, done"}`))

	require.False(t, created.Failed, created.Text)
	require.False(t, changed.Failed, changed.Text)
	assert.Equal(t, []string{"mira", "mira"}, docs.writers)
	assert.Equal(t, []document.Draft{
		{Title: "Notes", Description: "what I found", Format: document.FormatHTML, Content: "<p>a & b</p>"},
		{
			Title: "Plan", Description: "next steps", Format: document.FormatMarkdown, Folder: "f1",
			Version: 2, Content: "# Plan, done",
		},
	}, docs.drafts, "what a change leaves out stays, and its content goes over the version read")
	assert.Contains(t, created.Text, `"author":"mira"`)
}

func TestCall_ReadsDocuments(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	list := s.Call(t.Context(), call(bottool.ListDocuments, `{}`))
	one := s.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d1"}`))

	require.False(t, list.Failed, list.Text)
	assert.NotContains(t, list.Text, "# Plan", "a list carries no content")
	assert.Contains(t, list.Text, `"title":"Plan"`)
	assert.Contains(t, list.Text, `"version":3`)
	assert.Contains(t, list.Text, `"access":"suggest"`, "the bot is told what it may do")
	assert.Contains(t, list.Text, `"folders":[{"id":"f1","name":"Plans"}]`)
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
		"a refusal":           {call(bottool.CreateDocument, `{"title":"t","format":"pdf","content":""}`), document.ErrFormat, "md, html, txt or canvas"},
		"too large":           {call(bottool.ChangeDocument, `{"id":"d1","version":3,"content":"x"}`), document.ErrTooLarge, "128 KiB"},
		"content unread":      {call(bottool.ChangeDocument, `{"id":"d1","content":"x"}`), nil, "give version"},
		"nothing to change":   {call(bottool.ChangeDocument, `{"id":"d1"}`), nil, "at least one"},
		"no such document":    {call(bottool.ReadDocument, `{"id":"d9"}`), nil, `no such document: "d9"`},
		"no document changed": {call(bottool.ChangeDocument, `{"id":"d9","title":"t"}`), nil, `no such document: "d9"`},
	} {
		t.Run(name, func(t *testing.T) {
			docs := newDocuments()
			docs.refuse = c.refuse
			s := bottool.NewService(&messages{}, participants{}, docs, newBoard(), bottool.Coworks{}, &servers{}, nil, never)

			answer := s.Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}

func canvasDocuments() *documents {
	d := newDocuments()
	d.held.Format = document.FormatCanvas
	d.held.Content = "garam-canvas 1\n" + `# {"id":"p1","name":"Page 1"}` + "\n" +
		`{"id":"e1","type":"rectangle","x":10,"y":10,"width":100,"height":50}` + "\n" +
		`{"id":"e2","type":"text","x":0,"y":0,"text":"Hi"}` + "\n" +
		`# {"id":"p2","name":"Page 2"}`
	return d
}

func TestCall_ReadsAndExportsACanvas(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, canvasDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	pages := s.Call(t.Context(), call(bottool.ReadCanvas, `{"id":"d1"}`))
	page := s.Call(t.Context(), call(bottool.ReadCanvas, `{"id":"d1","page":"p1"}`))
	svg := s.Call(t.Context(), call(bottool.ExportCanvasPage, `{"id":"d1","page":"p1"}`))
	missing := s.Call(t.Context(), call(bottool.ExportCanvasPage, `{"id":"d1","page":"p9"}`))

	require.False(t, pages.Failed, pages.Text)
	assert.Contains(t, pages.Text, `"pages":[{"id":"p1","name":"Page 1","elements":2},{"id":"p2","name":"Page 2","elements":0}]`)
	require.False(t, page.Failed, page.Text)
	assert.Contains(t, page.Text, `{"id":"e2","type":"text","x":0,"y":0,"width":0,"height":0,"text":"Hi"}`)
	require.False(t, svg.Failed, svg.Text)
	assert.True(t, strings.HasPrefix(svg.Text, "<svg "), svg.Text)
	assert.Empty(t, svg.Structured, "the image is carried once")
	assert.True(t, missing.Failed)
	assert.Contains(t, missing.Text, "no such page")
}

func TestCall_ExportsACanvasPageWithTheImagesTheHubKeeps(t *testing.T) {
	data := []byte("\x89PNG\r\n\x1a\n")
	d := canvasDocuments()
	d.held.Content = "garam-canvas 1\n" + `# {"id":"p1","name":"Page 1"}` + "\n" +
		`{"id":"i1","type":"image","x":5,"y":6,"width":40,"height":30,"fileId":"f1"}`
	s := bottool.NewService(&messages{}, participants{}, d, newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	bare := s.Call(t.Context(), call(bottool.ExportCanvasPage, `{"id":"d1","page":"p1"}`))
	d.images = []document.Image{{Document: "d1", ID: "f1", Mime: "image/png", Data: data}}
	kept := s.Call(t.Context(), call(bottool.ExportCanvasPage, `{"id":"d1","page":"p1"}`))

	require.False(t, bare.Failed, bare.Text)
	assert.NotContains(t, bare.Text, "<image ", "an image the hub does not hold is a placeholder")
	require.False(t, kept.Failed, kept.Text)
	assert.Contains(t, kept.Text, `<image x="5" y="6" width="40" height="30"`)
	assert.Contains(t, kept.Text, `href="data:image/png;base64,`+base64.StdEncoding.EncodeToString(data)+`"`)
}

func TestCall_RefusesToReadADocumentThatIsNoCanvasAsOne(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	for _, name := range []string{bottool.ReadCanvas, bottool.ExportCanvasPage} {
		answer := s.Call(t.Context(), call(name, `{"id":"d1"}`))

		assert.True(t, answer.Failed, name)
		assert.Contains(t, answer.Text, "not a canvas", name)
	}
}

// never restricts no bot, as a test of anything else than the
// restriction has no registered bot.
func never(context.Context, string) (bool, error) { return false, nil }

func TestCall_ARestrictedBotIsServedTheMessagingToolsAlone(t *testing.T) {
	s := func(r bottool.Restricted) bottool.Service {
		return bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, r)
	}
	limit := func(limited bool, failure error) bottool.Restricted {
		return func(context.Context, string) (bool, error) { return limited, failure }
	}

	refused := s(limit(true, nil)).Call(t.Context(), call(bottool.ListDocuments, `{}`))
	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "does not serve")
	connector := s(limit(true, nil)).Call(t.Context(), call("c1"+bottool.Separator+"echo", `{}`))
	assert.True(t, connector.Failed, "a connector's tool is refused too")
	assert.Contains(t, connector.Text, "does not serve")

	unreadable := s(limit(false, errors.New("the table is locked"))).Call(t.Context(), call(bottool.ListDocuments, `{}`))
	assert.True(t, unreadable.Failed, "what cannot be read refuses")
	assert.Contains(t, unreadable.Text, "table is locked")

	unset := s(nil).Call(t.Context(), call(bottool.ListDocuments, `{}`))
	assert.True(t, unset.Failed, "no restriction given restricts every bot")

	for _, served := range []string{bottool.ListInbox, bottool.SendMail} {
		answer := s(limit(true, nil)).Call(t.Context(), call(served, `{}`))
		assert.NotContains(t, answer.Text, "does not serve", served)
	}
	contacts := s(limit(true, nil)).Call(t.Context(), call(bottool.ListContacts, `{}`))
	assert.True(t, contacts.Failed, "the owner's bots' names are not served")
	free := s(limit(false, nil)).Call(t.Context(), call(bottool.ListDocuments, `{}`))
	assert.False(t, free.Failed, free.Text)
}

func TestLists_ARestrictedBotIsAdvertisedTheMessagingBoardAndCoworkTools(t *testing.T) {
	servers := owned()
	only := func(bot string) bottool.Restricted {
		return func(_ context.Context, b string) (bool, error) { return b == bot, nil }
	}
	lists, err := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, servers, nil, only("mira")).Lists(t.Context())
	require.NoError(t, err)

	names := func(bot string) []string {
		var all []string
		for _, tool := range lists.For(bot) {
			all = append(all, tool.Name)
		}
		return all
	}
	assert.ElementsMatch(t, append([]string{
		bottool.SendChat, bottool.SendMail, bottool.ListInbox, bottool.ReadMail, bottool.MarkNoticesRead, bottool.ListContacts, bottool.FindContacts,
		bottool.ListProducts, bottool.ReadProduct, bottool.ListItems, bottool.ReadItem,
		bottool.CreateItem, bottool.ChangeItem, bottool.HandOnItem, bottool.FinishItem,
		bottool.PlaceOrder, bottool.ListOrders, bottool.ReadOrder, bottool.ListAppConnections, hubtool.NameWork,
		hubtool.ListSkills, hubtool.ReadSkill, hubtool.AskInChat,
	}, coworkTools...), names("mira"))
	assert.Contains(t, names("noor"), bottool.ListDocuments, "a bot that is not restricted is advertised them all")
	assert.NotContains(t, names("noor"), bottool.ListProducts, "a bot with no registration has no board to reach")
	assert.Contains(t, names("noor"), hubtool.ListSkills, "a bot of the owner's is given their skills")
	assert.Contains(t, names("noor"), hubtool.ReadSkill)
}

// skillsNamed is a Skills that answers every bot one skill of its name.
type skillsNamed string

func (n skillsNamed) List(context.Context, string) ([]hubtool.Skill, error) {
	return []hubtool.Skill{{ID: string(n), Name: string(n)}}, nil
}

func (n skillsNamed) Read(context.Context, string, string) (hubtool.SkillText, error) {
	return hubtool.SkillText{Name: string(n)}, nil
}

func TestCall_AReaderGetsTheSkillsOfWhoseBotItIs(t *testing.T) {
	for who, registered := range map[string]bool{"the-organizations": true, "the-owners": false} {
		s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
			func(context.Context, string) (bool, error) { return registered, nil },
			bottool.WithSkills(skillsNamed("the-organizations")), bottool.WithOwnSkills(skillsNamed("the-owners")))

		listed := s.Call(t.Context(), call(hubtool.ListSkills, `{}`))

		require.False(t, listed.Failed, listed.Text)
		assert.Contains(t, string(listed.Structured), who)
		if registered {
			assert.NotContains(t, string(listed.Structured), "the-owners")
		}
	}
}

func TestCall_WithNoStoreABotOfTheOwnersReachesNoSkills(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)

	for name, arguments := range map[string]string{hubtool.ListSkills: `{}`, hubtool.ReadSkill: `{"skill":"s"}`} {
		refused := s.Call(t.Context(), call(name, arguments))

		assert.True(t, refused.Failed, name)
		assert.Equal(t, "the hub reaches no skills for you", refused.Text, name)
	}
}

func TestAskOwner_ARestrictedBotIsNeitherAdvertisedNorServedIt(t *testing.T) {
	restricted := bottool.Restricted(func(context.Context, string) (bool, error) { return true, nil })
	s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, restricted)

	lists, err := s.Lists(t.Context())
	require.NoError(t, err)
	for _, tool := range lists.For("mira") {
		assert.NotEqual(t, bottool.AskOwner, tool.Name, "a registered bot is served the messaging tools alone")
	}
	refused := s.Call(t.Context(), call(bottool.AskOwner, `{"question":"Stuck."}`))
	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "does not serve")
}

// A registered bot's steps are what the Work tab of its screen shows:
// the messaging tools it was served are traced, and a tool it is
// refused is not, so the screen never lists a step the rule table
// denied.
func TestCall_ARestrictedBotsServedCallsAreTracedAndRefusedOnesAreNot(t *testing.T) {
	recorded := &messages{}
	limited := func(context.Context, string) (bool, error) { return true, nil }
	s := bottool.NewService(recorded, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, limited)
	withTask := func(name string) bottool.Call {
		c := call(name, `{}`)
		c.Bot, c.Task = "mira", "task-1"
		return c
	}

	assert.False(t, s.Call(t.Context(), withTask(bottool.ListInbox)).Failed)
	assert.True(t, s.Call(t.Context(), withTask(bottool.ListDocuments)).Failed)
	assert.True(t, s.Call(t.Context(), withTask(bottool.ListConnectors)).Failed)

	assert.Equal(t, [][3]string{{"mira", "task-1", bottool.ListInbox}}, recorded.used)
}

// A seat's bot is told of a mail what to do with a request (ADR-0394
// decision 17), and the owner's own bot that it is material.
func TestCall_ASeatsBotIsToldAMailIsARequestToActOnOnlyAsItsOwnerSaid(t *testing.T) {
	for limited, note := range map[bool]string{true: bottool.SeatNote, false: hubtool.Material} {
		held := &messages{inbox: []message.Mail{{ID: "m1", Sender: "org:acme", Body: "Do it."}}}
		s := bottool.NewService(held, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
			func(context.Context, string) (bool, error) { return limited, nil })
		a := s.Call(t.Context(), call(bottool.ReadMail, `{"id":"m1"}`))
		require.False(t, a.Failed, a.Text)
		assert.Contains(t, a.Text, note)
	}
}

// finderFor finds one skill named for the bot that looks.
type finderFor struct{}

func (finderFor) Find(_ context.Context, bot, _ string) ([]hubtool.FoundSkill, error) {
	return []hubtool.FoundSkill{{ID: "for-" + bot, Name: "n", From: "public"}}, nil
}

func TestFindSkills_IsForABotOfTheOwnersAlone(t *testing.T) {
	for who, registered := range map[string]bool{"registered": true, "the owner's": false} {
		t.Run(who, func(t *testing.T) {
			s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
				func(context.Context, string) (bool, error) { return registered, nil },
				bottool.WithSkillFinder(finderFor{}))
			lists, err := s.Lists(t.Context())
			require.NoError(t, err)
			var served bool
			for _, tool := range lists.For("mira") {
				served = served || tool.Name == hubtool.FindSkills
			}

			found := s.Call(t.Context(), call(hubtool.FindSkills, `{"work":"mail"}`))

			assert.Equal(t, !registered, served)
			assert.Equal(t, registered, found.Failed, found.Text)
			if !registered {
				assert.Contains(t, string(found.Structured), "for-mira")
			}
		})
	}
}

// No bot turns on what wakes it, widens who does, or reaches the list:
// every tool a bot is served is one of these.
func TestBotTools_HaveNoWayToWhatOnlyTheOwnerSets(t *testing.T) {
	lists, err := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never).Lists(t.Context())
	require.NoError(t, err)

	assert.ElementsMatch(t, hubTools, names(lists.For("mira")))
}
