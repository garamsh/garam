package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

func read(t *testing.T, service *worker.Service, id string) worker.Detail {
	t.Helper()
	d, err := service.Read(t.Context(), id)
	require.NoError(t, err)
	return d
}

// blockClones holds every clone until the channel it answers is closed.
func (p *pc) blockClones() chan struct{} {
	block := make(chan struct{})
	p.disk.blocked, p.disk.entered = map[string]chan struct{}{"clone": block}, make(chan string, 1)
	return block
}

// rounding does a round apart, as the copies of one take long.
func (p *pc) rounding() chan error {
	done := make(chan error, 1)
	go func() { done <- p.service.Round(context.Background()) }()
	return done
}

func TestStart_AnswersBeforeTheCopiesAndGivesTheTurnAfterThem(t *testing.T) {
	p, service := newService(t)

	w, err := service.Start(t.Context(), cloned("a"))

	require.NoError(t, err)
	assert.Equal(t, worker.StateWaiting, w.State)
	assert.Equal(t, worker.WhyCopying, w.Why)
	assert.Zero(t, p.declared)

	p.round(t)

	d := read(t, service, w.ID)
	assert.Equal(t, worker.StateWorking, d.State)
	assert.Equal(t, "base-repo", d.Clones[0].Base)
	assert.Equal(t, worker.TurnGiven, d.Turns[0].State)
}

func TestRound_GivesNoTurnWhileCopiesAreMade(t *testing.T) {
	p, service := newService(t)
	block := p.blockClones()
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	done := p.rounding()
	<-p.disk.entered

	require.NoError(t, service.Round(t.Context()))

	assert.Equal(t, worker.TurnQueued, read(t, service, w.ID).Turns[0].State)
	assert.Equal(t, worker.WhyCopying, read(t, service, w.ID).Why)
	assert.Empty(t, p.disk.removed)
	close(block)
	require.NoError(t, <-done)
	assert.Equal(t, worker.TurnGiven, read(t, service, w.ID).Turns[0].State)
}

func TestRound_EndsAWorkerWhoseCopyCannotBeMadeAsFailed(t *testing.T) {
	p, service := newService(t)
	p.disk.failClone = "two"
	d := draft("scout", "a")
	d.Clones = []worker.Clone{{Folder: "one", Name: "one", Branch: "main"}, {Folder: "src/two", Name: "two", Branch: "next"}}
	w, err := service.Start(t.Context(), d)
	require.NoError(t, err)
	_, err = service.Tell(t.Context(), w.ID, "and the docs")
	require.NoError(t, err)

	require.Error(t, service.Round(t.Context()))
	p.round(t)

	got := read(t, service, w.ID)
	assert.Equal(t, worker.StateFailed, got.State)
	assert.Contains(t, string(got.Why), "src/two at next")
	assert.Contains(t, string(got.Why), "no such branch")
	assert.Equal(t, got.Why, got.Turns[0].Failed)
	assert.Equal(t, worker.TurnDropped, got.Turns[1].State)
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.Empty(t, p.messages)
	untold, err := p.repository.Untold(t.Context())
	require.NoError(t, err)
	require.Len(t, untold, 1)
	assert.Equal(t, got.Turns[0].ID, untold[0].ID)
}

func TestRound_FailsAWorkerWhoseBotCannotBeMade(t *testing.T) {
	p, service := newService(t)
	p.failDeclare = true
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)

	require.Error(t, service.Round(t.Context()))

	assert.Equal(t, worker.StateFailed, read(t, service, w.ID).State)
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
}

func TestRound_FailsAWorkerWhoseCopiesAnEarlierProcessLeft(t *testing.T) {
	p, service := newService(t)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	p.restart()

	p.round(t)

	got := read(t, p.service, w.ID)
	assert.Equal(t, worker.StateFailed, got.State)
	assert.Contains(t, string(got.Why), "not finished")
	assert.Zero(t, p.declared)

	// Told more, it still has no copies to work in.
	_, err = p.service.Tell(t.Context(), w.ID, "go on")
	require.NoError(t, err)
	p.round(t)

	got = read(t, p.service, w.ID)
	assert.Equal(t, worker.StateFailed, got.State)
	assert.Equal(t, worker.TurnEnded, got.Turns[1].State)
	assert.Empty(t, p.messages)

	_, err = p.service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	assert.Contains(t, p.disk.removed, w.SideBot)
	assert.Nil(t, read(t, p.service, w.ID).Kept)
	owed, err := p.repository.Uncopied(t.Context())
	require.NoError(t, err)
	assert.Empty(t, owed)
}

