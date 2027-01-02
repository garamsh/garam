package automation_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/automation/filestore"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// zone is the computer's local time in these tests, away from UTC so
// that a time of day read in UTC shows.
var zone = time.FixedZone("KST", 9*60*60)

// start is a Friday.
var start = time.Date(2026, time.December, 11, 10, 0, 0, 0, zone)

type clock struct{ now time.Time }

type sender struct {
	mu   sync.Mutex
	sent []message.Draft
	err  error
	// held is the owner's stop switch as it is read, and refuses is one
	// turned on since.
	held    message.StopSwitch
	refuses bool
	// queued are the automations with a task that has not ended.
	queued map[string]bool
	// during runs while a message is being sent.
	during func()
}

func (s *sender) Unended(_ context.Context, automation string) (bool, error) {
	return s.queued[automation], nil
}

func (s *sender) StopSwitch(context.Context) (message.StopSwitch, error) { return s.held, nil }

func (s *sender) Send(_ context.Context, d message.Draft) (message.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held.On || s.refuses {
		return message.Message{}, message.ErrStopped
	}
	s.sent = append(s.sent, d)
	if s.during != nil {
		s.during()
	}
	return message.Message{}, s.err
}

// unsendable is the one text the sender takes as no message.
const unsendable = "a text longer than a message takes"

func (s *sender) Fits(body string) bool {
	return body != unsendable
}

type noDaemon struct{ participant.Bots }

// hub is automations over a hub.db and a folder of automations that
// outlive a run of the app.
// engines are the bots whose engine runs on an API key.
type engines struct {
	apiKey map[string]bool
	given  map[string]bool
	broken bool
	// givenLater gives the key just after it was first asked about.
	givenLater bool
	// unread fails reading whether a key was given.
	unread error
	// lacks are the bots whose model their key does not allow.
	lacks map[string]bool
	err   error
}

func (e *engines) LacksModel(_ context.Context, bot string) (bool, error) {
	return e.lacks[bot], nil
}

func (e *engines) KeyWorks(context.Context, string) (bool, error) { return !e.broken, nil }

func (e *engines) GivenKey(_ context.Context, bot string) (bool, error) {
	if e.unread != nil {
		return false, e.unread
	}
	given := e.given[bot]
	if e.givenLater {
		e.givenLater, e.given = false, map[string]bool{bot: true}
	}
	return given, nil
}

func (e *engines) RunsUnattended(_ context.Context, bot string) (bool, error) {
	return e.apiKey[bot], e.err
}

type hub struct {
	t       *testing.T
	path    string
	dir     string
	db      *sql.DB
	clock   clock
	sender  sender
	engines engines
	// registered are the bots in an organization; unread fails reading
	// them.
	registered map[string]bool
	unread     error
	// unisolated are the bots that run with no sandbox; untold fails
	// telling.
	unisolated map[string]bool
	developer  bool
	untold     error
	automation.Service
}

func newHub(t *testing.T) *hub {
	t.Helper()
	root := t.TempDir()
	h := &hub{t: t, path: filepath.Join(root, "hub.db"), dir: filestore.Dir(filepath.Join(root, "hub.db")), clock: clock{now: start},
		engines: engines{apiKey: map[string]bool{"mira": true}}}
	h.open()
	ctx := context.Background()
	if err := sqlite.New(h.db).Add(ctx, participant.Participant{
		ID: "mira", Kind: participant.KindBot, Name: "mira",
	}); err != nil {
		t.Fatal(err)
	}
	return h
}

// open starts the app over the hub's database, closing the last run.
func (h *hub) open() {
	h.t.Helper()
	if h.db != nil {
		if err := h.db.Close(); err != nil {
			h.t.Fatal(err)
		}
	}
	db, err := store.Open(context.Background(), h.path)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = db.Close() })
	h.db = db
	h.Service = h.service()
}

// service is the automations of another process over the same files.
func (h *hub) service() automation.Service {
	h.t.Helper()
	files, err := filestore.Open(h.dir)
	if err != nil {
		h.t.Fatal(err)
	}
	participants := participant.NewService(sqlite.New(h.db), noDaemon{})
	return automation.NewService(files, participants, &h.sender, &h.engines, func() time.Time { return h.clock.now },
		automation.WithRegistrations(func(_ context.Context, bot string) (bool, error) {
			return h.registered[bot], h.unread
		}),
		automation.WithUnisolated(func(_ context.Context, bot string) (bool, bool, error) {
			return h.unisolated[bot] || h.developer, h.unisolated[bot], h.untold
		}))
}

