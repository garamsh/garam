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

// saved is a folder that may be deleted.
var saved = worker.Unsaved{Proved: true, Checked: "seen"}

// withFiles is one with files outside its clones.
var withFiles = worker.Unsaved{Proved: true, Checked: "seen", Files: []string{"notes.txt"}}

// unsaved is one with work that is nowhere else.
var unsaved = worker.Unsaved{Checked: "seen", Bytes: 5, Clones: []worker.UnsavedClone{{Path: "repo", Reasons: []string{"a stash"}}}}

// dismissed dismisses a worker that ran, its check answering u and err.
func dismissed(t *testing.T, u worker.Unsaved, err error) (*pc, *worker.Service, worker.Worker) {
	t.Helper()
	p, service, w := working(t)
	p.disk.answer, p.disk.failed = u, err
	_, e := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, e)
	return p, service, w
}

func (p *pc) later(t *testing.T, d time.Duration) {
	t.Helper()
	p.now = p.now.Add(d)
	p.round(t)
}

func TestRound_LeavesAWorkerSpokenToWhileAnotherIsSettled(t *testing.T) {
	p, service := newService(t)
	a, b := finished(t, p, "a"), finished(t, p, "b")
	p.disk.answer = unsaved
	p.disk.onCheck = func(side string) {
		if side == a.SideBot {
			_, err := service.Tell(t.Context(), b.ID, "one thing more")
			require.NoError(t, err)
		}
	}
	// A clone has its folder looked at.
	require.NoError(t, p.repository.KeepClone(t.Context(), a.ID, worker.Clone{Name: "repo"}))

	p.now = p.now.Add(week)
	require.NoError(t, service.Round(t.Context()))

	require.Equal(t, worker.StateDismissed, p.state(t, a))
	assert.Equal(t, worker.StateWaiting, p.state(t, b))
	assert.Equal(t, worker.TurnQueued, p.turn(t, b).State)
	assert.Equal(t, []string{"a"}, p.disk.lines)
}

func TestRound_ReadsWhatEndedWhileTheAppWasOffBeforeCountingItIdle(t *testing.T) {
	p, _ := newService(t)
	w := p.start(t, "scout", "a")
	p.round(t)
	m := p.messages[p.turn(t, w).ID]
	m.done, m.result = true, "all green"

	p.restart()
	p.later(t, week+time.Hour)

	assert.Equal(t, worker.StateDone, p.state(t, w))
	turn := p.turn(t, w)
	assert.Equal(t, "all green", turn.Result, "how it ended is told, not that it ran too long")
	assert.Empty(t, turn.Failed)

	p.later(t, week)
	assert.Equal(t, worker.StateDismissed, p.state(t, w), "a week from when it ended")
}

func TestRound_EndsATurnPastSixHoursThoughItCannotBeRead(t *testing.T) {
	p, service := newService(t)
	w := p.start(t, "scout", "a")
	p.round(t)
	p.noRead = true
	p.now = p.now.Add(worker.MaxTurn)

	require.NoError(t, service.Round(t.Context()))

	assert.Equal(t, worker.WhyTooLong, p.turn(t, w).Failed)
}

func TestRound_CountsNoWorkerIdleWhileItIsHeldOrHasATurnToRun(t *testing.T) {
	for name, held := range map[string]worker.Why{"the stop switch": worker.WhyStopSwitch, "the lead stopped": worker.WhyLeadStopped} {
		t.Run(name, func(t *testing.T) {
			p, _ := newService(t)
			w := finished(t, p, "a")
			p.held["scout"] = held
			p.later(t, time.Hour)
			p.later(t, 2*week)
			require.Equal(t, worker.StateDone, p.state(t, w))

			p.held["scout"] = ""
			p.later(t, week-time.Minute)
			require.Equal(t, worker.StateDone, p.state(t, w), "a week from when it was let go")
			p.later(t, time.Minute)
			assert.Equal(t, worker.StateDismissed, p.state(t, w))
		})
	}
	t.Run("a turn to run", func(t *testing.T) {
		p, _ := newService(t)
		p.held["scout"] = worker.WhyUsageLimit
		w := p.start(t, "scout", "a")

		p.later(t, 2*week)

		assert.Equal(t, worker.StateWaiting, p.state(t, w))
	})
}

func TestRound_CountsNoWorkerAtWorkIdle(t *testing.T) {
	p, _ := newService(t)
	p.held["scout"] = worker.WhyUsageLimit
	w := p.start(t, "scout", "a")
	p.round(t)
	// Given a week after it was spoken to.
	p.held["scout"] = ""

	p.later(t, week)

	assert.Equal(t, worker.StateWorking, p.state(t, w))
}

