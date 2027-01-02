package bottool_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// takeApp takes the branch of the copy app of the worker id.
func takeApp(id string) string { return fmt.Sprintf(`{"id":%q,"copy":"app"}`, id) }

// copied is a worker with the copy app that ended a turn, marked as marks
// say.
func (l *lead) copied(marks message.Marks) worker.Worker {
	l.t.Helper()
	d := leadDraft(byOwner)
	d.Clones = []worker.Clone{{Folder: "src/app", Name: "app", Branch: "main"}}
	return l.ended(d, "done", marks)
}

func TestWorkers_StartWithACopyNamedAfterEachRepository(t *testing.T) {
	l := newLead(t)

	answer := l.call("start_worker", `{"name":"a","work":"w","copies":[`+
		`{"folder":"src/app","branch":"main"},{"folder":"lib/app","branch":"dev"},`+
		`{"folder":"memory","branch":"main"},{"folder":"문서","branch":"main"},`+
		`{"folder":"/workspace/repo","branch":"main"}]}`)

	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, `{"name":"app","folder":"src/app","at":"/workspace/app"}`)
	assert.Contains(t, answer.Text, `{"name":"app-2","folder":"lib/app","at":"/workspace/app-2"}`)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.ElementsMatch(t, []worker.Clone{
		{Folder: "src/app", Name: "app", Branch: "main"},
		{Folder: "lib/app", Name: "app-2", Branch: "dev"},
		{Folder: "memory", Name: "copy-memory", Branch: "main"},
		{Folder: "문서", Name: "copy", Branch: "main"},
		{Folder: "repo", Name: "copy-repo", Branch: "main"},
	}, l.detail(all[0]).Clones)
	assert.Contains(t, l.call("read_worker", byID(all[0].ID)).Text, `"name":"app-2","folder":"lib/app","branch":"dev"`)
}

func TestWorkers_StartNoneWhereACopyNamesNoRepository(t *testing.T) {
	l := newLead(t)

	answer := l.call("start_worker", `{"name":"a","work":"w","copies":[{"folder":"app"}]}`)

	assert.True(t, answer.Failed)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestWorkers_TakeABranchUnderTheWorkersNameAndFilesIntoAFolderEachTime(t *testing.T) {
	l := newLead(t)
	w := l.copied(0)
	named := "one-" + w.ID[2:10]

	branch := l.call("take_from_worker", takeApp(w.ID))
	files := fmt.Sprintf(`{"id":%q,"copy":"app","files":["out.txt"]}`, w.ID)
	first := l.call("take_from_worker", files)
	second := l.call("take_from_worker", files)

	require.False(t, branch.Failed, branch.Text)
	require.False(t, first.Failed, first.Text)
	require.False(t, second.Failed, second.Text)
	require.Len(t, l.pc.picks, 3)
	assert.Equal(t, worker.Pick{Clone: "app", As: named}, l.pc.picks[0])
	assert.JSONEq(t, fmt.Sprintf(
		`{"branch":"worker/%s","commit":"taken-commit","base":"base-commit","in":"/workspace/src/app"}`, named), branch.Text)
	assert.Equal(t, []string{"out.txt"}, l.pc.picks[1].Files)
	assert.Regexp(t, "^"+named+"-[0-9a-f]{8}$", l.pc.picks[1].As)
	assert.NotEqual(t, l.pc.picks[1].As, l.pc.picks[2].As)
	assert.Contains(t, first.Text, "/workspace/from-workers/"+l.pc.picks[1].As)
}

func TestWorkers_TakeNothingOfACopyTheWorkerWasNotGiven(t *testing.T) {
	l := newLead(t)
	w := l.copied(0)

	answer := l.call("take_from_worker", fmt.Sprintf(`{"id":%q,"copy":"other"}`, w.ID))

	assert.True(t, answer.Failed)
	assert.Empty(t, l.pc.picks)
}

func TestWorkers_TakeNothingWhileATurnIsInHandOrToCome(t *testing.T) {
	for name, give := range map[string]bool{"to come": false, "in hand": true} {
		t.Run(name, func(t *testing.T) {
			l := newLead(t)
			d := leadDraft(byOwner)
			d.Clones = []worker.Clone{{Folder: "app", Name: "app", Branch: "main"}}
			w := l.start(d)
			if give {
				l.begin(w)
			}

			answer := l.call("take_from_worker", takeApp(w.ID))

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, "still working")
			assert.Empty(t, l.pc.picks)
		})
	}
}

