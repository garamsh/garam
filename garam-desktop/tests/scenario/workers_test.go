package scenario_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workerdaemon "github.com/garamsh/garam/garam-desktop/internal/worker/daemon"
	workersqlite "github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
)

// The owner tells a bot about its worker, stops it and the chat's
// others, and deletes what one left behind.
func TestStory_TheOwnerActsOnWorkers(t *testing.T) {
	s := begin(t)
	for _, name := range []string{"scout", "mira"} {
		_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: name, SOUL: "You help."})
		require.NoError(t, err)
	}
	local := place.New(nil)
	runs := app.NewWorkerRuns(s.db, local, s.hub.Secrets, s.hub.Messages, s.hub.Runs, func() int { return 0 }, nil, nil, time.Now)
	changed := 0
	acts := app.NewWorkerActs(runs, app.NewMessageService(s.hub.Messages), messagedaemon.New(local), func() { changed++ }, nil)
	start := func(bot, name string) worker.Worker {
		t.Helper()
		w, err := runs.Start(t.Context(), worker.Draft{
			Bot: bot, Chat: bot, Name: name, Work: "work", StartedBy: s.asked(t, bot),
			Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
		})
		require.NoError(t, err)
		return w
	}
	state := func(w worker.Worker) worker.State {
		t.Helper()
		d, err := runs.Read(t.Context(), w.ID)
		require.NoError(t, err)
		return d.State
	}
	one, two, three := start("scout", "one"), start("scout", "two"), start("scout", "three")
	others := start("mira", "one")

	said, err := acts.SendAbout(t.Context(), one.ID, "how far", "")
	require.NoError(t, err)
	assert.Equal(t, one.ID, said.AboutWorker)
	assert.Equal(t, "scout", said.Recipient)

	require.NoError(t, acts.Stop(t.Context(), one.ID))
	assert.Equal(t, worker.StateStopped, state(one))
	assert.Equal(t, worker.StateWaiting, state(two))

	require.NoError(t, acts.StopAll(t.Context(), "scout", "scout"))
	assert.Equal(t, worker.StateStopped, state(two))
	assert.Equal(t, worker.StateStopped, state(three))
	assert.Equal(t, worker.StateWaiting, state(others))

	// A dismissed worker that never ran leaves nothing.
	_, err = runs.Dismiss(t.Context(), three.ID, worker.WhyByLead)
	require.NoError(t, err)
	kept, err := runs.Kept(t.Context(), "scout")
	require.NoError(t, err)
	assert.Empty(t, kept)

	// One whose files are kept, on a daemon that cannot check them, is
	// unknown, and the owner deletes it as that.
	_, err = runs.Dismiss(t.Context(), others.ID, worker.WhyByLead)
	require.NoError(t, err)
	require.NoError(t, workerdaemon.New(local, "").Declare(t.Context(), others))
	size := int64(12)
	require.NoError(t, workersqlite.New(s.db).SetKept(t.Context(), others.ID, &size))
	left, err := acts.Left(t.Context(), others.ID)
	require.NoError(t, err)
	assert.True(t, left.Unknown)
	assert.Empty(t, left.Checked)
	require.NoError(t, acts.DeleteFiles(t.Context(), others.ID, left.Checked))
	_, err = local.Describe(t.Context(), others.SideBot)
	assert.ErrorIs(t, err, place.ErrNotFound)
	kept, err = runs.Kept(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, kept)
	assert.Equal(t, 3, changed)

	// Words about a worker are refused where it is none.
	_, err = acts.SendAbout(t.Context(), "w-none", "how far", "")
	assert.Error(t, err)
	_, err = s.hub.Messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "owner", Recipient: "mira", Body: "how far", Own: true, AboutWorker: one.ID,
	})
	assert.Error(t, err)
}

// worked is the workers' service over the story's daemon, as the app
// wires it: told of each Bot its client deletes.
func (s *story) worked() (*place.Client, *worker.Service) {
	local := place.New(nil)
	runs := app.NewWorkerRuns(s.db, local, s.hub.Secrets, s.hub.Messages, s.hub.Runs, func() int { return 0 }, nil, nil, time.Now)
	local.OnDelete(runs.BotLeaving, runs.BotGone, runs.BotStayed)
	return local, runs
}

