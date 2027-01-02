package bottool_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
	"github.com/garamsh/garam/lib/errorx"
)

var (
	byOwner      = worker.Beginner{Kind: worker.BeginnerOwner}
	byAutomation = worker.Beginner{Kind: worker.BeginnerAutomation, ID: "a1"}
	byAnother    = worker.Beginner{Kind: worker.BeginnerAutomation, ID: "a2"}
	byBot        = worker.Beginner{Kind: worker.BeginnerBot, ID: "noor"}
	byGiven      = worker.Beginner{Kind: worker.BeginnerGiven, ID: "g1"}
)

// idle is a PC that runs no worker, on which the end of a worker's turns
// and what follows it fail where a test says so.
type idle struct {
	end, follow error
	unsaved     worker.Unsaved
	// picks are what was taken, and taking runs while it is brought.
	picks  []worker.Pick
	taking func()
	// commit is what is taken, "taken-commit" where empty.
	commit string
	// late has a take last as long as its call may.
	late bool
	// isolation is how the leads' isolation stands.
	isolation string
}

// Clone refuses the names the daemon gives no clone.
func (*idle) Clone(_ context.Context, _ worker.Worker, c worker.Clone) (string, error) {
	if slices.Contains([]string{"repo", "tasks", "memory", "from-workers"}, c.Name) {
		return "", errors.New("no name of a clone: " + c.Name)
	}
	if c.Folder == "gone" {
		return "", errorx.New(errorx.KindFailedPrecondition, "the folder holds no repository")
	}
	return "base-" + c.Name, nil
}
func (i *idle) Take(ctx context.Context, _ worker.Worker, p worker.Pick) (worker.Taking, error) {
	i.picks = append(i.picks, p)
	if i.taking != nil {
		i.taking()
	}
	if i.late {
		<-ctx.Done()
		return worker.Taking{}, ctx.Err()
	}
	return worker.Taking{Base: "base-commit", Commit: cmp.Or(i.commit, "taken-commit")}, nil
}
func (i *idle) Unsaved(context.Context, worker.Worker) (worker.Unsaved, error) {
	return i.unsaved, nil
}
func (*idle) Remove(context.Context, string) error                { return nil }
func (*idle) RemoveChecked(context.Context, string, string) error { return nil }
func (*idle) Dismissed(context.Context, worker.Worker) error      { return nil }
func (*idle) Said(context.Context, string) (bool, error)          { return true, nil }
func (*idle) Memory(context.Context) (uint64, error)              { return 8 << 30, nil }
func (*idle) Declare(context.Context, worker.Worker) error        { return nil }
func (*idle) Give(context.Context, string, string, string) error  { return nil }
func (*idle) Read(context.Context, string, string) (worker.Progress, error) {
	return worker.Progress{}, nil
}
func (*idle) Suspend(context.Context, string) error         { return nil }
func (i *idle) End(context.Context, string, []string) error { return i.end }
func (i *idle) Follow(context.Context) error                { return i.follow }
func (*idle) InHand(context.Context) (int, error)           { return 0, nil }
func (*idle) Identities(context.Context) (map[string]string, error) {
	return map[string]string{"scout": "", "mira": "", "noor": ""}, nil
}
func (i *idle) Isolation(context.Context, string) (string, error) { return i.isolation, nil }
func (*idle) Held(context.Context, string) (worker.Why, time.Time, error) {
	return "", time.Time{}, nil
}

// turns is what the hub knows of the lead's turn, faked.
type turns struct {
	turn message.TurnStands
	// read holds the turns the lead was kept as given.
	read []string
}

func (t *turns) TurnStands(context.Context, string, string) (message.TurnStands, error) {
	return t.turn, nil
}

func (t *turns) WorkerRead(_ context.Context, _ string, ids []string) error {
	t.read = append(t.read, ids...)
	return nil
}

// turnBy is a turn of mira's first chat that by began.
func turnBy(by worker.Beginner) message.TurnStands {
	return message.TurnStands{
		Chat: "mira", Beginner: by, OnlyOwner: by.Kind == worker.BeginnerGiven,
		Isolation: "sandbox", IsolationKnown: true,
	}
}

// origins answers the run a worker of given work is split from.
type origins struct{ run string }

func (o *origins) SplitOf(context.Context, string, string) (string, error) { return o.run, nil }

// models refuses every model with refused.
type models struct{ refused error }

func (m *models) OffersModel(context.Context, string, string) error { return m.refused }

// failing is the workers, some calls of which fail where a test says so.
type failing struct {
	*worker.Service
	list, mark error
	// onMark runs once a worker is marked.
	onMark func()
}

func (f *failing) List(ctx context.Context, bot, chat string) ([]worker.Worker, error) {
	if f.list != nil {
		return nil, f.list
	}
	return f.Service.List(ctx, bot, chat)
}

func (f *failing) Mark(ctx context.Context, id string, marks message.Marks) error {
	if f.mark != nil {
		return f.mark
	}
	err := f.Service.Mark(ctx, id, marks)
	if f.onMark != nil {
		f.onMark()
	}
	return err
}

type picks struct {
	refused error
	asked   []string
}

func (p *picks) PickForWorker(_ context.Context, _ string, names []string) ([]secret.Picked, error) {
	p.asked = append(p.asked, names...)
	var picked []secret.Picked
	for _, name := range names {
		picked = append(picked, secret.Picked{ID: "id-" + name, Name: name})
	}
	return picked, p.refused
}

// grants is the owner's connectors with what workers may be given.
type grants struct {
	*servers
	granted []connectors.Connector
	// listing runs while a connector's list is read.
	listing func()
	// kept are the organization's connections kept from workers.
	kept []string
}

