package scenario_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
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
	runs := app.NewWorkerRuns(s.db, local, s.hub.Secrets, s.hub.Messages)
	changed := 0
	acts := app.NewWorkerActs(runs, app.NewMessageService(s.hub.Messages), messagedaemon.New(local), func() { changed++ })
	start := func(bot, name string) worker.Worker {
		t.Helper()
		w, err := runs.Start(t.Context(), worker.Draft{
			Bot: bot, Chat: bot, Name: name, Work: "work", StartedBy: "task",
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
	runs := app.NewWorkerRuns(s.db, local, s.hub.Secrets, s.hub.Messages)
	local.OnDelete(runs.BotLeaving, runs.BotGone)
	return local, runs
}

// started is a worker of the bot's whose first turn is given.
func started(t *testing.T, runs *worker.Service, bot, name string) worker.Worker {
	t.Helper()
	w, err := runs.Start(t.Context(), worker.Draft{
		Bot: bot, Chat: bot, Name: name, Work: "work", StartedBy: "task",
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
	w := started(t, runs, own.ID, "one")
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
	gone, stays := started(t, runs, "scout", "one"), started(t, runs, "mira", "one")
	require.NoError(t, runs.BotLeaving(t.Context(), "scout"))
	require.NoError(t, runs.BotLeaving(t.Context(), "mira"))
	assert.ErrorIs(t, runs.BotGone(t.Context(), "mira"), worker.ErrState)
	// Deleted by a client that tells the workers nothing.
	require.NoError(t, place.New(nil).DeleteNow(t.Context(), "scout"))
	_, err := runs.Read(t.Context(), gone.ID)
	require.NoError(t, err)

	again := app.NewWorkerRuns(s.db, local, s.hub.Secrets, s.hub.Messages)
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
		func(context.Context, string) error { t.Error("told of a bot that stayed"); return nil })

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
	kept := started(t, runs, own.ID, "one")
	require.NoError(t, local.DeclareWorker(t.Context(), "lost", own.ID, "work", ""))
	// One a start is still making is known.
	require.NoError(t, workersqlite.New(s.db).Making(t.Context(), "making"))
	require.NoError(t, local.DeclareWorker(t.Context(), "making", own.ID, "work", ""))
	sides := app.NewUnknownSideService(local, worker.NewReader(workersqlite.New(s.db)).SideBots)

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
