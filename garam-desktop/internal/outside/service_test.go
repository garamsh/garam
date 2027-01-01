package outside_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	outsidesqlite "github.com/garamsh/garam/garam-desktop/internal/outside/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantdaemon "github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// bots is the daemon's tasks, by the bot given each.
type bots struct {
	given   map[string]string // task to bot
	inputs  map[string]string // task to content
	gives   []string          // bot of every Give
	ended   map[string]message.Result
	read    error
	giveErr error
	forgot  []string
	stopped []string
	stepped []string
	carried int
}

func newBots() *bots {
	return &bots{given: map[string]string{}, inputs: map[string]string{}, ended: map[string]message.Result{}}
}

func (b *bots) Fits(content string) bool      { return len(content) < 100_000 }
func (b *bots) Carries(context.Context) error { b.carried++; return nil }

func (b *bots) Converses(context.Context) (bool, error) { return true, nil }

func (b *bots) Give(_ context.Context, bot, id string, given message.Given) error {
	content := given.Content
	if b.giveErr != nil {
		return b.giveErr
	}
	b.gives = append(b.gives, bot)
	if _, ok := b.given[id]; ok {
		return message.ErrGiven
	}
	b.given[id], b.inputs[id] = bot, content
	return nil
}

func (b *bots) Read(_ context.Context, bot, id string) (message.Result, error) {
	if b.read != nil {
		return message.Result{}, b.read
	}
	if b.given[id] != bot {
		return message.Result{}, message.ErrGone
	}
	return b.ended[id], nil
}

func (b *bots) Take(_ context.Context, bot, id string) error {
	if b.given[id] == bot {
		delete(b.given, id)
	}
	return nil
}

func (b *bots) Forget(_ context.Context, _ string, ids []string) (message.Kept, error) {
	b.forgot = append(b.forgot, ids...)
	return message.Kept{}, nil
}

func (b *bots) Steps(_ context.Context, bot, _ string, after int64) (message.StepChanges, error) {
	b.stepped = append(b.stepped, bot)
	return message.StepChanges{Revision: after}, nil
}

func (b *bots) Stop(_ context.Context, bot, id string) error {
	b.stopped = append(b.stopped, bot)
	if b.given[id] != bot {
		return message.ErrGone
	}
	return nil
}

// world is what stands in the way of a request, and what was done for
// it.
type world struct {
	registered    bool
	registeredErr error
	reason        errand.Reason
	unableErr     error
	ownerRuns     bool
	unisolated    bool
	unisolatedErr error
	givenKey      bool
	givenKeyErr   error
	botRuns       bool
	followErr     error
	declareErr    error
	startErr      error
	removeErr     error

	declared []string // names, one per declaration
	tools    []bottool.Tool
	started  []string
	removed  []string
	follows  int

	allow  automation.Allow
	getErr error
	names  int
}

func (w *world) Registered(context.Context, string) (bool, error) {
	return w.registered, w.registeredErr
}
func (w *world) Unisolated(context.Context, string) (bool, error) {
	return w.unisolated, w.unisolatedErr
}
func (w *world) Unable(context.Context, string) (errand.Reason, error) { return w.reason, w.unableErr }
func (w *world) RunsUnattended(_ context.Context, bot string) (bool, error) {
	if bot == "mira" {
		return w.ownerRuns, nil
	}
	return w.botRuns, nil
}
func (w *world) GivenKey(context.Context, string) (bool, error) { return w.givenKey, w.givenKeyErr }
func (w *world) Declare(_ context.Context, name, _ string, tools []bottool.Tool) error {
	w.declared, w.tools = append(w.declared, name), tools
	return w.declareErr
}
func (w *world) Start(_ context.Context, name string) error {
	w.started = append(w.started, name)
	return w.startErr
}
func (w *world) Remove(_ context.Context, name string) error {
	if w.removeErr != nil {
		return w.removeErr
	}
	w.removed = append(w.removed, name)
	return nil
}
func (w *world) Follow(context.Context) error { w.follows++; return w.followErr }
func (w *world) Get(context.Context, string) (automation.Resource, error) {
	return automation.Resource{Spec: automation.Spec{Allow: w.allow}}, w.getErr
}

