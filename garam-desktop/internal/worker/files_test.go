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

const week = 7 * 24 * time.Hour

// disk is the side Bots' folders, faked.
type disk struct {
	// answer and failed are what Unsaved answers.
	answer worker.Unsaved
	failed error
	// removed are the side Bots deleted, and did each step in order.
	removed []string
	did     []string
	// checkedRunning says that a folder was looked at while its Bot ran.
	checkedRunning bool
	// heldAtCheck are the turns that still held secrets then.
	heldAtCheck int
	// failClone is the clone that cannot be made, and failRemove has a
	// checked removal fail.
	failClone  string
	failRemove error
	// failDelete has every removal fail.
	failDelete error
	// checked is what the removal was told had been checked.
	checked string
	lines   []string
}

func (p *pc) Clone(_ context.Context, _ worker.Worker, c worker.Clone) (string, error) {
	if c.Name == p.disk.failClone {
		return "", errors.New("no such branch")
	}
	return "base-" + c.Name, nil
}

func (p *pc) Take(context.Context, worker.Worker, worker.Pick) (worker.Taking, error) {
	return worker.Taking{Base: "base", Commit: "taken"}, nil
}

func (p *pc) Unsaved(_ context.Context, w worker.Worker) (worker.Unsaved, error) {
	p.disk.did = append(p.disk.did, "check")
	p.disk.checkedRunning = p.disk.checkedRunning || p.running[w.SideBot]
	p.disk.heldAtCheck += len(p.followed)
	return p.disk.answer, p.disk.failed
}

func (p *pc) Remove(_ context.Context, side string) error {
	if p.disk.failDelete != nil {
		return p.disk.failDelete
	}
	p.disk.removed = append(p.disk.removed, side)
	return nil
}

func (p *pc) RemoveChecked(ctx context.Context, side, checked string) error {
	p.disk.checked = checked
	if p.disk.failRemove != nil {
		return p.disk.failRemove
	}
	p.disk.did = append(p.disk.did, "remove")
	return p.Remove(ctx, side)
}

func (p *pc) Dismissed(_ context.Context, w worker.Worker) error {
	p.disk.lines = append(p.disk.lines, w.Name)
	return nil
}

// working starts a worker with a clone and has its turn given.
func working(t *testing.T) (*pc, *worker.Service, worker.Worker) {
	t.Helper()
	p, service := newService(t)
	d := draft("scout", "a")
	d.Clones = []worker.Clone{{Folder: "repo", Name: "repo", Branch: "main"}}
	w, err := service.Start(t.Context(), d)
	require.NoError(t, err)
	p.begin(t, w)
	return p, service, w
}

func kept(t *testing.T, s *worker.Service, id string) bool {
	t.Helper()
	d, err := s.Read(t.Context(), id)
	require.NoError(t, err)
	return d.Kept != nil
}

func TestDismiss_CutsThenStopsThenChecksThenRemoves(t *testing.T) {
	p, service, w := working(t)
	p.disk.answer = worker.Unsaved{Proved: true, Checked: "seen"}
	p.onEnd = func() { p.disk.did = append(p.disk.did, "stop") }

	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	assert.Equal(t, []string{"stop", "stop", "check", "remove"}, p.disk.did)
	assert.Zero(t, p.disk.heldAtCheck, "the worker holds nothing by the time its folder is looked at")
	assert.False(t, p.disk.checkedRunning)
	assert.Equal(t, "seen", p.disk.checked, "only the folder as it was checked is removed")
	assert.False(t, kept(t, service, w.ID))
}

func TestDismiss_KeepsTheFolderUnlessItIsProved(t *testing.T) {
	for name, answer := range map[string]struct {
		u   worker.Unsaved
		err error
	}{
		"nothing said":        {},
		"not proved":          {u: worker.Unsaved{Clones: []worker.UnsavedClone{{Path: "repo", Reasons: []string{"a stash"}}}}},
		"proved with reasons": {u: worker.Unsaved{Proved: true, Clones: []worker.UnsavedClone{{Reasons: []string{"new"}}}}},
		"a clone unreadable":  {u: worker.Unsaved{Proved: true, Clones: []worker.UnsavedClone{{Unreadable: true}}}},
		"partly unread":       {u: worker.Unsaved{Proved: true, Unreadable: true}},
		"an error":            {u: worker.Unsaved{Proved: true}, err: errors.New("the daemon is off")},
		"timed out":           {u: worker.Unsaved{Proved: true}, err: context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			p, service, w := working(t)
			p.disk.answer, p.disk.failed = answer.u, answer.err

			_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
			require.NoError(t, err)
			p.now = p.now.Add(2 * week)
			require.NoError(t, service.Round(t.Context()))

			assert.Empty(t, p.disk.removed, "no time deletes work that is nowhere else")
			assert.True(t, kept(t, service, w.ID))
		})
	}
}