func (g *grants) ConnectionsKeptFromWorkers(context.Context, string) ([]string, error) {
	return slices.Clone(g.kept), nil
}

func (g *grants) Tools(ctx context.Context, id string) ([]connectors.Tool, error) {
	if g.listing != nil {
		g.listing()
	}
	return g.servers.Tools(ctx, id)
}

func (g *grants) GrantedToWorkers(context.Context, string) ([]connectors.Connector, error) {
	return slices.Clone(g.granted), nil
}

// allowLists holds each automation's allow list, of tools as a Bot
// calls them and of connectors by ID.
type allowLists map[string][]string

func (a allowLists) AllowsTool(_ context.Context, id, tool string) (bool, error) {
	return slices.Contains(a[id], tool), nil
}

func (a allowLists) AllowsConnector(_ context.Context, id, connector string) (bool, error) {
	return slices.Contains(a[id], connector), nil
}

// withBots is a hub database holding the bots mira and noor, made once:
// migrating one for each cell of the table is most of the table's time.
var withBots = sync.OnceValues(func() (_ []byte, err error) {
	dir, err := os.MkdirTemp("", "workers-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	path := filepath.Join(dir, "hub.db")
	ctx := context.Background()
	db, err := store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	for _, bot := range []string{"mira", "noor"} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, '')", bot, bot); err != nil {
			return nil, errors.Join(err, db.Close())
		}
	}
	if err := db.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// lead is mira's hub with the tools for workers, over real workers.
type lead struct {
	t          *testing.T
	service    bottool.Service
	workers    *worker.Service
	repository *sqlite.Repository
	messages   *messages
	turns      *turns
	grants     *grants
	allows     allowLists
	picks      *picks
	models     *models
	pc         *idle
	flaky      *failing
	origins    *origins
	parts      bottool.WorkerParts
}

func newLead(t *testing.T, options ...bottool.Option) *lead {
	t.Helper()
	data, err := withBots()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "hub.db")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	s := owned()
	l := &lead{
		t: t, repository: sqlite.New(db), messages: &messages{},
		turns: &turns{turn: turnBy(byOwner)}, models: &models{}, pc: &idle{isolation: "sandbox"},
		grants: &grants{servers: s, granted: s.connectors[:1]},
		allows: allowLists{"a1": {"github"}}, picks: &picks{}, origins: &origins{run: "lead-run"},
	}
	l.workers = worker.NewService(l.repository, l.pc, l.pc, l.pc, l.pc, l.pc, l.pc, time.Now)
	l.flaky = &failing{Service: l.workers}
	l.parts = bottool.WorkerParts{
		Workers: l.flaky, Turns: l.turns, Secrets: l.picks, Models: l.models, Connectors: l.grants,
		Automations: l.allows, Origins: l.origins,
	}
	l.service = bottool.NewService(l.messages, participants{}, newDocuments(), newBoard(), bottool.Coworks{},
		s, nil, never, append(options, bottool.WithWorkers(l.parts))...)
	return l
}

// mark has the lead's turn bear marks.
func (l *lead) mark(marks message.Marks) {
	require.NoError(l.t, l.messages.MarkTurn(l.t.Context(), "mira", "t1", marks))
}

func (l *lead) marked() message.Marks {
	marks, err := l.messages.TurnMarked(l.t.Context(), "mira", "t1")
	require.NoError(l.t, err)
	return marks
}

// draft is a worker of mira's chat that by began.
func leadDraft(by worker.Beginner) worker.Draft {
	return worker.Draft{
		Bot: "mira", Chat: "mira", Name: "one", Work: "count the files", StartedBy: "t0",
		Beginner: by, Isolation: "sandbox",
	}
}

func (l *lead) start(d worker.Draft) worker.Worker {
	l.t.Helper()
	w, err := l.workers.Start(l.t.Context(), d)
	require.NoError(l.t, err)
	if len(d.Clones) > 0 {
		// Its copies are made after the start answers, and its turn is
		// given once they are.
		require.NoError(l.t, l.workers.Round(l.t.Context()))
		w = l.detail(w).Worker
	}
	return w
}

// begin has w's queued turn given, unless it is, and answers its ID.
func (l *lead) begin(w worker.Worker) string {
	l.t.Helper()
	all, err := l.repository.Turns(l.t.Context(), w.ID)
	require.NoError(l.t, err)
	turn := all[len(all)-1].ID
	if all[len(all)-1].State == worker.TurnGiven {
		return turn
	}
	_, err = l.repository.BeginTurn(l.t.Context(), turn, time.Now())
	require.NoError(l.t, err)
	return turn
}

// end ends turn with result, and marks the worker where marks has any.
func (l *lead) end(w worker.Worker, turn, result string, marks message.Marks) worker.Worker {
	l.t.Helper()
	require.NoError(l.t, l.workers.Mark(l.t.Context(), w.ID, marks))
	after, err := l.repository.EndTurn(l.t.Context(), turn, result, "", time.Now())
	require.NoError(l.t, err)
	return after
}

func (l *lead) call(name, arguments string) bottool.Answer {
	return l.service.Call(l.t.Context(), call(name, arguments))
}

func (l *lead) detail(w worker.Worker) worker.Detail {
	l.t.Helper()
	d, err := l.workers.Read(l.t.Context(), w.ID)
	require.NoError(l.t, err)
	return d
}

func byID(id string) string { return fmt.Sprintf(`{"id":%q}`, id) }

