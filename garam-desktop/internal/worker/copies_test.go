package worker_test

import (
	"context"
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
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.Nil(t, read(t, p.service, w.ID).Kept)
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
