package scenario_test

import (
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
