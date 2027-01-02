package personaltask_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/task"
)

type folder struct {
	root  string
	ring  *pagetest.Keyring
	vault *page.Vault
	*personaltask.Store
}

var at = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

func clock() time.Time { return at }

func newFolder(t *testing.T) *folder {
	t.Helper()
	f := &folder{root: t.TempDir(), ring: &pagetest.Keyring{}}
	f.open(t)
	return f
}

// open opens the folder as a start of the app does.
func (f *folder) open(t *testing.T) {
	t.Helper()
	vault, err := page.Open(t.Context(), f.root, f.ring)
	require.NoError(t, err)
	f.vault, f.Store = vault, personaltask.New(vault, clock)
}

// stopAt refuses the writes of the file name from the nth on, as an app
// that ends there writes nothing more.
func (f *folder) stopAt(name string, nth int) {
	seen, stopped := 0, false
	f.vault.Fault = func(_, file string) error {
		if file == name {
			seen++
		}
		stopped = stopped || file == name && seen == nth
		if stopped {
			return errors.New("stopped")
		}
		return nil
	}
}

const (
	listFile = "tasks-moved.blob.cw"
	taskFile = "task.p1.blob.cw"
)

func taskPage(id, body string) personaltask.Page {
	return personaltask.Page{
		ID: id, Title: "write the report", Body: body, Version: 3,
		Task:      task.Task{Status: task.StatusPlanned, Assignee: "bot", RequestedBy: "owner"},
		CreatedAt: at.Add(-time.Hour), ChangedAt: at.Add(-time.Minute),
	}
}

func (f *folder) copy(t *testing.T, pages ...personaltask.Page) personaltask.Copied {
	t.Helper()
	done, err := f.Copy(t.Context(), pages)
	require.NoError(t, err)
	return done
}

func (f *folder) task(t *testing.T, id string) personaltask.Task {
	t.Helper()
	got, err := f.Get(t.Context(), id)
	require.NoError(t, err)
	return got
}

func (f *folder) take(t *testing.T, id string) {
	t.Helper()
	_, err := f.Change(t.Context(), id, 0, func(got *personaltask.Task) error {
		next, err := got.Rules().Apply(task.MoveTake, "bot", "")
		got.Status = next.Status
		return err
	})
	require.NoError(t, err)
}

func TestCopy_MakesATaskOfAPageOnce(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "the words\n\n[](question:q1)\n")
	p.Due = &personaltask.Due{Start: "2027-01-05"}
	p.Record.Notices = map[string]personaltask.Notice{
		"owner": {ID: "n1", Kind: "review"}, "bot": {ID: "n2", Kind: "mentioned"},
	}

	assert.Equal(t, []string{"p1"}, f.copy(t, p).Made)
	got := f.task(t, "p1")
	assert.Equal(t, "write the report", got.Title)
	assert.Equal(t, "the words", got.Text)
	assert.Equal(t, []string{"page/p1"}, got.Links)
	assert.Equal(t, "bot", got.Assignee)
	assert.Equal(t, p.Due, got.Due)
	assert.Equal(t, p.CreatedAt, got.CreatedAt)
	assert.Equal(t, 1, got.Version)
	assert.Equal(t, []string{"owner"}, keys(got.Notices), "a mention stays with its page")
	assert.Len(t, p.Record.Notices, 2, "the page's record is left as it is")

	f.open(t)
	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
	assert.Equal(t, got, f.task(t, "p1"))
}

func keys[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestCopy_LeavesOutAPageThatIsNoTask(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "")
	p.Task = task.Task{}
	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
	_, err := f.Get(t.Context(), "p1")
	require.ErrorIs(t, err, personaltask.ErrUnknown)
}