// asked is a message of the owner's to the bot, which a worker is
// started from.
func (s *story) asked(t *testing.T, bot string) string {
	t.Helper()
	m, err := s.hub.Messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Own: true, Recipient: bot, Body: "do it",
	})
	require.NoError(t, err)
	return m.ID
}

// started is a worker of the bot's whose first turn is given.
func (s *story) started(t *testing.T, runs *worker.Service, bot, name string) worker.Worker {
	t.Helper()
	w, err := runs.Start(t.Context(), worker.Draft{
		Bot: bot, Chat: bot, Name: name, Work: "work", StartedBy: s.asked(t, bot),
		Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
	})
	require.NoError(t, err)
	require.NoError(t, runs.Round(t.Context()))
	return w
}

// A lead deleted takes its workers with it: their folders go as its own
// do, before the daemon deletes it and them with it (OBJ-13), and no
// record of them stays for a later Bot of its name (ADR-0505 decision
// 12).
func TestStory_ADeletedLeadLeavesNothingOfItsWorkers(t *testing.T) {
	s := begin(t)
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	local, runs := s.worked()
	w := s.started(t, runs, own.ID, "one")
	sides, err := local.SidesOf(t.Context(), own.ID)
	require.NoError(t, err)
	require.Len(t, sides, 1)

	places := app.NewPlaceService(local, nil, nil, nil, app.WithSecrets(s.hub.Secrets))
	check, err := places.CheckDelete(t.Context(), own.ID, false)
	require.NoError(t, err)
	require.Equal(t, app.DeleteCheck{}, check)
	answer, err := places.DeleteAfterTask(t.Context(), own.ID, place.FolderRemoval{})
	require.NoError(t, err)
	require.True(t, answer.Deleted, "%+v", answer)

	assert.Equal(t, []string{"check " + own.ID, "check " + w.SideBot, "folders " + own.ID, "folders " + w.SideBot, "bot " + own.ID}, s.daemon.removals)
	_, err = runs.Read(t.Context(), w.ID)
	assert.ErrorIs(t, err, worker.ErrUnknown)
	assert.Empty(t, s.daemon.permanent)
}

// A deletion for good removes the workers' folders for good too, and one
// to the trash says beforehand where a worker's alone cannot go there.
func TestStory_ALeadsWorkersFoldersGoAsItsOwnDo(t *testing.T) {
	s := begin(t)
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	local, runs := s.worked()
	w := s.started(t, runs, own.ID, "one")
	places := app.NewPlaceService(local, nil, nil, nil, app.WithSecrets(s.hub.Secrets))
	s.daemon.refuse("check "+w.SideBot, v1alpha1.Error{Error: v1alpha1.ErrTrashUnavailable})

	check, err := places.CheckDelete(t.Context(), own.ID, false)
	require.NoError(t, err)
	assert.Equal(t, app.DeleteCheck{TrashUnavailable: true}, check)

	answer, err := places.DeleteAfterTask(t.Context(), own.ID, place.FolderRemoval{Permanent: true})
	require.NoError(t, err)
	require.True(t, answer.Deleted, "%+v", answer)
	assert.Equal(t, []string{own.ID, w.SideBot}, s.daemon.permanent)
}

// A deletion the daemon refuses leaves the bot, and no mark that one is
// still asked for.
func TestStory_ARefusedDeletionKeepsNoMark(t *testing.T) {
	s := begin(t)
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	local, _ := s.worked()
	s.daemon.refuse("bot "+own.ID, v1alpha1.Error{Error: v1alpha1.ErrOwnerConflict})

	assert.ErrorIs(t, local.DeleteNow(t.Context(), own.ID), place.ErrOwnerConflict)

	marked, err := workersqlite.New(s.db).Departing(t.Context())
	require.NoError(t, err)
	assert.Empty(t, marked)
}