// draft is an automation of mira on schedule that reads its inbox.
func draft(schedule automation.Schedule, instruction string, on bool) automation.Draft {
	return automation.Draft{
		Spec: automation.Spec{
			Bot: "mira", Schedule: &schedule, On: on, Allow: automation.Allow{Tools: []string{"list_inbox"}},
		},
		Instruction: instruction,
	}
}

func (h *hub) create(schedule automation.Schedule) automation.Resource {
	h.t.Helper()
	a, err := h.Create(context.Background(), draft(schedule, "report", true))
	if err != nil {
		h.t.Fatal(err)
	}
	return a
}

// fireAt fires with the clock at now and answers how many were sent.
func (h *hub) fireAt(now time.Time) int {
	h.t.Helper()
	before := len(h.sender.sent)
	h.clock.now = now
	if err := errors.Join(h.Fire(context.Background()), h.FireGitHub(context.Background())); err != nil {
		h.t.Fatal(err)
	}
	return len(h.sender.sent) - before
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, 0, 0, zone)
}

func TestFireSchedules(t *testing.T) {
	type step struct {
		now  time.Time
		sent int
	}
	for name, test := range map[string]struct {
		schedule automation.Schedule
		steps    []step
	}{
		"every 15 minutes": {
			automation.Schedule{Every: automation.EveryMinutes, Interval: 15},
			[]step{{at(11, 10, 14), 0}, {at(11, 10, 15), 1}, {at(11, 10, 16), 0}, {at(11, 10, 30), 1}},
		},
		"every 2 hours, three missed fire once and the beat stays": {
			automation.Schedule{Every: automation.EveryHours, Interval: 2},
			[]step{{at(11, 17, 0), 1}, {at(11, 17, 59), 0}, {at(11, 18, 0), 1}},
		},
		"daily": {
			automation.Schedule{Every: automation.EveryDay, At: "09:00"},
			[]step{{at(11, 23, 0), 0}, {at(12, 8, 59), 0}, {at(12, 9, 0), 1}, {at(12, 9, 1), 0}, {at(13, 9, 0), 1}},
		},
		"daily, days missed fire once": {
			automation.Schedule{Every: automation.EveryDay, At: "09:00"},
			[]step{{at(20, 8, 0), 1}, {at(20, 8, 1), 0}, {at(20, 9, 0), 1}},
		},
		"weekly on Monday and Friday": {
			automation.Schedule{Every: automation.EveryWeek, At: "09:00", Days: []time.Weekday{time.Friday, time.Monday}},
			[]step{{at(13, 12, 0), 0}, {at(14, 9, 0), 1}, {at(17, 12, 0), 0}, {at(18, 9, 0), 1}},
		},
		"weekly on the day it was set, past its time": {
			automation.Schedule{Every: automation.EveryWeek, At: "09:00", Days: []time.Weekday{time.Friday}},
			[]step{{at(18, 8, 59), 0}, {at(18, 9, 0), 1}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			h.create(test.schedule)
			for _, step := range test.steps {
				if sent := h.fireAt(step.now); sent != step.sent {
					t.Errorf("at %v sent %d, want %d", step.now, sent, step.sent)
				}
			}
		})
	}
}

func TestFireChatsAsTheOwner(t *testing.T) {
	h := newHub(t)
	a := h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 1})
	h.fireAt(at(11, 10, 1))
	want := message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "report", Automation: a.ID,
	}
	if len(h.sender.sent) != 1 || !reflect.DeepEqual(h.sender.sent[0], want) {
		t.Fatalf("sent %+v, want %+v", h.sender.sent, want)
	}
}

func TestFireAfterARestart(t *testing.T) {
	h := newHub(t)
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 10})
	h.create(automation.Schedule{Every: automation.EveryDay, At: "11:00"})
	h.clock.now = at(14, 12, 0)
	h.open()
	if sent := h.fireAt(at(14, 12, 0)); sent != 2 {
		t.Fatalf("missed firings sent %d, want one for each automation", sent)
	}
	h.open()
	if sent := h.fireAt(at(14, 12, 0)); sent != 0 {
		t.Fatalf("a due time already fired was sent %d times again", sent)
	}
}