func TestCopy_LeavesToTheLinkWhatATaskCannotHold(t *testing.T) {
	f := newFolder(t)
	long := taskPage("long", strings.Repeat("가", task.MaxTextRunes+1))
	long.Title = strings.Repeat("나", task.MaxTitleRunes+1)
	file := taskPage("file", "see ![a picture](file:f1)")
	full := taskPage("full", strings.Repeat("가", task.MaxTextRunes))
	f.copy(t, long, file, full)

	assert.Empty(t, f.task(t, "long").Text)
	assert.Equal(t, strings.Repeat("나", task.MaxTitleRunes), f.task(t, "long").Title)
	assert.Empty(t, f.task(t, "file").Text)
	assert.Equal(t, full.Body, f.task(t, "full").Text)
}

func TestCopy_StoppedPartwayIsFinishedByTheNext(t *testing.T) {
	for name, file := range map[string]string{"before the task": taskFile, "before the list": listFile} {
		t.Run(name, func(t *testing.T) {
			f := newFolder(t)
			p := taskPage("p1", "words")
			f.stopAt(file, 1)
			_, err := f.Copy(t.Context(), []personaltask.Page{p})
			require.Error(t, err)

			f.open(t)
			f.copy(t, p)
			assert.Equal(t, "words", f.task(t, "p1").Text)
			assert.Equal(t, 1, f.task(t, "p1").Version)
			require.NoError(t, f.Delete(t.Context(), "p1"))
			assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
		})
	}
}

// A task deleted while the list was still behind it stays deleted.
func TestDelete_ListsThePageFirst(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.stopAt(listFile, 1)
	_, err := f.Copy(t.Context(), []personaltask.Page{p})
	require.Error(t, err)

	f.open(t)
	require.NoError(t, f.Delete(t.Context(), "p1"))
	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
	_, err = f.Get(t.Context(), "p1")
	require.ErrorIs(t, err, personaltask.ErrUnknown)
}

func TestCopy_CopiesAnewWhatOnlyThePageChanged(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)

	p.Body, p.Version = "other words", 4
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Again)
	assert.Equal(t, "other words", f.task(t, "p1").Text)
	assert.Equal(t, 2, f.task(t, "p1").Version)
	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
}

func TestCopy_StoppedWhileCopyingAnewSeesNoChangeOfItsOwn(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	p.Body = "other words"
	f.stopAt(listFile, 1)
	_, err := f.Copy(t.Context(), []personaltask.Page{p})
	require.Error(t, err)

	f.open(t)
	p.Body = "third words"
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Again)
	assert.Equal(t, "third words", f.task(t, "p1").Text)
}

func TestCopy_LeavesTheTaskWhereBothChanged(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	f.take(t, "p1")
	p.Body = "other words"

	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	assert.Equal(t, "words", f.task(t, "p1").Text)
	assert.Equal(t, task.StatusDoing, f.task(t, "p1").Status)

	assert.Empty(t, f.copy(t, p).Diverged, "one change is said once")

	// Written again at the version gone back to once more.
	later := at.Add(time.Hour)
	f.Store = personaltask.New(f.vault, func() time.Time { return later })
	p.Body = "third words"
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	diverged, err := f.Diverged(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[string]time.Time{"p1": later}, diverged)
}

// A task made again under a deleted one's ID stands at the version the
// deleted one was copied at, and is not that copy.
func TestCopy_LeavesATaskMadeAgainUnderADeletedOnesID(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	require.NoError(t, f.Delete(t.Context(), "p1"))
	_, err := f.Create(t.Context(), personaltask.Task{ID: "p1", Title: "another", Assignee: "bot"})
	require.NoError(t, err)

	p.Body = "other words"
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	assert.Equal(t, "another", f.task(t, "p1").Title)
}

func TestCopy_ForgetsADivergenceOnceTheTaskIsCopiedAnew(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	assigned := p.Task
	p.Task = task.Task{}
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)

	p.Task, p.Body = assigned, "other words"
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Again)
	diverged, err := f.Diverged(t.Context())
	require.NoError(t, err)
	assert.Empty(t, diverged)
}