func TestDismiss_NothingIsCheckedOrRemovedWhileTheBotMayRun(t *testing.T) {
	for name, fail := range map[string]func(*pc){
		"its secrets stay":  func(p *pc) { p.noFollow = true },
		"it is not stopped": func(p *pc) { p.noEnd = true },
	} {
		t.Run(name, func(t *testing.T) {
			p, service, w := working(t)
			p.disk.answer = worker.Unsaved{Proved: true}
			p.disk.failRemove = errors.New("the app ended")
			_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
			require.NoError(t, err)
			p.disk.failRemove, p.disk.did = nil, nil
			fail(p)

			p.now = p.now.Add(time.Hour)
			require.Error(t, service.Round(t.Context()))

			assert.Empty(t, p.disk.did)
			assert.True(t, kept(t, service, w.ID))
			p.noFollow, p.noEnd = false, false
			p.now = p.now.Add(time.Hour)
			require.NoError(t, service.Round(t.Context()))
			assert.Len(t, p.disk.removed, 1, "a later round settles it from the start")
		})
	}
}

func TestDismiss_AFolderAnEarlierProcessLeftIsCheckedAnew(t *testing.T) {
	p, service, w := working(t)
	p.disk.answer = worker.Unsaved{Proved: true}
	p.disk.failRemove = errors.New("the app ended")
	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	require.True(t, kept(t, service, w.ID))

	p.disk.failRemove, p.disk.did = nil, nil
	p.restart()
	require.NoError(t, p.service.Round(t.Context()))

	assert.Equal(t, []string{"check", "remove"}, p.disk.did)
}

func TestDismiss_FilesOutsideClonesStayAWeek(t *testing.T) {
	p, service, w := working(t)
	p.disk.answer = worker.Unsaved{Proved: true, Files: []string{"notes.txt"}}
	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	p.now = p.now.Add(week - time.Minute)
	require.NoError(t, service.Round(t.Context()))
	assert.Empty(t, p.disk.removed)

	p.now = p.now.Add(time.Minute)
	require.NoError(t, service.Round(t.Context()))
	assert.Len(t, p.disk.removed, 1)
}

// waitingWorker starts a worker whose turn is not given.
func waitingWorker(t *testing.T, clones ...worker.Clone) (*pc, *worker.Service, worker.Worker) {
	t.Helper()
	p, service := newService(t)
	p.held["scout"] = worker.WhyStopSwitch
	d := draft("scout", "a")
	d.Clones = clones
	w, err := service.Start(t.Context(), d)
	require.NoError(t, err)
	require.NoError(t, service.Round(t.Context()))
	return p, service, w
}

func TestDismiss_RemovesAWorkerThatNeverRanWithoutAsking(t *testing.T) {
	p, service, w := waitingWorker(t)
	p.disk.failed = errors.New("there is no folder to ask about")

	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	assert.Empty(t, p.disk.did)
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.False(t, kept(t, service, w.ID))
}