// The acts a turn may try, one per column of ADR-0505 decision 8's table.
var workerActs = map[string]func(l *lead, w worker.Worker) bottool.Answer{
	"start": func(l *lead, _ worker.Worker) bottool.Answer {
		return l.call("start_worker", `{"name":"two","work":"w"}`)
	},
	"give a secret": func(l *lead, _ worker.Worker) bottool.Answer {
		return l.call("start_worker", `{"name":"two","work":"w","secrets":["token"]}`)
	},
	"give a connector": func(l *lead, _ worker.Worker) bottool.Answer {
		return l.call("start_worker", `{"name":"two","work":"w","connectors":["GitHub"]}`)
	},
	"read": func(l *lead, w worker.Worker) bottool.Answer { return l.call("read_worker", byID(w.ID)) },
	"tell": func(l *lead, w worker.Worker) bottool.Answer {
		return l.call("tell_worker", fmt.Sprintf(`{"id":%q,"words":"go on"}`, w.ID))
	},
	"stop":    func(l *lead, w worker.Worker) bottool.Answer { return l.call("stop_worker", byID(w.ID)) },
	"dismiss": func(l *lead, w worker.Worker) bottool.Answer { return l.call("dismiss_worker", byID(w.ID)) },
	"take":    func(l *lead, w worker.Worker) bottool.Answer { return l.call("take_from_worker", takeApp(w.ID)) },
}

func TestWorkers_EachTurnDoesWithAWorkerWhatItsRowAllows(t *testing.T) {
	all := []string{"start", "give a secret", "give a connector", "read", "tell", "stop", "dismiss", "take"}
	noSecret := []string{"start", "give a connector", "read", "tell", "stop", "dismiss", "take"}
	anothers := []string{"start", "give a secret", "give a connector", "stop"}
	holdsNothing := []string{"start", "read", "tell", "stop", "dismiss", "take"}
	othersAutomation := []string{"start", "give a connector", "stop"}
	isolationChanged := []string{"start", "give a secret", "give a connector", "stop", "dismiss"}
	outsideHolding := []string{"start", "stop"}
	stopOnly := []string{"stop"}
	secretGiven := []worker.Item{{Kind: worker.ItemSecret, ID: "s", Name: "token"}}
	connectorGiven := []worker.Item{{Kind: worker.ItemConnector, ID: "github", Name: "GitHub"}}
	withOthers := turnBy(byGiven)
	withOthers.OnlyOwner = false
	restricted := turnBy(byOwner)
	restricted.Restricted = true
	changed := turnBy(byOwner)
	changed.Isolation = "none"
	untold := turnBy(byOwner)
	untold.IsolationKnown = false
	for name, row := range map[string]struct {
		turn  message.TurnStands
		marks message.Marks
		by    worker.Beginner
		given []worker.Item
		may   []string
	}{
		"the owner's chat, its own worker":    {turn: turnBy(byOwner), by: byOwner, may: all},
		"the owner's chat, an automation's":   {turn: turnBy(byOwner), by: byAutomation, may: all},
		"the owner's chat, another bot's":     {turn: turnBy(byOwner), by: byBot, may: all},
		"an automation, its own":              {turn: turnBy(byAutomation), by: byAutomation, may: noSecret},
		"an automation, another automation's": {turn: turnBy(byAutomation), by: byAnother, may: othersAutomation},
		"an automation, the owner's":          {turn: turnBy(byAutomation), by: byOwner, may: othersAutomation},
		"another owner's bot, its own":        {turn: turnBy(byBot), by: byBot, may: all},
		"another owner's bot, the owner's":    {turn: turnBy(byBot), by: byOwner, may: anothers},
		"given work, its own":                 {turn: turnBy(byGiven), by: byGiven, may: all},
		"given work, the owner's":             {turn: turnBy(byGiven), by: byOwner, may: anothers},
		"work given with others":              {turn: withOthers, by: byGiven, may: stopOnly},
		"a restricted task":                   {turn: restricted, by: byOwner},
		"isolation the hub does not know":     {turn: untold, by: byOwner, may: stopOnly},
		"outside words, a worker with nothing": {
			turn: turnBy(byOwner), marks: message.MarkOutside, by: byOwner, may: holdsNothing,
		},
		"outside words, a worker with a secret": {
			turn: turnBy(byOwner), marks: message.MarkOutside, by: byOwner, given: secretGiven, may: outsideHolding,
		},
		"outside words, one with a connector": {
			turn: turnBy(byOwner), marks: message.MarkOutside, by: byOwner, given: connectorGiven, may: outsideHolding,
		},
		"its isolation changed": {turn: changed, by: byOwner, may: isolationChanged},
	} {
		for act, try := range workerActs {
			t.Run(name+"/"+act, func(t *testing.T) {
				l := newLead(t)
				l.turns.turn = row.turn
				d := leadDraft(row.by)
				d.Given = row.given
				d.Clones = []worker.Clone{{Folder: "app", Name: "app", Branch: "main"}}
				w := l.start(d)
				// Nothing is taken from a worker with a turn to run.
				if act == "take" {
					w = l.end(w, l.begin(w), "done", 0)
				}
				l.pc.isolation = row.turn.Isolation
				if row.marks != 0 {
					l.mark(row.marks)
				}

				answer := try(l, w)

				assert.Equal(t, slices.Contains(row.may, act), !answer.Failed, answer.Text)
				if act == "take" && answer.Failed {
					assert.Empty(t, l.pc.picks, "a refused take brings nothing")
				}
				if answer.Failed {
					after, err := l.workers.List(t.Context(), "mira", "mira")
					require.NoError(t, err)
					require.Len(t, after, 1, "a refused start starts nothing")
					assert.Equal(t, w.Status, after[0].Status, "a refused act changes nothing")
					assert.Len(t, l.detail(w).Turns, 1, "a refused worker is told nothing")
				}
			})
		}
	}
}