func TestRound_TellsTheChatAgainUntilItIsTold(t *testing.T) {
	p, service := newService(t)
	finished(t, p, "a")
	p.disk.failTell = errors.New("the chat cannot be written")
	p.now = p.now.Add(week)
	require.Error(t, service.Round(t.Context()))

	p.disk.failTell = nil
	p.restart()
	p.round(t)
	p.round(t)

	assert.Equal(t, []string{"a"}, p.disk.lines)
}

func TestRun_LooksAtFoldersApartFromTheTurns(t *testing.T) {
	p, service, a := working(t)
	p.disk.answer = saved
	p.disk.failRemove = errors.New("the app ended")
	_, err := service.Dismiss(t.Context(), a.ID, worker.WhyByLead)
	require.NoError(t, err)
	b := p.start(t, "scout", "b")
	p.round(t)
	p.restart()
	block := make(chan struct{})
	p.disk.blocked, p.disk.entered = map[string]chan struct{}{"check": block}, make(chan string, 1)
	p.stops = make(chan string, 1)

	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		p.service.Run(ctx, func(error) {})
	}()
	defer func() {
		cancel()
		close(block)
		<-ran
	}()
	<-p.disk.entered
	p.switched.Store(true)

	select {
	case side := <-p.stops:
		assert.Equal(t, b.SideBot, side)
	case <-time.After(10 * time.Second):
		t.Fatal("the stop switch stopped nothing while a folder was looked at")
	}
}

func TestDismiss_CountsAWeekFromWhenFilesWereFirstFound(t *testing.T) {
	p, _, _ := dismissed(t, withFiles, errors.New("the daemon is off"))
	p.disk.failed = nil

	p.later(t, 2*week)
	require.Empty(t, p.disk.removed, "the first check that finds them deletes nothing")

	p.later(t, week-time.Minute)
	require.Empty(t, p.disk.removed)
	p.later(t, time.Minute)
	assert.Len(t, p.disk.removed, 1)
}

func TestDismiss_FilesThereAreMoreOfStayAWeek(t *testing.T) {
	p, service, w := dismissed(t, worker.Unsaved{Proved: true, Checked: "seen", More: true}, nil)
	require.True(t, kept(t, service, w.ID))
	require.Empty(t, p.disk.removed)

	p.later(t, week)
	assert.Len(t, p.disk.removed, 1)
}

func TestDismiss_AnAnswerThatCannotBeNamedProvesNothing(t *testing.T) {
	p, service, w := dismissed(t, worker.Unsaved{Proved: true}, nil)

	p.later(t, 2*week)

	assert.Empty(t, p.disk.removed)
	assert.True(t, kept(t, service, w.ID))
}

func TestDismiss_SizeIsUnreadUntilACheckAnswers(t *testing.T) {
	p, service, w := dismissed(t, unsaved, errors.New("the daemon is off"))
	d, err := service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	require.True(t, d.Unread)

	p.disk.failed = nil
	p.later(t, time.Hour)

	d, err = service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	assert.False(t, d.Unread)
	assert.Equal(t, int64(5), *d.Kept)
}

func TestDismiss_LooksAgainAtAKeptFolderOnceADay(t *testing.T) {
	p, _, _ := dismissed(t, unsaved, nil)
	p.disk.did = nil

	p.later(t, 24*time.Hour-time.Minute)
	require.Empty(t, p.disk.did)
	p.later(t, time.Minute)
	assert.Equal(t, []string{"check"}, p.disk.did)
}

func TestDismiss_TriesAStopThatFailedSoonAgain(t *testing.T) {
	p, service, w := working(t)
	p.disk.answer = saved
	p.disk.failRemove = errors.New("the app ended")
	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	p.disk.failRemove = nil
	p.noEnd = true
	p.now = p.now.Add(time.Hour)
	require.Error(t, service.Round(t.Context()))

	p.noEnd = false
	p.later(t, time.Minute)

	assert.Len(t, p.disk.removed, 1)
}

func TestDismiss_LeavesNothingWhereTheSideBotIsGone(t *testing.T) {
	_, service, w := dismissed(t, worker.Unsaved{}, worker.ErrGone)

	assert.False(t, kept(t, service, w.ID))
}