// An app that ends between the daemon's deletion of a lead and the
// removal of its workers' records removes them at its next start, and
// none of a lead the daemon still holds.
func TestStory_TheNextStartFinishesALeadsDeletion(t *testing.T) {
	s := begin(t)
	for _, name := range []string{"scout", "mira"} {
		_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: name, SOUL: "You help."})
		require.NoError(t, err)
	}
	local, runs := s.worked()
	gone, stays := s.started(t, runs, "scout", "one"), s.started(t, runs, "mira", "one")
	require.NoError(t, runs.BotLeaving(t.Context(), "scout"))
	require.NoError(t, runs.BotLeaving(t.Context(), "mira"))
	assert.ErrorIs(t, runs.BotGone(t.Context(), "mira"), worker.ErrState)
	// Deleted by a client that tells the workers nothing.
	require.NoError(t, place.New(nil).DeleteNow(t.Context(), "scout"))
	_, err := runs.Read(t.Context(), gone.ID)
	require.NoError(t, err)

	again := app.NewWorkerRuns(s.db, local, s.hub.Secrets, s.hub.Messages, s.hub.Runs, func() int { return 0 }, nil, nil, time.Now)
	require.NoError(t, again.Round(t.Context()))

	_, err = again.Read(t.Context(), gone.ID)
	assert.ErrorIs(t, err, worker.ErrUnknown)
	_, err = again.Read(t.Context(), stays.ID)
	assert.NoError(t, err)
}

// A lead whose deletion cannot be kept for the next start is not
// deleted: its workers' records would outlive it.
func TestStory_ALeadStaysWhereItsDeletionCannotBeKept(t *testing.T) {
	s := begin(t)
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	local := place.New(nil)
	refused := errors.New("not kept")
	local.OnDelete(
		func(context.Context, string) error { return refused },
		func(context.Context, string) error { t.Error("told of a bot that stayed"); return nil },
		func(context.Context, string) error { t.Error("no deletion was asked of the daemon"); return nil })

	assert.ErrorIs(t, local.DeleteNow(t.Context(), own.ID), refused)

	_, err = local.Describe(t.Context(), own.ID)
	assert.NoError(t, err)
}

// A side Bot left without a record, as a database put back leaves one, is
// shown to the owner, who deletes it. Those of the records are not.
func TestStory_ASideBotWithoutARecordIsTheOwnersToDelete(t *testing.T) {
	s := begin(t)
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	local, runs := s.worked()
	kept := s.started(t, runs, own.ID, "one")
	require.NoError(t, local.DeclareWorker(t.Context(), "lost", own.ID, "work", ""))
	sides := app.NewUnknownSideService(local, worker.NewReader(workersqlite.New(s.db)).SideBots,
		app.ChatSides(local.Bots, s.hub.Messages.Chats))

	unknown, err := sides.UnknownSides(t.Context())
	require.NoError(t, err)
	require.Len(t, unknown, 1)
	assert.Equal(t, "lost", unknown[0].Name)
	assert.Equal(t, own.ID, unknown[0].Bot)
	assert.ErrorIs(t, sides.StopUnknownSide(t.Context(), kept.SideBot), app.ErrSideKnown)

	require.NoError(t, sides.StopUnknownSide(t.Context(), "lost"))
	answer, err := sides.DeleteUnknownSide(t.Context(), "lost", false)
	require.NoError(t, err)
	assert.Equal(t, app.LeftAnswer{}, answer)
	_, err = local.Describe(t.Context(), "lost")
	assert.ErrorIs(t, err, place.ErrNotFound)
	assert.Contains(t, s.daemon.removals, "folders lost")
}

// table is a lead in hand of a turn, with the workers it starts in it.
type table struct {
	*story
	t     *testing.T
	local *place.Client
	runs  *worker.Service
	// turn is the lead's.
	turn given
}

// laid is a story in which scout's turn is in hand.
func laid(t *testing.T) *table {
	t.Helper()
	// An isolated bot, which alone is woken by itself.
	unisolated := false
	s := beginWith(t, func(p *app.HubParts) { p.Seats = developing{SeatPlace: p.Daemon, on: &unisolated} })
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	s.chat(t, "scout", "go")
	local, runs := s.worked()
	return &table{story: s, t: t, local: local, runs: runs, turn: s.wake(t, "scout")}
}

func (l *table) start(name string) worker.Worker {
	l.t.Helper()
	w, err := l.runs.Start(l.t.Context(), worker.Draft{
		Bot: "scout", Chat: "scout", Name: name, Work: "work " + name, StartedBy: l.turn.id,
		Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
	})
	require.NoError(l.t, err)
	l.round()
	return w
}

func (l *table) round() {
	l.t.Helper()
	require.NoError(l.t, l.runs.Round(l.t.Context()))
}

// stands is the worker's state and why.
func (l *table) stands(w worker.Worker) (worker.State, worker.Why) {
	l.t.Helper()
	d, err := l.runs.Read(l.t.Context(), w.ID)
	require.NoError(l.t, err)
	return d.State, d.Why
}