// A due time is claimed before it is sent: a firing that did not finish
// is not repeated.
func TestFireThatFailsIsNotSentAgain(t *testing.T) {
	h := newHub(t)
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 1})
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 1})
	broken := errors.New("broken")
	h.sender.err = broken
	h.clock.now = at(11, 10, 1)
	if err := h.Fire(context.Background()); !errors.Is(err, broken) {
		t.Fatalf("Fire answered %v", err)
	}
	if len(h.sender.sent) != 2 {
		t.Fatalf("sent %d, want each automation tried", len(h.sender.sent))
	}
	h.sender.err = nil
	if sent := h.fireAt(at(11, 10, 1)); sent != 0 {
		t.Fatalf("sent %d again", sent)
	}
	all, err := h.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Status.Error != "broken" {
		t.Fatalf("listed %+v, want the failure in the status", all)
	}
	if sent := h.fireAt(at(11, 10, 2)); sent != 2 {
		t.Fatalf("sent %d, want the next firing", sent)
	}
	if all, err = h.List(context.Background()); err != nil || all[0].Status.Error != "" {
		t.Fatalf("listed %+v %v, want the failure gone after a firing that was sent", all, err)
	}
}

// Two processes firing over the same files at once claim a due time
// once between them.
func TestTwoProcessesFireADueTimeOnce(t *testing.T) {
	h := newHub(t)
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 1})
	h.clock.now = at(11, 10, 1)
	other := h.service()
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		s := h.Service
		if i%2 == 1 {
			s = other
		}
		wg.Go(func() { errs[i] = s.Fire(context.Background()) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if len(h.sender.sent) != 1 {
		t.Fatalf("sent %d, want the due time once", len(h.sender.sent))
	}
}

func TestChangeAndRemove(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	hourly := automation.Schedule{Every: automation.EveryHours, Interval: 1}
	a := h.create(hourly)
	change := func(now time.Time, d automation.Draft) {
		t.Helper()
		h.clock.now = now
		if _, err := h.Change(ctx, a.ID, d); err != nil {
			t.Fatal(err)
		}
	}
	d := draft(hourly, "report", false)
	change(at(11, 10, 30), d)
	if sent := h.fireAt(at(11, 15, 0)); sent != 0 {
		t.Fatalf("one turned off sent %d", sent)
	}
	d.Spec.On = true
	change(at(11, 15, 0), d)
	if sent := h.fireAt(at(11, 15, 59)); sent != 0 {
		t.Fatalf("turning on fired what was due while off: %d", sent)
	}
	d.Instruction = "summary"
	change(at(11, 15, 59), d)
	if sent := h.fireAt(at(11, 16, 0)); sent != 1 || h.sender.sent[0].Body != "summary" {
		t.Fatalf("a new text moved the due time or was not sent: %d %+v", sent, h.sender.sent)
	}
	d.Spec.Schedule = &automation.Schedule{Every: automation.EveryDay, At: "9:30"}
	change(at(12, 12, 0), d)
	if sent := h.fireAt(at(12, 12, 0)); sent != 0 {
		t.Fatalf("a new schedule fired what was before it: %d", sent)
	}

	h.open()
	all, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Instruction != "summary" || all[0].Spec.Schedule.At != "09:30" || !all[0].Spec.On ||
		all[0].Status.LastFiredAt == nil || !all[0].Status.LastFiredAt.Equal(at(11, 16, 0)) {
		t.Fatalf("listed %+v after a restart", all)
	}

	if _, err := os.Stat(filepath.Join(h.dir, a.ID+".md")); err != nil {
		t.Fatalf("the automation is no file %s.md: %v", a.ID, err)
	}
	if err := h.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.dir, a.ID+".md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a removed automation's file is still there: %v", err)
	}
	if err := h.Remove(ctx, a.ID); !errors.Is(err, automation.ErrUnknown) {
		t.Fatalf("removing it again answered %v", err)
	}
	if _, err := h.Change(ctx, a.ID, d); !errors.Is(err, automation.ErrUnknown) {
		t.Fatalf("changing a removed one answered %v", err)
	}
}

