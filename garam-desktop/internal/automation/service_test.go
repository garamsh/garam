package automation_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	automationsqlite "github.com/garamsh/garam/garam-desktop/internal/automation/sqlite"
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
	sent []message.Draft
	err  error
}

func (s *sender) Send(_ context.Context, d message.Draft) (message.Message, error) {
	s.sent = append(s.sent, d)
	return message.Message{}, s.err
}

// unsendable is the one text the sender takes as no message.
const unsendable = "a text longer than a message takes"

func (s *sender) Fits(body string) bool {
	return body != unsendable
}

type noDaemon struct{ participant.Bots }

// hub is automations over a hub.db that outlives a run of the app.
type hub struct {
	t      *testing.T
	path   string
	db     *sql.DB
	clock  clock
	sender sender
	automation.Service
}

func newHub(t *testing.T) *hub {
	t.Helper()
	h := &hub{t: t, path: filepath.Join(t.TempDir(), "hub.db"), clock: clock{now: start}}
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
	participants := participant.NewService(sqlite.New(db), noDaemon{})
	h.Service = automation.NewService(automationsqlite.New(db), participants, &h.sender,
		func() time.Time { return h.clock.now })
}

func (h *hub) create(schedule automation.Schedule) automation.Automation {
	h.t.Helper()
	a, err := h.Create(context.Background(),
		automation.Draft{Bot: "mira", Schedule: schedule, Text: "report", On: true})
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
	if err := h.Fire(context.Background()); err != nil {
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
	h.create(automation.Schedule{Every: automation.EveryMinutes, Interval: 1})
	h.fireAt(at(11, 10, 1))
	want := message.Draft{Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "report"}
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
	d := automation.Draft{Bot: "mira", Schedule: hourly, Text: "report", On: false}
	change(at(11, 10, 30), d)
	if sent := h.fireAt(at(11, 15, 0)); sent != 0 {
		t.Fatalf("one turned off sent %d", sent)
	}
	d.On = true
	change(at(11, 15, 0), d)
	if sent := h.fireAt(at(11, 15, 59)); sent != 0 {
		t.Fatalf("turning on fired what was due while off: %d", sent)
	}
	d.Text = "summary"
	change(at(11, 15, 59), d)
	if sent := h.fireAt(at(11, 16, 0)); sent != 1 || h.sender.sent[0].Body != "summary" {
		t.Fatalf("a new text moved the due time or was not sent: %d %+v", sent, h.sender.sent)
	}
	d.Schedule = automation.Schedule{Every: automation.EveryDay, At: "9:30"}
	change(at(12, 12, 0), d)
	if sent := h.fireAt(at(12, 12, 0)); sent != 0 {
		t.Fatalf("a new schedule fired what was before it: %d", sent)
	}

	h.open()
	all, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Text != "summary" || all[0].Schedule.At != "09:30" || !all[0].On ||
		all[0].LastFiredAt == nil || !all[0].LastFiredAt.Equal(at(11, 16, 0)) {
		t.Fatalf("listed %+v after a restart", all)
	}

	if err := h.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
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
	for name, test := range map[string]struct {
		draft automation.Draft
		want  error
	}{
		"no text": {automation.Draft{Bot: "mira", Schedule: daily}, automation.ErrText},
		"the owner": {
			automation.Draft{Bot: participant.OwnerID, Schedule: daily, Text: "x"}, automation.ErrBot,
		},
		"no interval": {automation.Draft{
			Bot: "mira", Text: "x", Schedule: automation.Schedule{Every: automation.EveryMinutes},
		}, automation.ErrSchedule},
		"no such time": {automation.Draft{
			Bot: "mira", Text: "x", Schedule: automation.Schedule{Every: automation.EveryDay, At: "24:00"},
		}, automation.ErrSchedule},
		"weekly on no day": {automation.Draft{
			Bot: "mira", Text: "x", Schedule: automation.Schedule{Every: automation.EveryWeek, At: "09:00"},
		}, automation.ErrSchedule},
		"a cron line": {automation.Draft{
			Bot: "mira", Text: "x", Schedule: automation.Schedule{Every: "* * * * *"},
		}, automation.ErrSchedule},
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

// A text the daemon would refuse fails every firing, so it is refused
// when it is set.
func TestCreateAndChangeRefuseATextNoMessageTakes(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	d := automation.Draft{
		Bot: "mira", Schedule: automation.Schedule{Every: automation.EveryDay, At: "09:00"}, Text: unsendable,
	}
	if _, err := h.Create(ctx, d); !errors.Is(err, automation.ErrLong) {
		t.Fatalf("Create answered %v, want %v", err, automation.ErrLong)
	}
	d.Text = "report"
	a, err := h.Create(ctx, d)
	if err != nil {
		t.Fatalf("a text a message takes was refused: %v", err)
	}
	d.Text = unsendable
	if _, err := h.Change(ctx, a.ID, d); !errors.Is(err, automation.ErrLong) {
		t.Fatalf("Change answered %v, want %v", err, automation.ErrLong)
	}
	all, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Text != "report" {
		t.Fatalf("listed %+v, want the text a message takes kept", all)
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
			if created.NextAt == nil {
				t.Fatal("Create answered no next firing")
			}
			h.clock.now = test.read
			all, err := h.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || all[0].NextAt == nil || !all[0].NextAt.Equal(test.want) {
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
	if len(all) != 1 || all[0].NextAt == nil || !all[0].NextAt.Equal(at(11, 12, 0)) {
		t.Fatalf("listed %+v after a firing, want the next at 12:00", all)
	}
	off, err := h.Change(ctx, a.ID, automation.Draft{Bot: "mira", Schedule: hourly, Text: "report", On: false})
	if err != nil {
		t.Fatal(err)
	}
	if off.NextAt != nil {
		t.Fatalf("one turned off fires next at %v", off.NextAt)
	}
	on, err := h.Change(ctx, a.ID, automation.Draft{Bot: "mira", Schedule: hourly, Text: "report", On: true})
	if err != nil {
		t.Fatal(err)
	}
	if on.NextAt == nil || !on.NextAt.Equal(at(11, 12, 0)) {
		t.Fatalf("turned on at 11:00 it fires next at %v, want 12:00", on.NextAt)
	}
}