func (l *table) working(w worker.Worker) {
	l.t.Helper()
	state, why := l.stands(w)
	assert.Equal(l.t, worker.StateWorking, state, "%s: %s", w.Name, why)
}

// woken is the turn scout is given for a wake, which one pass of the
// courier makes and the next delivers.
func (l *table) woken() given {
	l.t.Helper()
	l.deliver(l.t)
	return l.wake(l.t, "scout")
}

// quiet says that no wake of scout's is made or delivered.
func (l *table) quiet() {
	l.t.Helper()
	l.deliver(l.t)
	l.idle(l.t, "scout")
}

// finishes is the worker's engine ending the turn it was given.
func (l *table) finishes(w worker.Worker) {
	l.t.Helper()
	fresh := l.daemon.fresh(w.SideBot)
	require.Len(l.t, fresh, 1)
	l.daemon.take(fresh[0])
	require.NoError(l.t, l.daemon.FinishMessage(w.SideBot, fresh[0].id, v1alpha1.OutcomeDone, "did "+w.Name))
}

// tells is one pass of the app's teller.
func (l *table) tells() {
	l.t.Helper()
	require.NoError(l.t, worker.NewTeller(workersqlite.New(l.db), l.hub.Messages).Tell(l.t.Context()))
}

// The lead's turn ending, the app closing and the daemon starting again
// leave its workers at work, and the app that starts again wakes the lead
// once for all that ended meanwhile (ADR-0505 decision 12).
func TestStory_AWorkerOutlivesItsLeadsTurnAndTheApp(t *testing.T) {
	l := laid(t)
	one, two, three := l.start("one"), l.start("two"), l.start("three")

	l.end(t, "scout", l.turn.id, "started them")
	l.round()
	l.working(one)

	l.daemon.Restart()
	l.round()
	l.working(three)

	// The app is closed, and two turns end at the daemon.
	l.finishes(one)
	l.finishes(two)
	_, l.runs = l.worked()
	l.round()
	l.working(three)
	require.Len(t, l.daemon.fresh(three.SideBot), 1, "its turn was given once")
	l.tells()
	woken := l.woken()
	assert.Contains(t, woken.content, "one")
	assert.Contains(t, woken.content, "two")
	l.end(t, "scout", woken.id, "read them")
	l.tells()
	l.quiet()
}

// A lead stopped stops its workers, which wait, and they go on as it is
// started.
func TestStory_AStoppedLeadsWorkersWait(t *testing.T) {
	l := laid(t)
	one := l.start("one")
	l.end(t, "scout", l.turn.id, "started it")

	_, err := l.local.Stop(t.Context(), "scout", place.StopNow)
	require.NoError(t, err)
	l.round()
	state, why := l.stands(one)
	assert.Equal(t, worker.StateWaiting, state)
	assert.Equal(t, worker.WhyLeadStopped, why)
	side, err := l.local.Describe(t.Context(), one.SideBot)
	require.NoError(t, err)
	assert.True(t, side.Stopped || side.Stopping)
	two := l.start("two")
	assert.Empty(t, l.daemon.fresh(two.SideBot))

	_, err = l.local.Start(t.Context(), "scout")
	require.NoError(t, err)
	l.round()
	l.working(one)
}

// The stop switch stops workers and begins no turn of theirs, and once it
// is off again the lead is told once of what ended.
func TestStory_TheStopSwitchHoldsWorkers(t *testing.T) {
	l := laid(t)
	one, two := l.start("one"), l.start("two")
	l.end(t, "scout", l.turn.id, "started them")
	l.finishes(one)
	l.round()

	require.NoError(t, l.hub.Messages.SetStopSwitch(t.Context(), true))
	l.round()
	state, why := l.stands(two)
	assert.Equal(t, worker.StateWaiting, state)
	assert.Equal(t, worker.WhyStopSwitch, why)
	three := l.start("three")
	assert.Empty(t, l.daemon.fresh(three.SideBot))
	l.tells()
	l.quiet()

	require.NoError(t, l.hub.Messages.SetStopSwitch(t.Context(), false))
	woken := l.woken()
	l.end(t, "scout", woken.id, "read it")
	l.tells()
	l.quiet()
	l.round()
	l.working(two)
}