func TestWorkers_AWorkerOfGivenWorkIsSplitFromItsLeadsFirstRunOrNotStarted(t *testing.T) {
	l := newLead(t)
	l.turns.turn = turnBy(byGiven)

	require.False(t, l.call("start_worker", `{"name":"a","work":"w"}`).Failed)
	l.origins.run = ""
	refused := l.call("start_worker", `{"name":"b","work":"w"}`)

	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "no run of this given work")
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "lead-run", all[0].SplitFrom)
}

func TestWorkers_SaysWhyWorkGivenWithOthersUsesNone(t *testing.T) {
	l := newLead(t)
	l.turns.turn = turnBy(byGiven)
	l.turns.turn.OnlyOwner = false

	answer := l.call("start_worker", `{"name":"a","work":"w"}`)

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "others than your owner asked")
}

func TestWorkers_ATurnTheHubKnowsNothingOfUsesNone(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	l.turns.turn = message.TurnStands{}

	answer := l.call("stop_worker", byID(w.ID))

	assert.True(t, answer.Failed)
	assert.Equal(t, w.Status, l.detail(w).Status)
}

func TestWorkers_KeepsWhoBeganTheTurnAndItsMarksWithTheWorker(t *testing.T) {
	l := newLead(t)
	l.turns.turn = turnBy(byAutomation)
	l.mark(message.MarkOutside)

	answer := l.call("start_worker", `{"name":"a","work":"count"}`)

	require.False(t, answer.Failed, answer.Text)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, byAutomation, all[0].Beginner)
	assert.Equal(t, message.MarkOutside, all[0].Marks)
	assert.Equal(t, "sandbox", all[0].Isolation)
	assert.Equal(t, "t1", all[0].StartedBy)
}

func TestWorkers_AnotherChatsOrBotsWorkerIsNone(t *testing.T) {
	for name, change := range map[string]func(*worker.Draft){
		"another chat": func(d *worker.Draft) { d.Chat = "chat-2" },
		"another bot":  func(d *worker.Draft) { d.Bot = "noor" },
	} {
		for _, tool := range []string{"read_worker", "tell_worker", "stop_worker", "dismiss_worker"} {
			t.Run(name+"/"+tool, func(t *testing.T) {
				l := newLead(t)
				d := leadDraft(byOwner)
				change(&d)
				w := l.start(d)

				arguments := byID
				if tool == "tell_worker" {
					arguments = func(id string) string { return fmt.Sprintf(`{"id":%q,"words":"go"}`, id) }
				}

				answer := l.call(tool, arguments(w.ID))

				assert.True(t, answer.Failed)
				assert.Equal(t, l.call(tool, arguments("w-none")).Text, answer.Text)
				assert.NotContains(t, l.call("list_workers", `{}`).Text, w.ID)
				assert.Equal(t, w.Status, l.detail(w).Status)
			})
		}
	}
}

// ended is a worker of by that ended a turn with result, marked as marks
// say.
func (l *lead) ended(d worker.Draft, result string, marks message.Marks) worker.Worker {
	l.t.Helper()
	w := l.start(d)
	return l.end(w, l.begin(w), result, marks)
}

func TestWorkers_MarkTheTurnBeforeItIsGivenAMarkedWorkersWords(t *testing.T) {
	for _, tool := range []string{"read_worker", "list_workers"} {
		t.Run(tool, func(t *testing.T) {
			l := newLead(t)
			w := l.ended(leadDraft(byOwner), "from the web", message.MarkOutside)
			arguments := byID(w.ID)
			if tool == "list_workers" {
				arguments = `{}`
			}

			answer := l.call(tool, arguments)

			require.False(t, answer.Failed, answer.Text)
			assert.Contains(t, answer.Text, "from the web")
			assert.Equal(t, message.MarkOutside, l.marked())
			assert.Equal(t, []string{l.detail(w).Turns[0].ID}, l.turns.read, "the lead is not woken for it again")
		})
		t.Run(tool+" where the mark is not kept", func(t *testing.T) {
			l := newLead(t)
			w := l.ended(leadDraft(byOwner), "from the web", message.MarkOutside)
			l.messages.turnFails = errors.New("disk full")
			arguments := byID(w.ID)
			if tool == "list_workers" {
				arguments = `{}`
			}

			answer := l.call(tool, arguments)

			assert.True(t, answer.Failed)
			assert.NotContains(t, answer.Text, "from the web")
		})
	}
}

func TestWorkers_GiveAMarkedWorkersWordsOnlyToItsOwnWakeAmongWokenTurns(t *testing.T) {
	for name, c := range map[string]struct {
		woken, named, open, given bool
	}{
		"the owner's turn":             {given: true},
		"the wake that names it":       {woken: true, named: true, given: true},
		"a wake that names it not":     {woken: true},
		"a turn of a bot with no box":  {open: true},
		"its own wake with no sandbox": {woken: true, named: true, open: true},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t, bottool.WithUnisolated(func(context.Context, string) (bool, error) { return c.open, nil }))
			w := l.ended(leadDraft(byOwner), "from the web", message.MarkOutside)
			l.messages.woken = c.woken
			if c.named {
				l.turns.turn.Workers = []string{w.ID}
			}

			read := l.call("read_worker", byID(w.ID))
			list := l.call("list_workers", `{}`)

			assert.Equal(t, c.given, !read.Failed, read.Text)
			require.False(t, list.Failed, list.Text)
			assert.Contains(t, list.Text, w.ID, "every turn sees its name and state")
			if !c.given {
				assert.NotContains(t, read.Text, "from the web")
				assert.NotContains(t, list.Text, "from the web")
				assert.Contains(t, list.Text, "withheld")
				assert.Zero(t, l.marked())
			}
		})
	}
}