func (w *world) parts() outside.Parts {
	return outside.Parts{Owners: w, Place: w, Keys: w, Automations: w, Name: func() string {
		w.names++
		return "errand-" + strings.Repeat("a", w.names)
	}}
}

// rig is the message service over the outside service.
type rig struct {
	t       *testing.T
	path    string
	db      *sql.DB
	now     time.Time
	daemon  *bots
	world   *world
	service *outside.Service
	records *outsidesqlite.Repository
	kept    *sqlite.Repository
	message.Service
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir, err := os.MkdirTemp("", "out-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	api := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	server := &http.Server{Handler: api.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	r := &rig{
		t: t, path: filepath.Join(t.TempDir(), "hub.db"), now: time.Now(), daemon: newBots(),
		world: &world{ownerRuns: true, botRuns: true, allow: automation.Allow{Outputs: []string{"chat"}}},
	}
	r.open()
	_, err = participant.NewService(participantsqlite.New(r.db), participantdaemon.New(place.New(nil))).
		CreateBot(t.Context(), participant.NewBot{Name: "mira", Role: "Lead", Harness: "claude-code"})
	require.NoError(t, err)
	return r
}

// open opens the app over what is kept, as a start of it does.
func (r *rig) open() {
	r.t.Helper()
	db, err := store.Open(r.t.Context(), r.path)
	require.NoError(r.t, err)
	r.t.Cleanup(func() { _ = db.Close() })
	r.db = db
	participants := participant.NewService(participantsqlite.New(db), participantdaemon.New(place.New(nil)))
	require.NoError(r.t, participants.EnsureOwner(r.t.Context(), "Ada"))
	r.kept, r.records = sqlite.New(db), outsidesqlite.New(db)
	r.service = outside.New(r.daemon, r.kept, r.records, func() time.Time { return r.now })
	r.service.Fill(r.world.parts())
	r.Service = message.NewService(r.kept, participants,
		permission.NewService(permissionsqlite.New(db), participants, r.kept, time.Now), r.service,
		func() time.Time { return r.now })
}

func (r *rig) fire(request string) message.Message {
	r.t.Helper()
	m, err := r.Send(r.t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "Sum it up",
		Automation: "A", Outside: request,
	})
	require.NoError(r.t, err)
	return m
}

func (r *rig) deliver() {
	r.t.Helper()
	// A task that ends refused is reported, as any the daemon will not
	// take is.
	if _, err := r.Deliver(r.t.Context()); !errors.Is(err, message.ErrRefused) {
		require.NoError(r.t, err)
	}
}

// entry is the message id in the owner's chat with mira.
func (r *rig) entry(id string) message.Entry {
	r.t.Helper()
	all, err := r.Conversation(r.t.Context(), participant.OwnerID, "mira")
	require.NoError(r.t, err)
	i := slices.IndexFunc(all, func(e message.Entry) bool { return e.ID == id })
	require.GreaterOrEqual(r.t, i, 0)
	return all[i]
}

// keptFromOwner asserts that the owner's bot was given nothing.
func (r *rig) keptFromOwner() {
	r.t.Helper()
	assert.NotContains(r.t, r.daemon.gives, "mira", "the owner's bot is given nothing from outside")
}