func TestCopy_SaysSoOfAPagePutInTheTrashAndKeepsItsTask(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)

	p.Trashed = true
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	assert.Equal(t, "words", f.task(t, "p1").Text)
	assert.Empty(t, f.copy(t, p).Diverged)

	// Both gone say nothing.
	require.NoError(t, f.Delete(t.Context(), "p1"))
	p.Body = "other words"
	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
}

// fullPage holds every field a page's task has.
func fullPage() personaltask.Page {
	button, read, done := 0, at.Add(2*time.Minute), at.Add(3*time.Minute)
	p := taskPage("p1", "words")
	p.Task = task.Task{Status: task.StatusReview, Assignee: "bot", Accountable: "lead", Next: "owner", RequestedBy: "asker"}
	p.Due = &personaltask.Due{Start: "2027-01-05T09:00:00+09:00", End: "2027-01-06T09:00:00+09:00"}
	p.Origin = "chat/m1"
	p.Record = personaltask.Record{
		Moves: []personaltask.Move{{
			ID: "m1", Move: "ask", By: "bot", At: at, Status: task.StatusReview, To: "owner", Note: "which", Question: "q1",
		}},
		Questions: []personaltask.Question{{
			ID: "q1", By: "bot", At: at,
			Question: personaltask.Asked{Text: "which?", Buttons: []personaltask.Button{
				{Label: "yes", Kind: task.ButtonPrimary, Note: "go on"},
			}},
			Answer: &personaltask.Answer{Button: &button, By: "owner", At: at.Add(time.Minute)},
		}, {
			ID: "q2", By: "bot", At: at,
			Question:    personaltask.Asked{Text: "and this?"},
			WithdrawnAt: &done,
			Answer:      &personaltask.Answer{Words: "no", By: "owner", At: done},
		}},
		Later:   map[string]time.Time{"owner": at.Add(time.Hour)},
		Notices: map[string]personaltask.Notice{"owner": {ID: "n1", Kind: "review", By: "bot", At: at, ReadAt: &read}},
		DoneAt:  &done,
	}
	return p
}

// What is kept on disk is read by every release after this one: neither
// the names a task goes under nor the digest of a page may move.
func TestCopy_KeepsEveryFieldUnderTheNamesItHad(t *testing.T) {
	f := newFolder(t)
	p := fullPage()
	f.copy(t, p)

	got := f.task(t, "p1")
	assert.Equal(t, p.Record, got.Record)
	assert.Equal(t, p.Due, got.Due)
	assert.Equal(t, p.Task, got.Rules())
	data, err := f.vault.Blob("task.p1")
	require.NoError(t, err)
	assert.Equal(t, goldenTask, string(data))
	assert.Equal(t, goldenDigest, got.Source.Digest)
}

// A later release may change what a field holds, which its format says
// before the field is read.
func TestStore_ReadsTheFormatBeforeTheFields(t *testing.T) {
	f := newFolder(t)
	require.NoError(t, f.vault.PutBlob("task.p1", []byte(`{"format":3,"id":"p1","title":["now a list"]}`)))
	_, err := f.Get(t.Context(), "p1")
	require.ErrorIs(t, err, personaltask.ErrNewer)

	require.NoError(t, f.vault.PutBlob("tasks-moved", []byte(`{"format":3,"pages":[]}`)))
	_, err = f.Copy(t.Context(), []personaltask.Page{taskPage("p2", "")})
	require.ErrorIs(t, err, personaltask.ErrNewer)
}