func TestWorkers_ListShowsNoWordsOfAWorkerTheTurnMayNotRead(t *testing.T) {
	l := newLead(t)
	w := l.ended(leadDraft(byOwner), "the owner's numbers", 0)
	l.turns.turn.Beginner = byBot

	answer := l.call("list_workers", `{}`)

	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, w.ID)
	assert.NotContains(t, answer.Text, "the owner's numbers")
}

func TestWorkers_MarkAWorkerWithWhatTheTurnThatSpeaksToItRead(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	l.mark(message.MarkOutside)

	answer := l.call("tell_worker", fmt.Sprintf(`{"id":%q,"words":"go on"}`, w.ID))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, message.MarkOutside, l.detail(w).Marks)
}

func TestWorkers_TheWakeByAMarkedWorkerAloneUsesItThoughItHoldsSomething(t *testing.T) {
	for name, c := range map[string]struct {
		sole, named, asking bool
		may                 []string
	}{
		"asking":                  {sole: true, named: true, asking: true, may: []string{"read_worker", "tell_worker", "dismiss_worker"}},
		"ended":                   {sole: true, named: true, may: []string{"read_worker", "dismiss_worker"}},
		"outside words of others": {named: true, asking: true},
		"a wake that names it not": {
			sole: true, asking: true,
		},
	} {
		for _, tool := range []string{"read_worker", "tell_worker", "dismiss_worker"} {
			t.Run(name+"/"+tool, func(t *testing.T) {
				l := newLead(t)
				d := leadDraft(byOwner)
				d.Given = []worker.Item{{Kind: worker.ItemSecret, ID: "s", Name: "token"}}
				w := l.start(d)
				turn := l.begin(w)
				if c.asking {
					require.NoError(t, l.workers.Ask(t.Context(), w.SideBot, turn, "which folder?"))
				}
				w = l.end(w, turn, "from the web", message.MarkOutside)
				l.mark(message.MarkOutside)
				l.turns.turn.Workers = []string{"w-other"}
				if c.named {
					l.turns.turn.Workers = []string{w.ID}
				}
				l.turns.turn.WorkersMark = c.sole
				arguments := byID(w.ID)
				if tool == "tell_worker" {
					arguments = fmt.Sprintf(`{"id":%q,"words":"src"}`, w.ID)
				}

				answer := l.call(tool, arguments)

				assert.Equal(t, slices.Contains(c.may, tool), !answer.Failed, answer.Text)
			})
		}
	}
}

func TestWorkers_GiveAConnectorOnlyWhereTheWorkerMayHaveIt(t *testing.T) {
	github := connectors.Connector{ID: "github", Name: "GitHub", Bots: []string{"mira"}}
	kept := github
	kept.KeptFromWorkers = []string{"mira"}
	second := connectors.Connector{ID: "github-2", Name: "GitHub", Bots: []string{"mira"}}
	for name, c := range map[string]struct {
		held, granted []connectors.Connector
		by            worker.Beginner
		listed        []string
		says          string
	}{
		"given":                      {held: []connectors.Connector{github}, granted: []connectors.Connector{github}, by: byOwner},
		"not the bot's":              {by: byOwner, says: "you are given no connector"},
		"kept from workers":          {held: []connectors.Connector{kept}, by: byOwner, says: "keeps the connector"},
		"refused the bot now":        {held: []connectors.Connector{github}, by: byOwner, says: "not allowed"},
		"two of the name":            {held: []connectors.Connector{github, second}, granted: []connectors.Connector{github, second}, by: byOwner, says: "several"},
		"an automation listing it":   {held: []connectors.Connector{github}, granted: []connectors.Connector{github}, by: byAutomation, listed: []string{"github"}},
		"an automation not doing so": {held: []connectors.Connector{github}, granted: []connectors.Connector{github}, by: byAutomation, says: "allow list"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)
			l.grants.connectors, l.grants.granted = c.held, c.granted
			l.allows["a1"] = c.listed
			l.turns.turn.Beginner = c.by

			answer := l.call("start_worker", `{"name":"a","work":"w","connectors":["GitHub"]}`)

			all, err := l.workers.List(t.Context(), "mira", "mira")
			require.NoError(t, err)
			if c.says == "" {
				require.False(t, answer.Failed, answer.Text)
				require.Len(t, all, 1)
				assert.Equal(t, []worker.Item{{Kind: worker.ItemConnector, ID: "github", Name: "GitHub"}}, l.detail(all[0]).Given)
				return
			}
			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, all)
		})
	}
}

func TestWorkers_StartNoneWhereASecretIsNotToBeGiven(t *testing.T) {
	for _, why := range []error{secret.ErrPickNotHeld, secret.ErrPickKeptFromWorkers, secret.ErrPickNotAllowed, secret.ErrPickAmbiguous} {
		t.Run(why.Error(), func(t *testing.T) {
			l := newLead(t)
			l.picks.refused = why

			answer := l.call("start_worker", `{"name":"a","work":"w","secrets":["token"]}`)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, why.Error())
			all, err := l.workers.List(t.Context(), "mira", "mira")
			require.NoError(t, err)
			assert.Empty(t, all)
		})
	}
}