func TestStop_LeavesTheCopiesToBeMade(t *testing.T) {
	p, service := newService(t)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	_, err = service.Stop(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	p.round(t)
	_, err = service.Tell(t.Context(), w.ID, "go on")
	require.NoError(t, err)
	p.round(t)

	got := read(t, service, w.ID)
	assert.Equal(t, worker.StateWorking, got.State)
	assert.Equal(t, "base-repo", got.Clones[0].Base)
}

func TestDismiss_EndsTheCopyingAndRemovesTheFolder(t *testing.T) {
	p, service := newService(t)
	p.disk.untilEnded = true
	p.disk.entered = make(chan string, 1)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	done := p.rounding()
	<-p.disk.entered

	call, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err = service.Dismiss(call, w.ID, worker.WhyByLead)

	require.NoError(t, err)
	require.NoError(t, <-done)
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	got := read(t, service, w.ID)
	assert.Nil(t, got.Kept)
	assert.Empty(t, got.Turns[0].Failed)
}

func TestTake_BringsNothingFromAWorkerThatGotNoCopies(t *testing.T) {
	p, service := newService(t)
	p.disk.failClone = "repo"
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	require.Error(t, service.Round(t.Context()))

	_, err = service.Take(t.Context(), w.ID, worker.Pick{Clone: "repo", As: "a"})

	assert.ErrorIs(t, err, worker.ErrState)
}

// What a program said may name what is on this PC: it goes to the log
// and not to the lead.
func TestRound_KeepsNoProgramsWords(t *testing.T) {
	p, service := newService(t)
	p.failDeclare = true
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)

	err = service.Round(t.Context())

	assert.ErrorContains(t, err, "the daemon is off")
	got := read(t, service, w.ID)
	assert.Equal(t, worker.StateFailed, got.State)
	assert.NotContains(t, string(got.Why), "the daemon is off")
	assert.Contains(t, string(got.Why), "dismiss it and start another")
}

func TestRound_RemovesAgainWhatCouldNotBeRemoved(t *testing.T) {
	p, service := newService(t)
	p.disk.failClone, p.disk.failDelete = "repo", errors.New("busy")
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	require.Error(t, service.Round(t.Context()))
	p.disk.failDelete = nil

	// Not at once, and later for good.
	p.round(t)
	assert.Empty(t, p.disk.removed)
	p.later(t, time.Hour)
	p.later(t, 24*time.Hour)

	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
}

func TestRound_RemovesWhatAnEarlierProcessLeftHalfCopied(t *testing.T) {
	p, service := newService(t)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	p.restart()

	p.round(t)

	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
}

func TestStop_KeepsWhyACopyFailed(t *testing.T) {
	p, service := newService(t)
	p.disk.failClone = "repo"
	block := p.blockClones()
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	done := p.rounding()
	<-p.disk.entered
	_, err = service.Stop(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	close(block)
	require.Error(t, <-done)

	_, err = service.Tell(t.Context(), w.ID, "go on")
	require.NoError(t, err)
	p.round(t)

	assert.Contains(t, string(read(t, service, w.ID).Why), "no such branch")
}

func TestTell_ShowsAStoppedWorkerStillBeingCopiedIntoAsSuch(t *testing.T) {
	_, service := newService(t)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	_, err = service.Stop(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	told, err := service.Tell(t.Context(), w.ID, "go on")

	require.NoError(t, err)
	assert.Equal(t, worker.WhyCopying, told.Why)
}

func TestTake_DoesNotWaitForCopies(t *testing.T) {
	p, service := newService(t)
	block := p.blockClones()
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	done := p.rounding()
	<-p.disk.entered
	_, err = service.Stop(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	call, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	_, err = service.Take(call, w.ID, worker.Pick{Clone: "repo", As: "a"})

	assert.ErrorIs(t, err, worker.ErrState)
	close(block)
	require.NoError(t, <-done)
}

func TestBotGone_EndsTheCopyingAndRemovesTheFolder(t *testing.T) {
	p, service := newService(t)
	p.disk.untilEnded = true
	p.disk.entered = make(chan string, 1)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	done := p.rounding()
	<-p.disk.entered
	p.deleted = map[string]bool{"scout": true}

	require.NoError(t, service.BotGone(t.Context(), "scout"))

	require.NoError(t, <-done)
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	owed, err := p.repository.Uncopied(t.Context())
	require.NoError(t, err)
	assert.Empty(t, owed)
}

func TestRound_BeginsNoCopyForAHeldBot(t *testing.T) {
	p, service := newService(t)
	w, err := service.Start(t.Context(), cloned("a"))
	require.NoError(t, err)
	release := service.HoldBots([]string{"scout"})

	p.round(t)

	assert.Zero(t, p.declared)
	release()
	p.round(t)
	assert.Equal(t, "base-repo", read(t, service, w.ID).Clones[0].Base)
}

func TestRun_CopiesForTwoWorkersAtOnce(t *testing.T) {
	p, service := newService(t)
	block := p.blockClones()
	p.disk.entered = make(chan string, 3)
	var ids []string
	for _, name := range []string{"a", "b", "c"} {
		w, err := service.Start(t.Context(), cloned(name))
		require.NoError(t, err)
		ids = append(ids, w.ID)
	}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		service.Run(ctx, func(err error) { t.Error(err) })
	}()
	defer func() {
		cancel()
		<-ended
	}()

	<-p.disk.entered
	<-p.disk.entered
	select {
	case <-p.disk.entered:
		t.Fatal("a third copy began while two were being made")
	case <-time.After(300 * time.Millisecond):
	}
	close(block)

	<-p.disk.entered
	for _, id := range ids {
		assert.Eventually(t, func() bool {
			owed, err := p.repository.Uncopied(t.Context())
			return err == nil && len(owed) == 0 && read(t, service, id).Clones[0].Base != ""
		}, 5*time.Second, 10*time.Millisecond)
	}
}