func TestGive_GivesAConfinedBotAndNeverTheOwners(t *testing.T) {
	r := newRig(t)
	m := r.fire("X-GitHub-Event: push\n\nhello")

	r.deliver()

	r.keptFromOwner()
	assert.Equal(t, []string{"errand-a"}, r.daemon.gives)
	assert.Equal(t, message.TaskGiven, r.entry(m.ID).Task)
	assert.Contains(t, r.daemon.inputs[m.ID], "> X-GitHub-Event: push\n> \n> hello")

	r.daemon.ended[m.ID] = message.Result{Ended: true, Text: "Summed."}
	r.deliver()
	r.deliver()

	assert.Equal(t, message.TaskDone, r.entry(m.ID).Task)
	assert.Equal(t, []string{"errand-a"}, r.world.removed)
	all, err := r.records.All(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)
	chat, err := r.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	assert.Equal(t, "Summed.", chat[len(chat)-1].Body)
}

func TestGive_WaitsForWhatPassesByItselfAndThenAnswersOnce(t *testing.T) {
	broken := errors.New("broken")
	for name, stand := range map[string]func(w *world, b *bots){
		"registration unread": func(w *world, _ *bots) { w.registeredErr = broken },
		"daemon unasked":      func(w *world, _ *bots) { w.unableErr = broken },
		"paused":              func(w *world, _ *bots) { w.reason = errand.ReasonPaused },
		"key limit":           func(w *world, _ *bots) { w.reason = errand.ReasonKeyLimit },
		"checking":            func(w *world, _ *bots) { w.reason = errand.ReasonChecking },
		"engine unanswered":   func(w *world, _ *bots) { w.reason = errand.ReasonUnanswered },
		"key not read yet":    func(w *world, _ *bots) { w.ownerRuns, w.givenKey = false, true },
		"login before the key is listed": func(w *world, _ *bots) {
			w.reason, w.ownerRuns, w.givenKey = errand.Reason(v1alpha1.ReasonSignInNeeded), false, true
		},
		"keys unread":         func(w *world, _ *bots) { w.ownerRuns, w.givenKeyErr = false, broken },
		"automation unread":   func(w *world, _ *bots) { w.getErr = broken },
		"keys not followed":   func(w *world, _ *bots) { w.followErr = broken },
		"not declared":        func(w *world, _ *bots) { w.declareErr = broken },
		"confined on a login": func(w *world, _ *bots) { w.botRuns = false },
		"not started":         func(w *world, _ *bots) { w.startErr = broken },
		"not taken":           func(_ *world, b *bots) { b.giveErr = message.ErrUnreachable },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			stand(r.world, r.daemon)
			m := r.fire("body")

			r.deliver()

			r.keptFromOwner()
			assert.Empty(t, r.daemon.gives)
			assert.Equal(t, message.TaskPending, r.entry(m.ID).Task)

			*r.world = *newRigWorld(r.world)
			r.daemon.giveErr = nil
			r.deliver()
			r.deliver()

			assert.Len(t, r.daemon.gives, 1)
			assert.Equal(t, message.TaskGiven, r.entry(m.ID).Task)
		})
	}
}

// newRigWorld is w with nothing standing in the way, keeping what was
// done.
func newRigWorld(w *world) *world {
	return &world{
		ownerRuns: true, botRuns: true, allow: w.allow, declared: w.declared, names: w.names,
		started: w.started, removed: w.removed,
	}
}

func TestGive_RefusesWhatDoesNotPassAndSaysWhy(t *testing.T) {
	for name, one := range map[string]struct {
		stand  func(w *world)
		reason string
	}{
		"in an organization": {func(w *world) { w.registered = true }, message.ReasonBotInOrganization},
		"developer mode":     {func(w *world) { w.reason = errand.ReasonDeveloperMode }, "developerMode"},
		"older daemon":       {func(w *world) { w.reason = errand.ReasonDaemonOlder }, "daemonOlder"},
		"workspace":          {func(w *world) { w.reason = errand.ReasonWorkspace }, "workspace"},
		"an unknown reason":  {func(w *world) { w.reason = "somethingNew" }, "somethingNew"},
		"no model key":       {func(w *world) { w.ownerRuns = false }, message.ReasonNoModelKey},
		"on a login": {func(w *world) {
			w.reason, w.ownerRuns = errand.Reason(v1alpha1.ReasonPlanNotPersonal), false
		}, message.ReasonNoModelKey},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			one.stand(r.world)
			m := r.fire("body")

			r.deliver()

			r.keptFromOwner()
			assert.Empty(t, r.daemon.gives)
			e := r.entry(m.ID)
			assert.Equal(t, message.TaskFailed, e.Task)
			assert.Equal(t, one.reason, e.Reason)
		})
	}
}