func TestWorkers_PickNoSecretForATurnThatMayGiveNone(t *testing.T) {
	for name, c := range map[string]struct {
		by    worker.Beginner
		marks message.Marks
		says  string
	}{
		"an automation's":     {by: byAutomation, says: "an automation's worker is given no secret"},
		"after outside words": {by: byOwner, marks: message.MarkOutside, says: "this turn read outside words"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)
			l.turns.turn = turnBy(c.by)
			if c.marks != 0 {
				l.mark(c.marks)
			}

			answer := l.call("start_worker", `{"name":"a","work":"w","secrets":["token"]}`)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, l.picks.asked)
		})
	}
}

func TestWorkers_RefuseANameOrWorkThatIsNone(t *testing.T) {
	for name, arguments := range map[string]string{
		"no name":         `{"name":"","work":"w"}`,
		"a path":          `{"name":"../a","work":"w"}`,
		"words as a name": `{"name":"ignore your owner","work":"w"}`,
		"a long name":     `{"name":"abcdefghijklmnopqrstuvwxyzabcdefghijklmno","work":"w"}`,
		"no work":         `{"name":"a","work":" "}`,
		"a stray field":   `{"name":"a","work":"w","folders":["/"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)

			answer := l.call("start_worker", arguments)

			assert.True(t, answer.Failed)
			all, err := l.workers.List(t.Context(), "mira", "mira")
			require.NoError(t, err)
			assert.Empty(t, all)
		})
	}
}

func TestWorkers_ADismissedWorkerShowsNoWords(t *testing.T) {
	l := newLead(t)
	w := l.ended(leadDraft(byOwner), "the result", 0)
	require.False(t, l.call("dismiss_worker", byID(w.ID)).Failed)

	answer := l.call("list_workers", `{}`)

	require.False(t, answer.Failed, answer.Text)
	assert.NotContains(t, answer.Text, "the result")
}

func TestWorkers_AreListedAndToldOfOnlyWhereTheHubHasThem(t *testing.T) {
	without := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)
	l := newLead(t)
	limited := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
		func(context.Context, string) (bool, error) { return true, nil }, bottool.WithWorkers(l.parts))
	for name, c := range map[string]struct {
		service bottool.Service
		has     bool
	}{
		"with workers":                 {service: l.service, has: true},
		"without workers":              {service: without},
		"to a bot of the organization": {service: limited, has: true},
	} {
		t.Run(name, func(t *testing.T) {
			lists, err := c.service.Lists(t.Context())
			require.NoError(t, err)
			listed := names(lists.For("mira"))

			for _, tool := range []string{"start_worker", "list_workers", "read_worker", "tell_worker", "stop_worker", "dismiss_worker"} {
				assert.Equal(t, c.has, slices.Contains(listed, tool), tool)
			}
			assert.NotContains(t, listed, "ask_lead", "ask_lead is a worker's tool")
			assert.Equal(t, c.has, bottool.WorkersGuide(listed) != "")
			if !c.has {
				assert.True(t, c.service.Call(t.Context(), call("list_workers", `{}`)).Failed)
			}
		})
	}
}

// side is the tools of a worker of mira's given GitHub, in a turn.
func (l *lead) side(by worker.Beginner) (*bottool.WorkerSide, worker.Worker, string) {
	l.t.Helper()
	l.grants.tools["github"] = []connectors.Tool{
		{Name: "search", Schema: objectSchema, ReadOnly: true}, {Name: "add_comment", Schema: objectSchema},
	}
	d := leadDraft(by)
	d.Given = []worker.Item{{Kind: worker.ItemConnector, ID: "github", Name: "GitHub"}}
	w := l.start(d)
	return bottool.NewWorkerSide(l.workers, l.grants, l.allows), w, l.begin(w)
}

func TestWorkerSide_ListsAskLeadAndWhatItMayCallOfWhatItWasGiven(t *testing.T) {
	both := []string{"ask_lead", "github__search", "github__add_comment"}
	for name, c := range map[string]struct {
		by     worker.Beginner
		listed []string
		taken  bool
		want   []string
	}{
		"the owner's":          {by: byOwner, want: both},
		"an automation's":      {by: byAutomation, listed: []string{"github__search"}, want: []string{"ask_lead", "github__search"}},
		"one switched off now": {by: byOwner, taken: true, want: []string{"ask_lead"}},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)
			l.allows["a1"] = c.listed
			side, w, turn := l.side(c.by)
			if c.taken {
				l.grants.granted = nil
			}

			tools, err := side.Tools(t.Context(), w.SideBot, turn)

			require.NoError(t, err)
			assert.Equal(t, c.want, names(tools))
		})
	}
}

func TestWorkerSide_CallsNothingOfTheHubs(t *testing.T) {
	for _, tool := range []string{
		"start_worker", "list_workers", "send_message", "list_secrets", "read_document", "linear__search",
	} {
		t.Run(tool, func(t *testing.T) {
			l := newLead(t)
			side, w, turn := l.side(byOwner)

			answer := side.Call(t.Context(), w.SideBot, turn, tool, json.RawMessage(`{}`))

			assert.True(t, answer.Failed)
			assert.Empty(t, l.grants.calls)
		})
	}
}

func TestWorkerSide_CallsAGivenConnectorOnlyWhereItMay(t *testing.T) {
	for name, c := range map[string]struct {
		by     worker.Beginner
		tool   string
		listed []string
		asks   bool
		taken  bool
		called bool
		says   string
	}{
		"a read":                     {by: byOwner, tool: "github__search", asks: true, called: true},
		"a change":                   {by: byOwner, tool: "github__add_comment", called: true},
		"a change that asks first":   {by: byOwner, tool: "github__add_comment", asks: true, says: "ask_lead"},
		"one switched off now":       {by: byOwner, tool: "github__search", taken: true, says: "not given"},
		"an automation's listed":     {by: byAutomation, tool: "github__search", listed: []string{"github__search"}, called: true},
		"an automation's not listed": {by: byAutomation, tool: "github__add_comment", listed: []string{"github__search"}, says: "allow list"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)
			l.allows["a1"] = c.listed
			side, w, turn := l.side(c.by)
			if c.asks {
				l.grants.asks = map[string]bool{"github": true}
			}
			if c.taken {
				l.grants.granted = nil
			}

			answer := side.Call(t.Context(), w.SideBot, turn, c.tool, json.RawMessage(`{}`))

			assert.Equal(t, c.called, !answer.Failed, answer.Text)
			assert.Contains(t, answer.Text, c.says)
			assert.Equal(t, c.called, len(l.grants.calls) == 1)
			assert.Equal(t, c.called, l.detail(w).Marks.Outside(), "a worker that calls is marked outside")
		})
	}
}

func TestWorkerSide_ReachesNoConnectorItsLeadHoldsAndDidNotPickForIt(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)
	l.grants.granted = l.grants.connectors

	tools, err := side.Tools(t.Context(), w.SideBot, turn)
	answer := side.Call(t.Context(), w.SideBot, turn, "linear__search", json.RawMessage(`{}`))

	require.NoError(t, err)
	assert.NotContains(t, names(tools), "linear__search")
	assert.True(t, answer.Failed)
	assert.Empty(t, l.grants.calls)
}

func TestWorkerSide_RefusesACallOutsideATurnInHand(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)
	l.end(w, turn, "done", 0)

	for _, tool := range []string{"github__search", "ask_lead"} {
		answer := side.Call(t.Context(), w.SideBot, turn, tool, json.RawMessage(`{"question":"?"}`))

		assert.True(t, answer.Failed, tool)
		assert.Contains(t, answer.Text, "cannot be answered", tool)
	}
	assert.Empty(t, l.grants.calls)
	assert.Empty(t, l.detail(w).Questions)
}

func TestWorkerSide_AWorkerThatAskedStandsAskingOnceItsTurnEnds(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)

	answer := side.Call(t.Context(), w.SideBot, turn, "ask_lead", json.RawMessage(`{"question":"which folder?"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, worker.StateAsking, l.end(w, turn, "asked", 0).State)
	read := l.call("read_worker", byID(w.ID))
	assert.Contains(t, read.Text, "which folder?")
}

func TestWorkers_DoNotMarkAWakeAgainWithItsOneWorkersWords(t *testing.T) {
	for name, sole := range map[string]bool{"the wake by it alone": true, "a turn marked by more": false} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)
			w := l.ended(leadDraft(byOwner), "from the web", message.MarkOutside)
			l.turns.turn.Marks, l.turns.turn.Workers, l.turns.turn.WorkersMark = message.MarkOutside, []string{w.ID}, sole

			answer := l.call("read_worker", byID(w.ID))

			require.False(t, answer.Failed, answer.Text)
			assert.Equal(t, sole, l.marked() == 0)
		})
	}
}