func TestCreateRefuses(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	if err := sqlite.New(h.db).Add(ctx, participant.Participant{
		ID: participant.OwnerID, Kind: participant.KindPerson, Name: "owner",
	}); err != nil {
		t.Fatal(err)
	}
	daily := automation.Schedule{Every: automation.EveryDay, At: "09:00"}
	with := func(change func(*automation.Draft)) automation.Draft {
		d := draft(daily, "x", true)
		change(&d)
		return d
	}
	for name, test := range map[string]struct {
		draft automation.Draft
		want  error
	}{
		"no instruction": {draft(daily, "", true), automation.ErrText},
		"the owner":      {with(func(d *automation.Draft) { d.Spec.Bot = participant.OwnerID }), automation.ErrBot},
		"no schedule":    {with(func(d *automation.Draft) { d.Spec.Schedule = nil }), automation.ErrSchedule},
		"no interval": {
			draft(automation.Schedule{Every: automation.EveryMinutes}, "x", true), automation.ErrSchedule,
		},
		"no such time": {
			draft(automation.Schedule{Every: automation.EveryDay, At: "24:00"}, "x", true), automation.ErrSchedule,
		},
		"weekly on no day": {
			draft(automation.Schedule{Every: automation.EveryWeek, At: "09:00"}, "x", true), automation.ErrSchedule,
		},
		"a cron line": {draft(automation.Schedule{Every: "* * * * *"}, "x", true), automation.ErrSchedule},
		"a scope it does not know": {
			with(func(d *automation.Draft) { d.Spec.When.Scope = "world" }), automation.ErrWhen,
		},
		"an output it does not know": {
			with(func(d *automation.Draft) { d.Spec.Allow.Outputs = []string{"shell"} }), automation.ErrAllow,
		},
		"every tool": {with(func(d *automation.Draft) { d.Spec.Allow.All = true }), automation.ErrAllow},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.Create(ctx, test.draft); !errors.Is(err, test.want) {
				t.Errorf("Create answered %v, want %v", err, test.want)
			}
		})
	}
	if all, err := h.List(ctx); err != nil || len(all) != 0 {
		t.Fatalf("listed %v %v, want none kept", all, err)
	}
}

// An instruction the daemon would refuse fails every firing, so it is
// refused when it is set.
func TestCreateAndChangeRefuseATextNoMessageTakes(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	d := draft(automation.Schedule{Every: automation.EveryDay, At: "09:00"}, unsendable, true)
	if _, err := h.Create(ctx, d); !errors.Is(err, automation.ErrLong) {
		t.Fatalf("Create answered %v, want %v", err, automation.ErrLong)
	}
	d.Instruction = "report"
	a, err := h.Create(ctx, d)
	if err != nil {
		t.Fatalf("an instruction a message takes was refused: %v", err)
	}
	d.Instruction = unsendable
	if _, err := h.Change(ctx, a.ID, d); !errors.Is(err, automation.ErrLong) {
		t.Fatalf("Change answered %v, want %v", err, automation.ErrLong)
	}
	all, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Instruction != "report" {
		t.Fatalf("listed %+v, want the instruction a message takes kept", all)
	}
}

func TestNextFiring(t *testing.T) {
	ctx := context.Background()
	for name, test := range map[string]struct {
		schedule automation.Schedule
		// read is when the automation is read, after its creation at
		// start.
		read time.Time
		want time.Time
	}{
		"every 15 minutes": {
			automation.Schedule{Every: automation.EveryMinutes, Interval: 15}, start, at(11, 10, 15),
		},
		"every 3 hours": {
			automation.Schedule{Every: automation.EveryHours, Interval: 3}, start, at(11, 13, 0),
		},
		"daily, past today's time": {
			automation.Schedule{Every: automation.EveryDay, At: "09:00"}, start, at(12, 9, 0),
		},
		"daily, before today's time": {
			automation.Schedule{Every: automation.EveryDay, At: "18:30"}, start, at(11, 18, 30),
		},
		"weekly on Monday and Wednesday": {
			automation.Schedule{Every: automation.EveryWeek, At: "08:00", Days: []time.Weekday{time.Wednesday, time.Monday}},
			start, at(14, 8, 0),
		},
		"a due time missed while the app was closed is now": {
			automation.Schedule{Every: automation.EveryDay, At: "09:00"}, at(13, 12, 0), at(13, 12, 0),
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			created := h.create(test.schedule)
			if created.Status.NextAt == nil {
				t.Fatal("Create answered no next firing")
			}
			h.clock.now = test.read
			all, err := h.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || all[0].Status.NextAt == nil || !all[0].Status.NextAt.Equal(test.want) {
				t.Fatalf("listed %+v, want the next firing at %v", all, test.want)
			}
		})
	}
}