func TestDismiss_EndsEveryTurnBeforeItLooks(t *testing.T) {
	p, service := newService(t)
	w := finished(t, p, "a")
	first := p.turn(t, w).ID
	p.ended = nil

	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)

	assert.Contains(t, p.ended, first)
}

func TestDismiss_DeletesAFolderThatARemovalAlreadyTook(t *testing.T) {
	p, service, w := working(t)
	p.disk.answer = saved
	p.disk.failRemove = errors.New("the answer was lost")
	_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	p.disk.failed = worker.ErrNoFolder

	p.later(t, time.Hour)

	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.False(t, kept(t, service, w.ID))
}

func TestDismiss_AFolderNotFoundIsNoLeaveToDelete(t *testing.T) {
	t.Run("no removal was asked for", func(t *testing.T) {
		p, service, w := dismissed(t, unsaved, worker.ErrNoFolder)
		p.later(t, 2*week)
		assert.Empty(t, p.disk.removed)
		assert.True(t, kept(t, service, w.ID))
	})
	t.Run("the folder was found since one was", func(t *testing.T) {
		p, service, w := working(t)
		p.disk.answer = saved
		p.disk.failRemove = errors.New("the folder changed")
		_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
		require.NoError(t, err)
		p.disk.answer = unsaved
		p.later(t, time.Hour)
		p.disk.failed = worker.ErrNoFolder

		p.later(t, 24*time.Hour)

		assert.Empty(t, p.disk.removed)
		assert.True(t, kept(t, service, w.ID))
	})
}

func TestDeleteFiles_RemovesOnlyWhatTheOwnerSaw(t *testing.T) {
	p, service, w := dismissed(t, unsaved, nil)
	require.ErrorIs(t, service.DeleteFiles(t.Context(), w.ID, ""), worker.ErrState)

	p.disk.failRemove = errors.New("the folder changed")
	require.Error(t, service.DeleteFiles(t.Context(), w.ID, "earlier"))
	assert.Equal(t, "earlier", p.disk.checked)
	assert.Empty(t, p.disk.removed)
	assert.True(t, kept(t, service, w.ID), "a deletion that failed is none")

	p.disk.failRemove, p.disk.did = nil, nil
	p.onEnd = func() { p.disk.did = append(p.disk.did, "stop") }
	require.NoError(t, service.DeleteFiles(t.Context(), w.ID, "seen"))
	assert.Equal(t, []string{"stop", "remove"}, p.disk.did)
	assert.False(t, kept(t, service, w.ID))
}

func TestDeleteFiles_DeletesNothingWhileTheBotCannotBeStopped(t *testing.T) {
	p, service, w := dismissed(t, unsaved, nil)
	p.noEnd = true

	require.Error(t, service.DeleteFiles(t.Context(), w.ID, "seen"))
	require.Error(t, service.DeleteUnread(t.Context(), w.ID))

	assert.Empty(t, p.disk.removed)
}

func TestDeleteFiles_WaitsForNoOtherWorkersSecrets(t *testing.T) {
	p, service, w := dismissed(t, unsaved, nil)
	p.noFollow = true

	require.NoError(t, service.DeleteFiles(t.Context(), w.ID, "seen"))

	assert.Len(t, p.disk.removed, 1)
}

func TestDeleteUnread_IsForAFolderThatCannotBeRead(t *testing.T) {
	p, service, w := dismissed(t, unsaved, nil)
	require.ErrorIs(t, service.DeleteUnread(t.Context(), w.ID), worker.ErrState)
	require.Empty(t, p.disk.removed)

	p.disk.failed = errors.New("the folder cannot be read")
	require.NoError(t, service.DeleteUnread(t.Context(), w.ID))

	assert.Equal(t, []string{w.SideBot}, p.disk.removed)
	assert.False(t, kept(t, service, w.ID))
}

func TestLeft_IsOfADismissedWorkerAlone(t *testing.T) {
	_, service, w := working(t)

	_, err := service.Left(t.Context(), w.ID)

	assert.ErrorIs(t, err, worker.ErrState)
}

func TestFolders_EveryCallHasADeadline(t *testing.T) {
	p, service, w := working(t)
	_, err := service.Take(t.Context(), w.ID, worker.Pick{Clone: "repo"})
	require.NoError(t, err)
	p.disk.answer = unsaved
	_, err = service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
	require.NoError(t, err)
	_, err = service.Left(t.Context(), w.ID)
	require.NoError(t, err)
	require.NoError(t, service.DeleteFiles(t.Context(), w.ID, "seen"))

	assert.Empty(t, p.disk.unbounded)
}