// A worker nobody spoke to for seven days is dismissed, and its lead's
// chat says so.
func TestStory_AnIdleWorkerIsDismissed(t *testing.T) {
	l := laid(t)
	one := l.start("one")
	l.finishes(one)
	l.round()
	week := int64(8 * 24 * time.Hour)
	_, err := l.db.ExecContext(t.Context(), "UPDATE workers SET spoken_at = spoken_at - ?, since = since - ?", week, week)
	require.NoError(t, err)

	l.round()

	state, why := l.stands(one)
	assert.Equal(t, worker.StateDismissed, state)
	assert.Equal(t, worker.WhyIdle, why)
	all, err := l.hub.Messages.Conversation(t.Context(), participant.OwnerID, "scout")
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(all, func(m message.Entry) bool {
		return m.Woke != nil && m.Woke.Idle == "one"
	}), "the chat says so")
}

// The owner stopping the lead's turn at the PC leaves its workers at
// work, stopping every worker of the chat leaves the lead at work, and a
// Stop on a worker leaves its files.
func TestStory_ALeadAndItsWorkersAreStoppedApart(t *testing.T) {
	l := laid(t)
	one, two := l.start("one"), l.start("two")

	_, err := l.runs.Stop(t.Context(), one.ID, worker.WhyByPerson)
	require.NoError(t, err)
	l.round()
	state, _ := l.stands(one)
	assert.Equal(t, worker.StateStopped, state)
	l.working(two)
	side, err := l.local.Describe(t.Context(), one.SideBot)
	require.NoError(t, err, "what it holds stays")
	assert.True(t, side.Stopped || side.Stopping, "its turn ends with its bot")

	require.NoError(t, l.runs.StopAll(t.Context(), "scout", "scout", worker.WhyByPerson))
	state, _ = l.stands(two)
	assert.Equal(t, worker.StateStopped, state)
	inHand, err := l.hub.Messages.GivenTasks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, inHand, "the lead's turn goes on")

	three := l.start("three")
	require.NoError(t, l.hub.Messages.StopWork(t.Context(), l.turn.id))
	l.deliver(t)
	l.round()
	l.working(three)
}

// A chat deleted takes its workers with it: each is dismissed and its Bot
// stopped, and none is started from it again.
func TestStory_DeletingAChatDismissesItsWorkers(t *testing.T) {
	s := begin(t)
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	s.serve(t)
	w := s.started(t, s.hub.Workers, own.ID, "one")

	_, err = s.hub.Messages.DeleteChat(t.Context(), own.ID)
	require.NoError(t, err)

	d, err := s.hub.Workers.Read(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, worker.StateDismissed, d.State)
	assert.True(t, s.suspended(t, w.SideBot))
}

// A worker with a turn in hand is lent the secret picked for it, at the
// gateway that holds its lead's.
func TestStory_AWorkerIsLentTheSecretPickedForIt(t *testing.T) {
	var gateway *control
	s := beginWith(t, func(p *app.HubParts) {
		p.Values = &keyring{values: map[string]secret.Value{}}
		gateway = newControl(t)
		p.EgressDir = gateway.dir
	})
	own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	key, err := s.hub.Secrets.Add(t.Context(), secret.NewSecret{Name: "Key", Value: "v4lue", Sites: []string{"example.com"}})
	require.NoError(t, err)
	require.NoError(t, s.hub.Secrets.Give(t.Context(), key.ID, own.ID))
	require.NoError(t, s.hub.Secrets.SyncGateway(t.Context()))
	w, err := s.hub.Workers.Start(t.Context(), worker.Draft{
		Bot: own.ID, Chat: own.ID, Name: "one", Work: "work", StartedBy: s.asked(t, own.ID),
		Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
		Given:    []worker.Item{{Kind: worker.ItemSecret, ID: key.ID, Name: "Key"}},
	})
	require.NoError(t, err)

	require.Len(t, bound(gateway), 1, "control: the lead's alone")

	require.NoError(t, s.hub.Workers.Round(t.Context()))

	assert.Len(t, bound(gateway), 2, "the lead's and %s's", w.SideBot)
}

// bound answers the workspaces of the gateway that hold a secret.
func bound(gateway *control) []string {
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	var ids []string
	for _, w := range gateway.table.Workspaces {
		if len(w.Bindings) > 0 {
			ids = append(ids, w.ID)
		}
	}
	return ids
}