func TestNextFiringMovesWithFiringsAndOff(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	hourly := automation.Schedule{Every: automation.EveryHours, Interval: 1}
	a := h.create(hourly)
	if sent := h.fireAt(at(11, 11, 0)); sent != 1 {
		t.Fatalf("sent %d, want the first firing", sent)
	}
	all, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Status.NextAt == nil || !all[0].Status.NextAt.Equal(at(11, 12, 0)) {
		t.Fatalf("listed %+v after a firing, want the next at 12:00", all)
	}
	off, err := h.Change(ctx, a.ID, draft(hourly, "report", false))
	if err != nil {
		t.Fatal(err)
	}
	if off.Status.NextAt != nil {
		t.Fatalf("one turned off fires next at %v", off.Status.NextAt)
	}
	on, err := h.Change(ctx, a.ID, draft(hourly, "report", true))
	if err != nil {
		t.Fatal(err)
	}
	if on.Status.NextAt == nil || !on.Status.NextAt.Equal(at(11, 12, 0)) {
		t.Fatalf("turned on at 11:00 it fires next at %v, want 12:00", on.Status.NextAt)
	}
}

// The task a firing gives may call what the automation allows, and
// nothing once it is gone.
func TestAllowsTool(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	d := draft(automation.Schedule{Every: automation.EveryDay, At: "09:00"}, "report", true)
	d.Spec.Allow.Outputs = []string{"mail"}
	a, err := h.Create(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	for tool, want := range map[string]bool{"list_inbox": true, "send_mail": true, "send_chat": false} {
		if got, err := h.AllowsTool(ctx, a.ID, tool); err != nil || got != want {
			t.Errorf("Permits(%s) answered %v %v, want %v", tool, got, err, want)
		}
	}
	if err := h.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := h.AllowsTool(ctx, a.ID, "list_inbox"); err != nil || got {
		t.Fatalf("a removed automation permits: %v %v", got, err)
	}
}

// Only an automation converted from before allows every tool: a change
// keeps it, and none starts to.
func TestChangeKeepsButNeverWidensEveryTool(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	daily := automation.Schedule{Every: automation.EveryDay, At: "09:00"}
	files, err := filestore.Open(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	old := automation.FromLegacy("OLD", "mira", daily, "report", true, start, nil)
	if err := files.Add(ctx, old); err != nil {
		t.Fatal(err)
	}
	d := automation.Draft{Spec: old.Spec, Instruction: "summary"}
	if _, err := h.Change(ctx, "OLD", d); err != nil {
		t.Fatalf("a converted automation kept allowing every tool was refused: %v", err)
	}
	a := h.create(daily)
	if _, err := h.Change(ctx, a.ID, d); !errors.Is(err, automation.ErrAllow) {
		t.Fatalf("widening to every tool answered %v", err)
	}
}

// A file the owner wrote that holds no automation is listed with why,
// and fires nothing.
func TestAFileThatIsNoAutomationIsListedAndNotFired(t *testing.T) {
	h := newHub(t)
	if err := os.WriteFile(filepath.Join(h.dir, "notes.md"), []byte("just notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 1})
	if sent := h.fireAt(at(11, 10, 1)); sent != 1 {
		t.Fatalf("sent %d, want the one automation", sent)
	}
	all, err := h.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("listed %+v", all)
	}
	for _, r := range all {
		if r.ID == "notes" && (r.Status.Error == "" || r.Spec.On) {
			t.Fatalf("the notes are listed %+v, want why they are no automation", r)
		}
	}
}

// An automation runs a bot that signs in with a login as it runs one on
// an API key, and is not shown as held (ADR-0450 decision 24).
func TestFireRunsABotOnALogin(t *testing.T) {
	h := newHub(t)
	h.engines.apiKey["mira"] = false
	a := h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 15})

	got, err := h.Get(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status.Held || got.Status.NextAt == nil {
		t.Fatalf("held %v, next %v", got.Status.Held, got.Status.NextAt)
	}
	if sent := h.fireAt(start.Add(16 * time.Minute)); sent != 1 {
		t.Fatalf("a bot on a login was sent %d", sent)
	}
	got, err = h.Get(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status.Held || got.Status.LastFiredAt == nil {
		t.Fatalf("held %v, last fired %v", got.Status.Held, got.Status.LastFiredAt)
	}
}

// The due times that pass while an earlier firing's task has not ended
// are one firing once it has.
func TestFire_SendsNoneWhileAnEarlierTaskHasNotEnded(t *testing.T) {
	h := newHub(t)
	a := h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 15})
	h.sender.queued = map[string]bool{a.ID: true}
	for _, after := range []time.Duration{16, 31, 46} {
		if sent := h.fireAt(start.Add(after * time.Minute)); sent != 0 {
			t.Fatalf("sent %d with a task waiting", sent)
		}
	}

	h.sender.queued = nil

	if sent := h.fireAt(start.Add(47 * time.Minute)); sent != 1 {
		t.Fatalf("sent %d once the task ended", sent)
	}
	if sent := h.fireAt(start.Add(48 * time.Minute)); sent != 0 {
		t.Fatalf("sent %d for the times missed", sent)
	}
}

// A due time is kept where whether the bot was given a key cannot be
// read, so that one of a day is not lost.
func TestFire_KeepsTheDueTimeWhereTheKeyCannotBeRead(t *testing.T) {
	h := newHub(t)
	h.engines.apiKey["mira"] = false
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 15})
	h.engines.unread = errors.New("unread")
	h.clock.now = start.Add(16 * time.Minute)
	if err := h.Fire(context.Background()); err == nil {
		t.Fatal("no error")
	}

	h.engines.unread = nil

	if sent := h.fireAt(start.Add(17 * time.Minute)); sent != 1 {
		t.Fatalf("sent %d", sent)
	}
}