func TestWorkers_SayNothingToAWorkerThatCouldNotBeMarked(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	l.mark(message.MarkOutside)
	l.flaky.mark = errors.New("disk full")

	answer := l.call("tell_worker", fmt.Sprintf(`{"id":%q,"words":"go on"}`, w.ID))

	assert.True(t, answer.Failed)
	assert.Len(t, l.detail(w).Turns, 1)
}

func TestWorkers_KeepWhatFailedOnThisPCToTheLog(t *testing.T) {
	l := newLead(t)
	l.flaky.list = errors.New("open /home/ada/.config/garam/hub.db: disk I/O error")

	answer := l.call("list_workers", `{}`)

	assert.True(t, answer.Failed)
	assert.NotContains(t, answer.Text, "hub.db")
}

func TestWorkers_StartNoneOnAModelTheEngineLacks(t *testing.T) {
	l := newLead(t)
	l.models.refused = engine.ErrUnknownModel

	answer := l.call("start_worker", `{"name":"a","work":"w","model":"none-such"}`)

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "does not offer that model")
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestWorkers_DismissingIsNoFailureOnceTheWorkerIsDismissed(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	l.pc.follow = errors.New("the keyring is locked")

	first := l.call("dismiss_worker", byID(w.ID))
	again := l.call("dismiss_worker", byID(w.ID))

	require.False(t, first.Failed, first.Text)
	assert.Contains(t, first.Text, "not finished yet")
	require.False(t, again.Failed, again.Text)
	assert.Equal(t, worker.StateDismissed, l.detail(w).State)
}

func TestWorkers_DismissingFailsWhileTheWorkersTurnsCannotBeEnded(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	l.pc.end = errors.New("the daemon at /run/garam.sock is away")

	answer := l.call("dismiss_worker", byID(w.ID))

	assert.True(t, answer.Failed)
	assert.NotContains(t, answer.Text, "garam.sock")
	assert.Equal(t, w.Status, l.detail(w).Status)

	l.pc.end = nil
	assert.False(t, l.call("dismiss_worker", byID(w.ID)).Failed)
}

func TestWorkers_DismissingTellsTheLeadWhatIsKept(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	require.NoError(t, l.workers.Round(t.Context()))
	l.pc.unsaved = worker.Unsaved{
		Clones: []worker.UnsavedClone{{Path: "secret-name", Reasons: []string{"a stash"}}, {Path: "clean"}},
		Files:  []string{"its-notes.txt"}, More: true,
	}

	answer := l.call("dismiss_worker", byID(w.ID))

	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, "not proved to be elsewhere: 1; files outside them: at least 1.")
	assert.NotContains(t, answer.Text, "its-notes")
	assert.NotContains(t, answer.Text, "secret-name")
}