func TestStore_RefusesAWriteOfWordsReadBeforeTheyWereWritten(t *testing.T) {
	f := newFolder(t)
	_, err := f.Create(t.Context(), personaltask.Task{ID: "p1", Title: "one", Assignee: "bot", Status: task.StatusPlanned})
	require.NoError(t, err)
	retitle := func(read int, title string) error {
		_, err := f.Change(t.Context(), "p1", read, func(got *personaltask.Task) error {
			got.Title = title
			return nil
		})
		return err
	}

	// A move since refuses nothing.
	f.take(t, "p1")
	require.NoError(t, retitle(1, "two"))
	require.ErrorIs(t, retitle(1, "three"), task.ErrChanged)
	require.ErrorIs(t, retitle(2, "three"), task.ErrChanged)
	require.NoError(t, retitle(3, "three"))
	assert.Equal(t, "three", f.task(t, "p1").Title)
}

func TestStore_GivesUpOnAHeldLockWhenAsked(t *testing.T) {
	f := newFolder(t)
	release, err := f.vault.Lock(t.Context(), "tasks")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, release()) })

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err = f.Create(ctx, personaltask.Task{ID: "p1", Assignee: "bot"})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// A disk that takes no more leaves what it held.
func TestStore_KeepsTheTaskWhereAWriteFails(t *testing.T) {
	f := newFolder(t)
	_, err := f.Create(t.Context(), personaltask.Task{ID: "p1", Title: "one", Assignee: "bot"})
	require.NoError(t, err)
	f.stopAt(taskFile, 1)

	_, err = f.Change(t.Context(), "p1", 0, func(got *personaltask.Task) error {
		got.Title = "two"
		return nil
	})
	require.Error(t, err)
	f.open(t)
	assert.Equal(t, "one", f.task(t, "p1").Title)
}

func TestCopy_LeavesADeletedTaskDeletedAndSaysSoWhereThePageChanged(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	require.NoError(t, f.Delete(t.Context(), "p1"))
	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))

	p.Task.Assignee = "another"
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	_, err := f.Get(t.Context(), "p1")
	require.ErrorIs(t, err, personaltask.ErrUnknown)
}

func TestCopy_KeepsTheAssigneeAPageNoLongerHas(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	p.Task = task.Task{}

	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	assert.Equal(t, "bot", f.task(t, "p1").Assignee)
}

func TestCopy_PassesOverAReadersOwnMarks(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	p.Record.Later = map[string]time.Time{"owner": at}
	p.Record.Notices = map[string]personaltask.Notice{"owner": {ID: "n", Kind: "done", ReadAt: &at}}
	p.Version++

	assert.Equal(t, personaltask.Copied{}, f.copy(t, p))
}

// A list that does not open lists nothing, which would make every
// deleted task again.
func TestCopy_DoesNothingWithoutTheList(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	require.NoError(t, f.Delete(t.Context(), "p1"))
	require.NoError(t, os.WriteFile(filepath.Join(f.root, listFile), []byte("damaged"), 0o600))

	_, err := f.Copy(t.Context(), []personaltask.Page{p})
	require.Error(t, err)
	_, err = f.Get(t.Context(), "p1")
	require.ErrorIs(t, err, personaltask.ErrUnknown)
}

func TestCopy_LeavesATaskThatDoesNotOpen(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	damaged := []byte("damaged")
	require.NoError(t, os.WriteFile(filepath.Join(f.root, taskFile), damaged, 0o600))
	p.Body = "other words"

	done, err := f.Copy(t.Context(), []personaltask.Page{p, taskPage("p2", "more")})
	require.Error(t, err)
	assert.Equal(t, []string{"p2"}, done.Made)
	kept, err := os.ReadFile(filepath.Join(f.root, taskFile))
	require.NoError(t, err)
	assert.Equal(t, damaged, kept)
	list, unopened, err := f.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "p2", list[0].ID)
	assert.Equal(t, []string{"p1"}, unopened)
}