func TestDismiss_AsksAboutAWorkerThatMayHoldSomething(t *testing.T) {
	for name, dismissed := range map[string]func(*testing.T) (*pc, *worker.Service, worker.Worker){
		"a turn of it began": func(t *testing.T) (*pc, *worker.Service, worker.Worker) {
			p, service := newService(t)
			w, err := service.Start(t.Context(), draft("scout", "a"))
			require.NoError(t, err)
			p.begin(t, w)
			return p, service, w
		},
		"a turn of it was taken back": func(t *testing.T) (*pc, *worker.Service, worker.Worker) {
			p, service := newService(t)
			w, err := service.Start(t.Context(), draft("scout", "a"))
			require.NoError(t, err)
			p.begin(t, w)
			p.held["scout"] = worker.WhyStopSwitch
			require.NoError(t, service.Round(t.Context()))
			d, err := service.Read(t.Context(), w.ID)
			require.NoError(t, err)
			require.Equal(t, worker.TurnQueued, d.Turns[0].State)
			return p, service, w
		},
		"a clone was made for it": func(t *testing.T) (*pc, *worker.Service, worker.Worker) {
			return waitingWorker(t, worker.Clone{Folder: "repo", Name: "repo", Branch: "main"})
		},
		"a clone is kept while its bot is stopped": func(t *testing.T) (*pc, *worker.Service, worker.Worker) {
			p, service, w := waitingWorker(t)
			stops := 0
			p.onEnd = func() {
				// The first stop is the dismissal's, the next the one
				// the folder is settled after.
				if stops++; stops == 2 {
					require.NoError(t, p.repository.KeepClone(t.Context(), w.ID, worker.Clone{Name: "late"}))
				}
			}
			return p, service, w
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, service, w := dismissed(t)

			_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
			require.NoError(t, err)

			assert.Contains(t, p.disk.did, "check")
			assert.Empty(t, p.disk.removed)
			assert.True(t, kept(t, service, w.ID))
		})
	}
}

func TestDismiss_AWorkerThatNeverRanStaysUntilItIsDeleted(t *testing.T) {
	p, service, w := waitingWorker(t)
	p.disk.failDelete = errors.New("the daemon is off")

	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	require.True(t, kept(t, service, w.ID))

	p.disk.failDelete = nil
	p.now = p.now.Add(time.Hour)
	require.NoError(t, service.Round(t.Context()))
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.False(t, kept(t, service, w.ID))
}

func TestDeleteFiles_IsWhatDeletesUnsavedWork(t *testing.T) {
	p, service, w := working(t)
	require.ErrorIs(t, service.DeleteFiles(t.Context(), w.ID), worker.ErrState, "not while it is a worker")
	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	_, err = service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.ErrorIs(t, err, worker.ErrState)
	require.Empty(t, p.disk.removed, "a bot's dismissal deletes nothing unproved")

	// The chat being gone takes nothing from the list.
	all, err := service.List(t.Context(), "scout", "scout")
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.NotNil(t, all[0].Kept)

	require.NoError(t, service.DeleteFiles(t.Context(), w.ID))
	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.False(t, kept(t, service, w.ID))
	_, err = service.Take(t.Context(), w.ID, worker.Pick{Clone: "repo"})
	assert.ErrorIs(t, err, worker.ErrState)
}

func TestStart_MakesEveryCloneOrNoWorker(t *testing.T) {
	p, service := newService(t)
	p.disk.failClone = "two"
	d := draft("scout", "a")
	d.Clones = []worker.Clone{{Name: "one"}, {Name: "two"}}

	_, err := service.Start(t.Context(), d)

	require.Error(t, err)
	assert.Len(t, p.disk.removed, 1)
	all, err := service.List(t.Context(), "scout", "scout")
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestTake_KeepsTheCommitTaken(t *testing.T) {
	_, service, w := working(t)

	_, err := service.Take(t.Context(), w.ID, worker.Pick{Clone: "repo", As: "a"})
	require.NoError(t, err)

	d, err := service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, []worker.Clone{{Folder: "repo", Name: "repo", Branch: "main", Base: "base-repo", Taken: "taken"}}, d.Clones)
}

func TestRound_DismissesAWorkerNobodySpokeToForAWeek(t *testing.T) {
	p, service := newService(t)
	p.held["scout"] = worker.WhyStopSwitch
	w, err := service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)

	p.now = p.now.Add(week - time.Minute)
	require.NoError(t, service.Round(t.Context()))
	d, err := service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	require.NotEqual(t, worker.StateDismissed, d.State)

	p.now = p.now.Add(time.Minute)
	require.NoError(t, service.Round(t.Context()))
	d, err = service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, worker.StateDismissed, d.State)
	assert.Equal(t, worker.WhyIdle, d.Why)
	assert.Equal(t, []string{"a"}, p.disk.lines)
}

func TestRound_TellsTheChatThoughTheSecretsAreNotYetTakenBack(t *testing.T) {
	p, service := newService(t)
	p.held["scout"] = worker.WhyStopSwitch
	_, err := service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)
	p.noFollow = true
	p.now = p.now.Add(week)

	require.Error(t, service.Round(t.Context()))

	assert.Equal(t, []string{"a"}, p.disk.lines)
}