func TestWorkers_MarkTheTurnBeforeAMarkedWorkersBranchIsBrought(t *testing.T) {
	l := newLead(t)
	w := l.copied(message.MarkOutside)
	var when message.Marks
	l.pc.taking = func() { when = l.marked() }

	answer := l.call("take_from_worker", takeApp(w.ID))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, message.MarkOutside, when)
}

func TestWorkers_BringNothingWhereTheMarkIsNotKept(t *testing.T) {
	l := newLead(t)
	w := l.copied(message.MarkOutside)
	l.messages.turnFails = assert.AnError

	answer := l.call("take_from_worker", takeApp(w.ID))

	assert.True(t, answer.Failed)
	assert.Empty(t, l.pc.picks)
}

func TestWorkers_BringNothingToAWakeThatNamesAnotherWorker(t *testing.T) {
	l := newLead(t)
	w := l.copied(message.MarkOutside)
	l.messages.woken = true

	answer := l.call("take_from_worker", takeApp(w.ID))

	assert.True(t, answer.Failed)
	assert.Empty(t, l.pc.picks)
}

func TestWorkers_MarkTheTurnWithWhatTheWorkerReadWhileItsBranchWasBrought(t *testing.T) {
	l := newLead(t)
	w := l.copied(0)
	l.pc.taking = func() { require.NoError(t, l.workers.Mark(t.Context(), w.ID, message.MarkOutside)) }

	answer := l.call("take_from_worker", takeApp(w.ID))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, message.MarkOutside, l.marked())
}

func TestWorkers_StartNoneWithMoreCopiesThanAWorkerMayHave(t *testing.T) {
	l := newLead(t)
	one := `{"folder":"app","branch":"main"}`

	answer := l.call("start_worker", `{"name":"a","work":"w","copies":[`+strings.Repeat(one+",", 8)+one+`]}`)

	assert.True(t, answer.Failed)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestWorkers_SayWhatArrivedWhereTheTurnCannotBeMarkedWithWhatCameAfter(t *testing.T) {
	l := newLead(t)
	w := l.copied(0)
	l.pc.taking = func() {
		require.NoError(t, l.workers.Mark(t.Context(), w.ID, message.MarkOutside))
		l.messages.turnFails = assert.AnError
	}

	answer := l.call("take_from_worker", takeApp(w.ID))

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "worker/one-"+w.ID[2:10]+" in /workspace/src/app")
	assert.Contains(t, answer.Text, "read none")
}

func TestWorkers_SayThatTheWorkerCommittedNothingNew(t *testing.T) {
	l := newLead(t)
	w := l.copied(0)
	l.pc.commit = "base-commit"

	answer := l.call("take_from_worker", takeApp(w.ID))

	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, "committed nothing new")
	assert.Contains(t, answer.Text, "with tell_worker, have it move the work into /workspace/app and commit it there")
}

func TestWorkers_TakeNothingFromAWorkerOfAnotherChat(t *testing.T) {
	l := newLead(t)
	d := leadDraft(byOwner)
	d.Chat = "another"
	d.Clones = []worker.Clone{{Folder: "app", Name: "app", Branch: "main"}}
	w := l.ended(d, "done", 0)

	answer := l.call("take_from_worker", takeApp(w.ID))

	assert.True(t, answer.Failed)
	assert.Empty(t, l.pc.picks)
}

func TestWorkers_SayWhichCopyCouldNotBeMade(t *testing.T) {
	l := newLead(t)
	answer := l.call("start_worker", `{"name":"a","work":"w","copies":[{"folder":"gone","branch":"main"}]}`)
	require.False(t, answer.Failed, answer.Text)
	all, err := l.workers.List(t.Context(), "mira", "mira")
	require.NoError(t, err)
	require.Len(t, all, 1)

	require.Error(t, l.workers.Round(t.Context()))

	answer = l.call("read_worker", `{"id":"`+all[0].ID+`"}`)
	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, "copy of gone at main")
}

func TestWorkers_SayWhatMayHaveArrivedWhereATakeOutlastsItsCall(t *testing.T) {
	l := newLead(t)
	w := l.copied(0)
	l.pc.late = true
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	answer := l.service.Call(ctx, call("take_from_worker", takeApp(w.ID)))

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "time for this call ran out")
	assert.Contains(t, answer.Text, "worker/one-"+w.ID[2:10]+" in /workspace/src/app")
}