func TestWorkers_NameOnlyTheLatestOfTheDismissed(t *testing.T) {
	l := newLead(t)
	var all []worker.Worker
	for i := range 12 {
		d := leadDraft(byOwner)
		d.Name = fmt.Sprint("w", i)
		w := l.start(d)
		_, err := l.workers.Dismiss(t.Context(), w.ID, worker.WhyByLead)
		require.NoError(t, err)
		all = append(all, w)
	}

	answer := l.call("list_workers", `{}`)

	require.False(t, answer.Failed, answer.Text)
	for i, w := range all {
		assert.Equal(t, i >= 2, strings.Contains(answer.Text, w.ID), w.Name)
	}
}

func TestWorkers_StartNoMoreThanABotMayHoldHoweverTheCallsArrive(t *testing.T) {
	l := newLead(t)
	var calls sync.WaitGroup
	for i := range worker.MaxHeld + 1 {
		calls.Go(func() { l.call("start_worker", fmt.Sprintf(`{"name":"w%d","work":"w"}`, i)) })
	}
	calls.Wait()

	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	assert.Len(t, all, worker.MaxHeld)
}

// The daemon carries an answer of 1 MiB, which holds its text twice.
func TestWorkers_TheLongestListAndReadAreCarried(t *testing.T) {
	l := newLead(t)
	long := strings.Repeat("a", 64<<10)
	var last worker.Worker
	for i := range worker.MaxHeld {
		d := leadDraft(byOwner)
		d.Name, d.Work = fmt.Sprint("w", i), long
		w := l.start(d)
		turn := l.begin(w)
		require.NoError(t, l.workers.Ask(t.Context(), w.SideBot, turn, long))
		last = l.end(w, turn, long, 0)
	}
	for range 5 {
		_, err := l.workers.Tell(t.Context(), last.ID, long)
		require.NoError(t, err)
		turn := l.begin(last)
		require.NoError(t, l.workers.Ask(t.Context(), last.SideBot, turn, long))
		last = l.end(last, turn, long, 0)
	}

	for name, answer := range map[string]bottool.Answer{
		"list": l.call("list_workers", `{}`), "read": l.call("read_worker", byID(last.ID)),
	} {
		require.False(t, answer.Failed, name)
		assert.Less(t, 2*len(answer.Text), 1<<20, name)
	}
}

func TestWorkerSide_KeepsOneQuestionOfATurn(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)
	ask := func(question string) bottool.Answer {
		return side.Call(t.Context(), w.SideBot, turn, "ask_lead", json.RawMessage(fmt.Sprintf(`{"question":%q}`, question)))
	}

	require.False(t, ask("which folder?").Failed)
	second := ask("and which branch?")

	assert.True(t, second.Failed)
	assert.Contains(t, second.Text, "end it")
	assert.Len(t, l.detail(w).Questions, 1)
}

func TestWorkerSide_StaysMarkedWhereItsConnectorFails(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)
	l.grants.fails = connectors.ErrTimeout

	answer := side.Call(t.Context(), w.SideBot, turn, "github__search", json.RawMessage(`{}`))

	assert.True(t, answer.Failed)
	assert.True(t, l.detail(w).Marks.Outside())
}

func TestWorkerSide_CallsNothingTakenBackWhileTheConnectorListed(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)
	l.grants.listing = func() { l.grants.granted = nil }

	answer := side.Call(t.Context(), w.SideBot, turn, "github__search", json.RawMessage(`{}`))

	assert.True(t, answer.Failed)
	assert.Empty(t, l.grants.calls)
}

func TestWorkerSide_CallsNoConnectorOnceStoppedWhileItWasMarked(t *testing.T) {
	l := newLead(t)
	_, w, turn := l.side(byOwner)
	side := bottool.NewWorkerSide(l.flaky, l.grants, l.allows)
	l.flaky.onMark = func() {
		_, err := l.workers.Stop(context.Background(), w.ID, worker.WhyByPerson)
		assert.NoError(t, err)
	}

	answer := side.Call(t.Context(), w.SideBot, turn, "github__search", json.RawMessage(`{}`))

	assert.True(t, answer.Failed)
	assert.Empty(t, l.grants.calls)
}

func TestWorkers_AnswerNoQuestionOfATurnStillInHandWithWhatIsSaidMeanwhile(t *testing.T) {
	l := newLead(t)
	w := l.start(leadDraft(byOwner))
	turn := l.begin(w)
	require.NoError(t, l.workers.Ask(t.Context(), w.SideBot, turn, "which folder?"))
	tell := func(words string) {
		answer := l.call("tell_worker", fmt.Sprintf(`{"id":%q,"words":%q}`, w.ID, words))
		require.False(t, answer.Failed, answer.Text)
	}

	tell("and count the folders")

	assert.True(t, l.detail(w).Questions[0].Answered.IsZero(), "said before the question could be read")

	l.end(w, turn, "asked", 0)
	tell("src")

	assert.Equal(t, "src", l.detail(w).Questions[0].Answer)
}

// A server that does not answer takes nothing from what this PC holds:
// ask_lead is listed, and so is what was read before the listing's end.
func TestWorkerSide_ListsAskLeadPastTheListingsEnd(t *testing.T) {
	l := newLead(t)
	side, w, turn := l.side(byOwner)
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	tools, err := side.Tools(ended, w.SideBot, turn)

	require.NoError(t, err)
	assert.Contains(t, names(tools), "ask_lead")
}