func TestGive_GivesUpAfterADay(t *testing.T) {
	r := newRig(t)
	r.world.reason = errand.ReasonPaused
	m := r.fire("body")
	chat, err := r.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "next", Own: true,
	})
	require.NoError(t, err)

	r.now = m.SentAt.Add(24*time.Hour - time.Minute)
	r.deliver()
	assert.Equal(t, message.TaskPending, r.entry(m.ID).Task)

	r.now = m.SentAt.Add(24*time.Hour + time.Minute)
	r.deliver()
	r.deliver()

	assert.Equal(t, message.ReasonWaitedTooLong, r.entry(m.ID).Reason)
	assert.Equal(t, message.TaskGiven, r.entry(chat.ID).Task, "the owner's next chat goes")
}

func TestGive_GivesAfterADayWhatItCanNow(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.now = m.SentAt.Add(48 * time.Hour)

	r.deliver()

	assert.Equal(t, message.TaskGiven, r.entry(m.ID).Task)
}

func TestRead_EndsOneNotDoneADayAfterItWasGiven(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()

	r.now = r.now.Add(24*time.Hour + time.Minute)
	r.deliver()
	r.deliver()

	e := r.entry(m.ID)
	assert.Equal(t, message.TaskFailed, e.Task)
	assert.Equal(t, message.ReasonWaitedTooLong, e.Reason)
	assert.Equal(t, []string{"errand-a"}, r.world.removed)
}

func TestGive_LeavesTheBotThatHasTheMessageRunning(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()
	declared, started := len(r.world.declared), len(r.world.started)

	err := r.service.Give(t.Context(), "mira", m.ID, message.Given{Content: "content"})

	require.ErrorIs(t, err, message.ErrGiven)
	assert.Len(t, r.world.declared, declared, "declaring stops the Bot")
	assert.Len(t, r.world.started, started)
	r.keptFromOwner()
}

func TestGive_TakesTheSameBotUpAfterARestart(t *testing.T) {
	for name, stop := range map[string]func(w *world, b *bots){
		"after the name was kept": func(w *world, _ *bots) { w.declareErr = errors.New("cut") },
		"after it was declared":   func(w *world, _ *bots) { w.startErr = errors.New("cut") },
		"after it was given":      func(*world, *bots) {},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			stop(r.world, r.daemon)
			m := r.fire("body")
			r.deliver()

			*r.world = *newRigWorld(r.world)
			r.open()
			r.deliver()
			r.deliver()

			r.keptFromOwner()
			assert.Equal(t, 1, r.world.names, "one name is drawn")
			assert.Equal(t, []string{"errand-a"}, r.daemon.gives, "it is given once")
			assert.Equal(t, message.TaskGiven, r.entry(m.ID).Task)
		})
	}
}

func TestCalls_AreUnreachableUntilFilled(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	daemon := newBots()
	unfilled := outside.New(daemon, r.kept, r.records, time.Now)

	calls := map[string]error{
		"give": unfilled.Give(t.Context(), "mira", m.ID, message.Given{Content: "content"}),
		"take": unfilled.Take(t.Context(), "mira", m.ID),
		"stop": unfilled.Stop(t.Context(), "mira", m.ID),
	}
	_, calls["read"] = unfilled.Read(t.Context(), "mira", m.ID)
	_, calls["steps"] = unfilled.Steps(t.Context(), "mira", m.ID, 0)

	for name, err := range calls {
		assert.ErrorIs(t, err, message.ErrUnreachable, name)
	}
	assert.Empty(t, daemon.gives)
	assert.Empty(t, daemon.stopped)
}