// A key given as a firing is under way keeps it from the login the key
// takes the place of.
func TestFire_SendsNothingToABotGivenAKeyAsItFires(t *testing.T) {
	h := newHub(t)
	h.engines.apiKey["mira"] = false
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 15})
	h.engines.givenLater = true

	if sent := h.fireAt(start.Add(16 * time.Minute)); sent != 0 {
		t.Fatalf("sent %d", sent)
	}
}

// A bot given a model key runs on it once it is started again, as the
// daemon knows once it asked for the bot's workspace: until then its
// automation stays due.
func TestFireKeepsDueTheAutomationOfABotThatStartsOnItsKey(t *testing.T) {
	h := newHub(t)
	h.engines.apiKey["mira"], h.engines.given = false, map[string]bool{"mira": true}
	a := h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 15})

	if sent := h.fireAt(start.Add(16 * time.Minute)); sent != 0 {
		t.Fatalf("a held automation sent %d", sent)
	}
	got, err := h.Get(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Status.Held || !got.Status.Restart || got.Status.Unchecked || got.Status.CheckKey {
		t.Fatalf("the status is %+v", got.Status)
	}
	h.engines.broken = true
	if got, err = h.Get(context.Background(), a.ID); err != nil || got.Status.Restart || !got.Status.CheckKey {
		t.Fatalf("with a key it cannot run on the status is %+v, error %v", got.Status, err)
	}

	h.engines.apiKey["mira"] = true
	if sent := h.fireAt(start.Add(17 * time.Minute)); sent != 1 {
		t.Fatalf("the due time kept sent %d", sent)
	}
	if got, err = h.Get(context.Background(), a.ID); err != nil || got.Status.Held || got.Status.Restart {
		t.Fatalf("held %v, restart %v, error %v", got.Status.Held, got.Status.Restart, err)
	}
}

func TestFireHoldsASignInThatCannotBeRead(t *testing.T) {
	h := newHub(t)
	a := h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 15})
	h.engines.err = errors.New("the daemon does not answer")
	h.clock.now = start.Add(16 * time.Minute)

	if err := h.Fire(context.Background()); err == nil {
		t.Fatal("the unread sign-in was not reported")
	}
	got, err := h.Get(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.sender.sent) != 0 || !got.Status.Held || !got.Status.Unchecked || got.Status.Error == "" {
		t.Fatalf("sent %d, held %v, error %q", len(h.sender.sent), got.Status.Held, got.Status.Error)
	}
}