func TestFolders_OneUseOfAWorkersFolderAtATime(t *testing.T) {
	// held starts do and answers once the call named is held.
	held := func(t *testing.T, p *pc, name string, do func()) {
		t.Helper()
		block, done := make(chan struct{}), make(chan struct{})
		p.disk.blocked, p.disk.entered = map[string]chan struct{}{name: block}, make(chan string, 1)
		go func() {
			defer close(done)
			do()
		}()
		<-p.disk.entered
		t.Cleanup(func() {
			close(block)
			<-done
		})
	}
	short := func(t *testing.T) context.Context {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	waits := func(t *testing.T, service *worker.Service, id string) {
		t.Helper()
		_, err := service.Take(short(t), id, worker.Pick{Clone: "repo"})
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	}
	t.Run("a check", func(t *testing.T) {
		p, service, w := working(t)
		other := p.start(t, "scout", "b")
		held(t, p, "check", func() { _, _ = service.Dismiss(context.Background(), w.ID, worker.WhyByLead) })

		waits(t, service, w.ID)
		assert.ErrorIs(t, service.DeleteFiles(short(t), w.ID, "seen"), context.DeadlineExceeded)
		_, err := service.Take(short(t), other.ID, worker.Pick{})
		assert.NoError(t, err, "another worker's folder is free")
	})
	t.Run("a deletion", func(t *testing.T) {
		p, service, w := dismissed(t, unsaved, nil)
		held(t, p, "remove", func() { _ = service.DeleteFiles(context.Background(), w.ID, "seen") })

		waits(t, service, w.ID)
	})
	t.Run("a taking", func(t *testing.T) {
		p, service, w := dismissed(t, unsaved, nil)
		held(t, p, "take", func() { _, _ = service.Take(context.Background(), w.ID, worker.Pick{}) })

		assert.ErrorIs(t, service.DeleteFiles(short(t), w.ID, "seen"), context.DeadlineExceeded)
	})
}

// cloned is a draft with a clone to make.
func cloned(name string) worker.Draft {
	d := draft("scout", name)
	d.Clones = []worker.Clone{{Folder: "repo", Name: "repo", Branch: "main"}}
	return d
}

func TestRound_RemovesWhatAStartThatNeverEndedMade(t *testing.T) {
	p, _ := newService(t)
	require.NoError(t, p.repository.Making(t.Context(), "worker-left"))

	p.round(t)
	p.round(t)

	assert.Equal(t, []string{"worker-left"}, p.disk.removed)
}

func TestStart_IsNotSweptAwayWhileItClones(t *testing.T) {
	p, service := newService(t)
	block := make(chan struct{})
	p.disk.blocked, p.disk.entered = map[string]chan struct{}{"clone": block}, make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		_, err := service.Start(context.Background(), cloned("a"))
		done <- err
	}()
	<-p.disk.entered

	require.NoError(t, service.Round(t.Context()))
	close(block)

	require.NoError(t, <-done)
	assert.Empty(t, p.disk.removed)
	left, err := p.repository.Unmade(t.Context())
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestStart_LeavesNothingWhereItFails(t *testing.T) {
	for name, fail := range map[string]func(*testing.T, *pc){
		"its bot is not made": func(_ *testing.T, p *pc) { p.failDeclare = true },
		"it is not kept": func(t *testing.T, p *pc) {
			p.disk.onClone = func() {
				require.NoError(t, p.repository.Create(t.Context(),
					worker.Worker{
						ID: "w-first", Bot: "scout", Chat: "scout", SideBot: "worker-first", Name: "a", Work: "w",
						StartedBy: "task", Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
					},
					worker.Turn{ID: "turn-first", Worker: "w-first", Words: "w"}))
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, service := newService(t)
			fail(t, p)

			_, err := service.Start(t.Context(), cloned("a"))

			require.Error(t, err)
			assert.Len(t, p.disk.removed, 1)
			left, err := p.repository.Unmade(t.Context())
			require.NoError(t, err)
			assert.Empty(t, left)
		})
	}
}

func TestStart_MakesNothingForABotAtItsLimit(t *testing.T) {
	p, service := newService(t)
	for i := range worker.MaxHeld {
		p.start(t, "scout", string(rune('a'+i%26))+string(rune('a'+i/26)))
		p.now = p.now.Add(2 * time.Minute)
	}
	p.declared = 0

	_, err := service.Start(t.Context(), cloned("one-more"))

	require.Error(t, err)
	assert.Zero(t, p.declared)
}