func TestCalls_GoOnToTheOwnersBotForItsOwnMessages(t *testing.T) {
	r := newRig(t)
	chat, err := r.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "hi", Own: true,
	})
	require.NoError(t, err)

	r.deliver()

	assert.Equal(t, []string{"mira"}, r.daemon.gives)
	assert.Equal(t, message.TaskGiven, r.entry(chat.ID).Task)
	assert.Empty(t, r.world.declared)
}

func TestForget_RemovesTheConfinedBot(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()

	_, err := r.service.Forget(t.Context(), "mira", []string{m.ID, "other"})

	require.NoError(t, err)
	assert.Equal(t, []string{"errand-a"}, r.world.removed)
	assert.Equal(t, []string{"other"}, r.daemon.forgot)
}

func TestStop_StopsTheConfinedBot(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()

	require.NoError(t, r.StopWork(t.Context(), m.ID))

	assert.Equal(t, []string{"errand-a"}, r.daemon.stopped)
}

func TestSteps_AsksTheConfinedBot(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()
	r.daemon.stepped = nil

	_, err := r.service.Steps(t.Context(), "mira", m.ID, 0)

	require.NoError(t, err)
	assert.Equal(t, []string{"errand-a"}, r.daemon.stepped)
}

// The app may stop between giving the Bot its request and keeping that
// it did, and the day the Bot has is counted from what is kept.
func TestGive_KeepsWhenABotThatAlreadyHasTheMessageWasGivenIt(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	require.NoError(t, r.records.Add(t.Context(), outside.Record{Message: m.ID, Name: "errand-a", Bot: "mira"}))
	r.daemon.given[m.ID] = "errand-a"

	r.deliver()

	record, held, err := r.records.Bot(t.Context(), m.ID)
	require.NoError(t, err)
	require.True(t, held)
	assert.WithinDuration(t, r.now, record.GivenAt, 0)

	r.now = r.now.Add(24*time.Hour + time.Minute)
	r.deliver()
	r.deliver()

	assert.Equal(t, message.ReasonWaitedTooLong, r.entry(m.ID).Reason)
}