// A file that says which messages wake its automation is read, keeps
// what it says, and fires on its schedule.
func TestAFileWithAConditionFiresOnItsSchedule(t *testing.T) {
	h := newHub(t)
	file := "---\nbot: \"mira\"\nschedule: {\"every\":\"day\",\"at\":\"09:00\"}\non: true\n" +
		"when: {\"scope\":\"anyone\",\"senders\":[\"noor\"],\"contains\":[\"order\"]}\n---\nAnswer the orders.\n"
	if err := os.WriteFile(filepath.Join(h.dir, "old.md"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(h.dir, "old.md"), start, start); err != nil {
		t.Fatal(err)
	}

	if sent := h.fireAt(at(11, 23, 0)); sent != 0 {
		t.Fatalf("before its due time it sent %d", sent)
	}
	if sent := h.fireAt(at(12, 9, 1)); sent != 1 {
		t.Fatalf("at its due time it sent %d, want 1", sent)
	}
	if got := h.sender.sent[0]; got.Recipient != "mira" || got.Body != "Answer the orders." {
		t.Fatalf("sent %+v", got)
	}
	got, err := h.Get(context.Background(), "old")
	if err != nil {
		t.Fatal(err)
	}
	want := automation.Condition{Scope: automation.ScopeAnyone, Senders: []string{"noor"}, Contains: []string{"order"}}
	if !reflect.DeepEqual(got.Spec.When, want) {
		t.Fatalf("the condition reads %+v, want %+v", got.Spec.When, want)
	}
}

func TestFire_SkipsWhatPassedWhileTheStopSwitchWasOn(t *testing.T) {
	h := newHub(t)
	a := h.create(automation.Schedule{Every: automation.EveryDay, At: "11:00"})
	h.sender.held.On = true
	assert.Zero(t, h.fireAt(at(11, 11, 0)))
	h.open()

	h.sender.held = message.StopSwitch{ReleasedAt: at(11, 11, 40)}

	assert.Zero(t, h.fireAt(at(11, 11, 40)))
	shown, err := h.Get(t.Context(), a.ID)
	require.NoError(t, err)
	assert.Equal(t, at(12, 11, 0), *shown.Status.NextAt)
	assert.Equal(t, 1, h.fireAt(at(12, 11, 0)))
}

// What the app missed while closed still fires once, where the switch
// was last turned off before the time passed.
func TestFire_FiresOnceForWhatWasMissedAfterTheStopSwitchWasTurnedOff(t *testing.T) {
	h := newHub(t)
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 30})
	h.sender.held = message.StopSwitch{ReleasedAt: at(11, 10, 5)}

	assert.Equal(t, 1, h.fireAt(at(11, 11, 40)))
	assert.Zero(t, h.fireAt(at(11, 11, 41)))
}

func TestFire_KeepsDueWhatTheStopSwitchRefusedAsItWasSent(t *testing.T) {
	h := newHub(t)
	a := h.create(automation.Schedule{Every: automation.EveryDay, At: "11:00"})
	h.sender.refuses = true
	assert.Zero(t, h.fireAt(at(11, 11, 0)))
	fired, err := h.Get(t.Context(), a.ID)
	require.NoError(t, err)
	assert.Empty(t, fired.Status.Error)
	assert.Nil(t, fired.Status.LastFiredAt)

	h.sender.refuses = false
	assert.Equal(t, 1, h.fireAt(at(11, 11, 1)))
}

// A provider would refuse what a model the key does not allow asks, so
// the bot is not run and the automation says why.
func TestFire_ABotWhoseModelItsKeyDoesNotAllowIsNotRunAndTheStatusSaysSo(t *testing.T) {
	h := newHub(t)
	a := h.create(automation.Schedule{Every: automation.EveryDay, At: "09:00"})
	h.engines.lacks = map[string]bool{"mira": true}

	assert.Zero(t, h.fireAt(at(12, 9, 0)))

	got, err := h.Get(t.Context(), a.ID)
	require.NoError(t, err)
	assert.Equal(t, automation.ReasonModel, got.Status.Error)
}