// Two programs over one folder, each with a Vault of its own, lose no
// write of the other's.
func TestStore_TwoProgramsWriteAtOnce(t *testing.T) {
	first := newFolder(t)
	second := &folder{root: first.root, ring: first.ring}
	second.open(t)
	pages := []personaltask.Page{taskPage("p1", ""), taskPage("p2", ""), taskPage("p3", "")}
	const each = 20

	var made sync.Map
	var wg sync.WaitGroup
	for _, f := range []*folder{first, second} {
		wg.Go(func() {
			done, err := f.Copy(t.Context(), pages)
			assert.NoError(t, err)
			for _, id := range done.Made {
				_, twice := made.LoadOrStore(id, true)
				assert.False(t, twice, "page %s gave a task twice", id)
			}
			for range each {
				_, err := f.Change(t.Context(), "p1", 0, func(got *personaltask.Task) error {
					got.Text += "."
					return nil
				})
				assert.NoError(t, err)
			}
		})
	}
	wg.Wait()

	got := first.task(t, "p1")
	assert.Len(t, got.Text, 2*each)
	assert.Equal(t, 1+2*each, got.Version)
}

func TestStore_KeepsATaskSealedAndUnderItsOwnName(t *testing.T) {
	f := newFolder(t)
	_, err := f.Create(t.Context(), personaltask.Task{ID: "p1", Title: "secret title", Assignee: "bot"})
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(f.root, taskFile))
	require.NoError(t, err)
	assert.False(t, bytes.Contains(data, []byte("secret title")))
	// A record put in another's place does not open as it.
	require.NoError(t, os.WriteFile(filepath.Join(f.root, "task.p2.blob.cw"), data, 0o600))
	_, err = f.Get(t.Context(), "p2")
	require.Error(t, err)

	again, err := f.Create(t.Context(), personaltask.Task{ID: "p1", Title: "another", Assignee: "bot"})
	require.NoError(t, err)
	assert.Equal(t, "secret title", again.Title, "one ID makes one task")
}

func TestStore_RefusesAnIDThatIsNoName(t *testing.T) {
	f := newFolder(t)
	for _, id := range []string{"", "../out", "a/b", "a.b", strings.Repeat("a", 65)} {
		_, err := f.Create(t.Context(), personaltask.Task{ID: id, Assignee: "bot"})
		require.ErrorIs(t, err, personaltask.ErrID, id)
	}
}

func TestStore_WritesOverNoRecordOfALaterRelease(t *testing.T) {
	f := newFolder(t)
	require.NoError(t, f.vault.PutBlob("task.p1", []byte(`{"format":3,"id":"p1"}`)))

	_, err := f.Change(t.Context(), "p1", 0, func(*personaltask.Task) error { return nil })
	require.ErrorIs(t, err, personaltask.ErrNewer)
	_, err = f.Create(t.Context(), personaltask.Task{ID: "p1"})
	require.ErrorIs(t, err, personaltask.ErrNewer)

	require.NoError(t, f.vault.PutBlob("tasks-moved", []byte(`{"format":3}`)))
	_, err = f.Copy(t.Context(), []personaltask.Page{taskPage("p3", "")})
	require.ErrorIs(t, err, personaltask.ErrNewer)
}

func TestStore_TakesNothingWhileTheKeyringIsShut(t *testing.T) {
	f := newFolder(t)
	f.ring.Shut = true
	f.open(t)

	_, err := f.Copy(t.Context(), []personaltask.Page{taskPage("p1", "")})
	require.ErrorIs(t, err, page.ErrLocked)
	_, err = f.Get(t.Context(), "p1")
	require.ErrorIs(t, err, page.ErrLocked)
	_, _, err = f.List(t.Context())
	require.ErrorIs(t, err, page.ErrLocked)
}

// lossy is a disk that keeps less than it was given.
type lossy struct{ *page.Vault }

func (l lossy) PutBlob(name string, data []byte) error {
	return l.Vault.PutBlob(name, data[:len(data)-1])
}