// The task of a refused request is taken later, or never where the app
// stops first.
func TestGive_RemovesTheConfinedBotAsItRefuses(t *testing.T) {
	r := newRig(t)
	r.world.startErr = errors.New("cut")
	m := r.fire("body")
	r.deliver()
	r.world.startErr, r.world.registered = nil, true

	err := r.service.Give(t.Context(), "mira", m.ID, message.Given{Content: "content"})

	require.ErrorIs(t, err, message.ErrRefused)
	assert.Equal(t, []string{"errand-a"}, r.world.removed)
	all, err := r.records.All(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestSweep_RemovesTheBotsOfTasksThatAreOver(t *testing.T) {
	r := newRig(t)
	running := r.fire("body")
	r.deliver()
	require.NoError(t, r.records.Add(t.Context(), outside.Record{Message: "gone", Name: "errand-gone", Bot: "mira"}))

	require.NoError(t, r.service.Sweep(t.Context()))

	assert.Equal(t, []string{"errand-gone"}, r.world.removed)
	all, err := r.records.All(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, running.ID, all[0].Message)
}

func TestDeclare_GivesTheToolsOfTheAllowedOutputsAlone(t *testing.T) {
	r := newRig(t)
	r.world.allow = automation.Allow{
		Outputs: []string{"mail"}, Tools: []string{bottool.SendChat, "linear__create_issue"}, All: true,
	}
	r.fire("body")

	r.deliver()

	var names []string
	for _, tool := range r.world.tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{bottool.SendMail, hubtool.NameWork}, names)
}

// A confined Bot's call is made as its owner's bot, which may have had
// its isolation turned off since the request was given.
func TestAdmit_RefusesWhereTheOwnersBotRunsUnisolatedNow(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()
	admit := func() error {
		_, confined, err := r.service.Admit(t.Context(), "errand-a", m.ID, bottool.SendChat)
		assert.True(t, confined)
		return err
	}
	require.NoError(t, admit())

	r.world.unisolated = true
	assert.Error(t, admit())

	r.world.unisolated, r.world.unisolatedErr = false, errors.New("not known")
	assert.Error(t, admit(), "not known is not isolated")
}

func TestAdmit(t *testing.T) {
	r := newRig(t)
	m := r.fire("body")
	r.deliver()
	admit := func(bot, task, tool string) (string, bool, error) {
		return r.service.Admit(t.Context(), bot, task, tool)
	}

	owner, confined, err := admit("errand-a", m.ID, bottool.SendChat)
	require.NoError(t, err)
	assert.True(t, confined)
	assert.Equal(t, "mira", owner)

	_, confined, err = admit("mira", m.ID, bottool.SendChat)
	require.NoError(t, err)
	assert.False(t, confined)

	for name, tool := range map[string]string{
		"another output's":    bottool.SendMail,
		"a connector's":       "linear__create_issue",
		"the http secret's":   "http_request",
		"one allowed by name": bottool.ListDocuments,
		"the contacts":        hubtool.ListContacts,
		"the owner's skills":  hubtool.ListSkills,
		"one skill's text":    hubtool.ReadSkill,
	} {
		r.world.allow.Tools = []string{bottool.ListDocuments}
		_, confined, err := admit("errand-a", m.ID, tool)
		assert.True(t, confined, name)
		assert.Error(t, err, name)
	}

	_, _, err = admit("errand-a", "another task", bottool.SendChat)
	assert.Error(t, err)

	// What the automation allows is not known, which is not the same as
	// not allowed: the Bot is told to try again.
	r.world.getErr = errors.New("unread")
	_, confined, err = admit("errand-a", m.ID, bottool.SendChat)
	assert.True(t, confined)
	assert.ErrorContains(t, err, "try again")
	r.world.getErr = nil

	r.world.registered = true
	_, _, err = admit("errand-a", m.ID, bottool.SendChat)
	assert.Error(t, err, "its owner's bot is in an organization now")
	r.world.registered, r.world.registeredErr = false, errors.New("unread")
	_, _, err = admit("errand-a", m.ID, bottool.SendChat)
	assert.Error(t, err)
	r.world.registeredErr = nil

	require.NoError(t, r.db.Close())
	owner, confined, err = admit("errand-a", m.ID, bottool.SendChat)
	assert.Error(t, err, "a call whose bot cannot be told is refused")
	assert.False(t, confined)
	assert.Empty(t, owner)
}

func TestGive_RefusesABotThatCameIntoAnOrganizationMeanwhile(t *testing.T) {
	r := newRig(t)
	r.world.startErr = errors.New("cut")
	m := r.fire("body")
	r.deliver()

	r.world.startErr, r.world.registered = nil, true
	r.deliver()

	r.keptFromOwner()
	assert.Empty(t, r.daemon.gives)
	assert.Equal(t, message.ReasonBotInOrganization, r.entry(m.ID).Reason)
	assert.Equal(t, []string{"errand-a"}, r.world.removed)
}

func TestDeclare_HasEveryToolOfEveryOutput(t *testing.T) {
	r := newRig(t)
	want := []string{hubtool.NameWork}
	for output, names := range automation.Outputs {
		r.world.allow.Outputs = append(r.world.allow.Outputs, output)
		want = append(want, names...)
	}
	r.fire("body")

	r.deliver()

	var got []string
	for _, tool := range r.world.tools {
		got = append(got, tool.Name)
	}
	assert.ElementsMatch(t, want, got)
}