func TestCopy_ListsNoPageWhoseTaskReadsBackOtherwise(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	_, err := personaltask.New(lossy{f.vault}, clock).Copy(t.Context(), []personaltask.Page{p})
	require.Error(t, err)

	_, err = f.vault.Blob("tasks-moved")
	require.ErrorIs(t, err, fs.ErrNotExist)
}

const (
	goldenTask   = `{"format":2,"id":"p1","title":"write the report","text":"words","status":"review","assignee":"bot","accountable":"lead","next":"owner","requestedBy":"asker","due":{"start":"2027-01-05T09:00:00+09:00","end":"2027-01-06T09:00:00+09:00"},"origin":"chat/m1","links":["page/p1"],"moves":[{"id":"m1","move":"ask","by":"bot","at":"2026-12-28T09:00:00Z","status":"review","to":"owner","note":"which","question":"q1"}],"questions":[{"id":"q1","question":{"text":"which?","buttons":[{"label":"yes","kind":"primary","note":"go on"}]},"by":"bot","at":"2026-12-28T09:00:00Z","answer":{"button":0,"by":"owner","at":"2026-12-28T09:01:00Z"}},{"id":"q2","question":{"text":"and this?"},"by":"bot","at":"2026-12-28T09:00:00Z","withdrawnAt":"2026-12-28T09:03:00Z","answer":{"words":"no","by":"owner","at":"2026-12-28T09:03:00Z"}}],"later":{"owner":"2026-12-28T10:00:00Z"},"notices":{"owner":{"id":"n1","kind":"review","by":"bot","at":"2026-12-28T09:00:00Z","readAt":"2026-12-28T09:02:00Z"}},"doneAt":"2026-12-28T09:03:00Z","version":1,"written":1,"createdAt":"2026-12-28T08:00:00Z","changedAt":"2026-12-28T08:59:00Z","source":{"page":3,"digest":"bcd1d180be5b6ee53577528d5746e40b2eb7977e14bb32932c788dc1f5d9aa7f","version":1}}`
	goldenDigest = "bcd1d180be5b6ee53577528d5746e40b2eb7977e14bb32932c788dc1f5d9aa7f"
)

func TestChange_HoldsToTheLimitsOnlyWhatItWrites(t *testing.T) {
	f := newFolder(t)
	long := taskPage("p1", "words")
	long.Title = ""
	f.copy(t, long)
	change := func(edit func(*personaltask.Task)) error {
		_, err := f.Change(t.Context(), "p1", 0, func(got *personaltask.Task) error {
			edit(got)
			return nil
		})
		return err
	}
	readers := make([]string, task.MaxReaders+1)
	for i := range readers {
		readers[i] = string(rune('a' + i))
	}

	require.NoError(t, change(func(got *personaltask.Task) { got.Status = task.StatusDoing }))
	assert.ErrorIs(t, change(func(got *personaltask.Task) { got.Title = "two\nlines" }), task.ErrTitle)
	assert.ErrorIs(t, change(func(got *personaltask.Task) { got.Text = strings.Repeat("x", task.MaxTextRunes+1) }), task.ErrTextLong)
	assert.ErrorIs(t, change(func(got *personaltask.Task) { got.Due = &personaltask.Due{Start: "soon"} }), task.ErrDue)
	assert.ErrorIs(t, change(func(got *personaltask.Task) { got.Links = []string{"a", "a"} }), task.ErrLinks)
	assert.ErrorIs(t, change(func(got *personaltask.Task) { got.Readers = readers }), task.ErrReaders)
}

func TestListed_WaitsForTheTasksLock(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	release, err := f.vault.Lock(t.Context(), "tasks")
	require.NoError(t, err)
	p.Title = "written"
	listed := make(chan error)
	go func() { listed <- f.Listed(t.Context(), nil, p, false) }()

	select {
	case <-listed:
		t.Fatal("it listed while another held the tasks")
	case <-time.After(50 * time.Millisecond):
	}
	require.NoError(t, release())
	require.NoError(t, <-listed)
}
