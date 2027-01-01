package personaltask

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// movedName is the record of the pages that were moved. It is kept apart
// from the tasks and outlives them.
const movedName = "tasks-moved"

// Page is a page of the personal Cowork that is or was a task, as its
// keeper holds it. A template and a page of a bot's memory are none.
type Page struct {
	ID    string
	Title string
	// Body is the page's markdown.
	Body    string
	Task    task.Task
	Due     *Due
	Origin  string
	Record  Record
	Version int
	// Trashed is a page put in the trash itself, which leaves a task it
	// gave as it stands. InTrash is one in the trash with a page above
	// it, which gives no task and is no write of the page.
	Trashed, InTrash bool

	CreatedAt time.Time
	ChangedAt time.Time
}

// Copied is what one copy of the pages did, by page ID.
type Copied struct {
	// Made are the pages that gave a task, and Again those whose task
	// was copied anew.
	Made, Again []string
	// Diverged are those written again since the last copy and left as
	// their task stands.
	Diverged []string
	// Failed are those whose task could not be copied.
	Failed []string
}

type moved struct {
	Format int              `json:"format"`
	Pages  map[string]entry `json:"pages"`
	// kept is that the list is on the disk: pages were moved before.
	kept bool
}

// entry is one page on the list: its version and the digest of what it
// held when last looked at, and the version its task took when last
// copied.
type entry struct {
	Page   int    `json:"page"`
	Digest string `json:"digest"`
	Task   int    `json:"task"`
	// Before is the digest of the page this version last wrote over,
	// which it still holds where that write failed.
	Before string `json:"before,omitempty"`
	// MaybeDeleted is a page listed anew, after the list was lost, with
	// no task: its task may have been deleted.
	MaybeDeleted bool `json:"maybeDeleted,omitempty"`
	// Diverged is when the page was last found written and left behind
	// its task.
	Diverged *time.Time `json:"diverged,omitempty"`
}

// recover lists what t says it was copied from where the list is behind
// it, which a run stopped between the two writes leaves.
func (m *moved) recover(t Task) bool {
	if t.Source == nil || t.Source.Version <= m.Pages[t.ID].Task {
		return false
	}
	m.Pages[t.ID] = entry{Page: t.Source.Page, Digest: t.Source.Digest, Task: t.Source.Version}
	return true
}

// ErrList is a list of the pages moved that does not open or does not
// read, which Rebuild replaces.
var ErrList = errorx.NewWithCode(errorx.KindInternal, "task.list",
	"the list of the pages that were moved does not open", nil)

func (s *Store) moved() (moved, error) {
	if err := s.records.Locked(); err != nil {
		return moved{}, err
	}
	out := moved{Format: format, Pages: map[string]entry{}}
	data, err := s.records.Blob(movedName)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err == nil {
		err = decode(data, &out)
	}
	if errors.Is(err, ErrNewer) {
		return moved{}, errorx.Wrap(err, "read the pages that were moved")
	}
	if err != nil {
		return moved{}, errorx.Wrap(errors.Join(ErrList, err), "read the pages that were moved")
	}
	out.kept = true
	if out.Pages == nil {
		out.Pages = map[string]entry{}
	}
	return out, nil
}

func (s *Store) putMoved(m moved) error {
	data, err := json.Marshal(m)
	if err != nil {
		return errorx.Wrap(err, "keep the pages that were moved")
	}
	return s.records.PutBlob(movedName, data)
}

// Diverged answers the pages that hold other words than their task,
// with when each was last found written: the Inbox says each such time
// once.
func (s *Store) Diverged(_ context.Context) (map[string]time.Time, error) {
	m, err := s.moved()
	if err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	for id, e := range m.Pages {
		if e.Diverged != nil {
			out[id] = *e.Diverged
		}
	}
	return out, nil
}

// ErrLeft marks a copy that kept its list and left only single pages
// without a task, each named in Copied.Failed.
var ErrLeft = errors.New("some pages have no task yet")

// Copy makes a task of each page that is one (ADR-0475 decision 20). It
// writes no page. It can be run again at any time, and over what a run
// that stopped partway left:
//
//   - a page not on the list gives a task with the page's ID;
//   - a page on it that holds what it held is passed over;
//   - one that holds something else is copied anew where its task did not
//     change since it was copied;
//   - where both changed, the task was deleted, or the page was put in
//     the trash, the task stays as it is and the page is listed as
//     diverged, once for each time it is found written.
//
// The tasks are written first and the list once after them, both under
// the lock: a caller with many pages gives them a batch at a time. A
// page whose task does not open is left and answered in the error; the
// others are copied.
func (s *Store) Copy(ctx context.Context, pages []Page) (done Copied, err error) {
	release, err := s.lock(ctx)
	if err != nil {
		return Copied{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	list, err := s.moved()
	if err != nil {
		return Copied{}, err
	}
	var failed []error
	changed, stopped := false, false
	for _, p := range pages {
		if err := ctx.Err(); err != nil {
			failed = append(failed, errorx.Wrap(err, "copy the tasks"))
			stopped = true
			break
		}
		wrote, err := s.copyPage(&list, p, &done)
		changed = changed || wrote
		if err != nil {
			done.Failed = append(done.Failed, p.ID)
			failed = append(failed, errorx.Wrap(err, "copy the task of page "+p.ID))
		}
	}
	// An empty list says too that the pages were moved, which Listed
	// reads.
	if changed || !list.kept && len(list.Pages) == 0 && len(failed) == 0 {
		if err := s.putMoved(list); err != nil {
			return done, errors.Join(append(failed, err)...)
		}
		list.kept = true
	}
	// Without a list nothing says the pages were moved.
	if len(failed) > 0 && !stopped && list.kept {
		failed = append(failed, ErrLeft)
	}
	return done, errors.Join(failed...)
}

// lockWait is how long a copy, or a write of a page, waits for another
// program to let the tasks go.
const lockWait = 10 * time.Second

func (s *Store) lock(ctx context.Context) (func() error, error) {
	ctx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	return s.records.Lock(ctx, lockName)
}

// Listed records on the list that this version is about to write p over
// before, nil where there was no page to copy, so that Copy passes over
// what it wrote (ADR-0475 decision 20). Before the first Copy there is
// no list and it records nothing. A listed page that holds something an
// earlier version wrote and no Copy has seen stays as it is listed, so
// the next Copy still finds it. made is a write that makes the page one
// to copy, which puts it on the list: a page not copied yet stays off it
// until Copy takes it.
func (s *Store) Listed(ctx context.Context, before *Page, p Page, made bool) (err error) {
	release, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	list, err := s.moved()
	if err != nil {
		return err
	}
	e, listed := list.Pages[p.ID]
	if !list.kept || !listed && !made {
		return nil
	}
	was := ""
	if before != nil {
		if was, err = digestOf(*before); err != nil {
			return err
		}
		if listed && was != e.Digest && was != e.Before {
			return nil
		}
	}
	digest, err := digestOf(p)
	if err != nil {
		return err
	}
	if listed && e.Digest == digest {
		return nil
	}
	e.Page, e.Digest, e.Before = p.Version, digest, was
	list.Pages[p.ID] = e
	return s.putMoved(list)
}

// Rebuild replaces a list that does not open: the old one is set aside
// under a name nothing opens, and the new one is made of what each task
// says it was copied from. A page that holds something else than its
// task was copied from is left and listed as diverged. A page with no
// task is listed as one whose task may have been deleted, so none is made
// of it again; it answers how many those are. A list that opens is left.
func (s *Store) Rebuild(ctx context.Context, pages []Page, setAside func(name string) error) (lost int, err error) {
	release, err := s.lock(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, release()) }()
	if _, err := s.moved(); !errors.Is(err, ErrList) {
		return 0, err
	}
	list := moved{Format: format, Pages: map[string]entry{}}
	at := s.now().UTC()
	for _, p := range pages {
		digest, err := digestOf(p)
		if err != nil {
			return 0, err
		}
		e := entry{Page: p.Version, Digest: digest}
		t, err := s.get(p.ID)
		switch {
		case err == nil && t.Source != nil:
			e.Task = t.Source.Version
			if t.Source.Digest != digest {
				e.Diverged = &at
			}
		case err != nil:
			e.MaybeDeleted = true
			lost++
		}
		list.Pages[p.ID] = e
	}
	if err := setAside(movedName); err != nil {
		return 0, errorx.Wrap(err, "set aside the pages that were moved")
	}
	return lost, s.putMoved(list)
}

// copyPage writes the task and notes it on list, which the caller keeps,
// and says whether it changed list. Stopped before that, the task says
// what it was copied from; the other order would list a page whose task
// was never made, which would read as deleted.
func (s *Store) copyPage(list *moved, p Page, done *Copied) (changed bool, err error) {
	held, err := s.get(p.ID)
	exists := err == nil
	if err != nil && !errors.Is(err, ErrUnknown) {
		return false, err
	}
	changed = exists && list.recover(held)
	digest, err := digestOf(p)
	if err != nil {
		return changed, err
	}
	e, listed := list.Pages[p.ID]
	// A task made again under a deleted one's ID was copied from nothing,
	// and may stand at the same version.
	unchanged := exists && held.Version == e.Task && held.Source != nil && held.Source.Version == held.Version
	switch {
	case !listed && (exists || p.Trashed || p.InTrash || p.Task.Assignee == ""):
		return changed, nil
	case listed && e.Digest == digest:
		// The write the list was made for is on the disk.
		if e.Before == "" {
			return changed, nil
		}
		e.Before = ""
		list.Pages[p.ID] = e
		return true, nil
	case listed && e.Before == digest:
		return changed, nil
	case listed && p.Trashed && !exists:
		// The task and its page are both gone.
		e.Page, e.Digest, e.Before = p.Version, digest, ""
		list.Pages[p.ID] = e
		return true, nil
	case listed && (!unchanged || p.Trashed || p.Task.Assignee == ""):
		at := s.now().UTC()
		e.Page, e.Digest, e.Before, e.Diverged = p.Version, digest, "", &at
		done.Diverged = append(done.Diverged, p.ID)
		list.Pages[p.ID] = e
		return true, nil
	}
	t := taskFrom(p)
	t.Version = held.Version + 1
	t.Written = t.Version
	t.Source = &Source{Page: p.Version, Digest: digest, Version: t.Version}
	if _, err := s.put(t); err != nil {
		return changed, err
	}
	list.Pages[p.ID] = entry{Page: p.Version, Digest: digest, Task: t.Version}
	if exists {
		done.Again = append(done.Again, p.ID)
	} else {
		done.Made = append(done.Made, p.ID)
	}
	return true, nil
}

// digestOf is the digest of what p holds but for the readers' own marks,
// which leave the task as it is. A change of what goes into it, or of
// the names it goes under, would read every listed page as written
// again.
func digestOf(p Page) (string, error) {
	data, err := json.Marshal(struct {
		Title       string      `json:"title"`
		Body        string      `json:"body"`
		Status      task.Status `json:"status"`
		Assignee    string      `json:"assignee"`
		Accountable string      `json:"accountable"`
		Next        string      `json:"next"`
		RequestedBy string      `json:"requestedBy"`
		Due         *Due        `json:"due"`
		Origin      string      `json:"origin"`
		Moves       []Move      `json:"moves"`
		Questions   []Question  `json:"questions"`
		Trashed     bool        `json:"trashed,omitempty"`
	}{
		p.Title, p.Body, p.Task.Status, p.Task.Assignee, p.Task.Accountable, p.Task.Next,
		p.Task.RequestedBy, p.Due, p.Origin, p.Record.Moves, p.Record.Questions, p.Trashed,
	})
	if err != nil {
		return "", errorx.Wrap(err, "digest a page")
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// The kinds of notice a task tells. What a page tells, a mention, stays
// with the page.
var taskNotices = []string{"assigned", "review", "done"}

// taskFrom is the task p is, whole but for its version and source. It
// links the page, which keeps whatever the task cannot hold.
func taskFrom(p Page) Task {
	t := Task{
		ID: p.ID, Title: cutTitle(p.Title), Text: textOf(p.Body),
		Status: p.Task.Status, Assignee: p.Task.Assignee, Accountable: p.Task.Accountable,
		Next: p.Task.Next, RequestedBy: p.Task.RequestedBy, Due: p.Due, Origin: p.Origin,
		Links:     []string{task.Origin{Kind: task.OriginPage, Page: p.ID}.String()},
		Record:    p.Record,
		CreatedAt: p.CreatedAt, ChangedAt: p.ChangedAt,
	}
	// A page keeps no whom a question asked: an open one's is whom the
	// task waits on.
	t.Questions = slices.Clone(t.Questions)
	for i, q := range t.Questions {
		if q.Answer == nil && q.WithdrawnAt == nil {
			t.Questions[i].To = p.Task.Next
		}
	}
	if t.Status == "" {
		t.Status = task.StatusPlanned
	}
	t.Notices = maps.Clone(p.Record.Notices)
	maps.DeleteFunc(t.Notices, func(_ string, n Notice) bool { return !slices.Contains(taskNotices, n.Kind) })
	return t
}

func cutTitle(s string) string {
	if r := []rune(s); len(r) > task.MaxTitleRunes {
		return strings.TrimSpace(string(r[:task.MaxTitleRunes]))
	}
	return s
}

// questionLine is the line a question was drawn at in a body, which a
// task's text holds none of (decision 8).
var questionLine = regexp.MustCompile(`(?m)^[ \t]*\[\]\(question:[^)\s]*\)[ \t]*(\r?\n|$)`)

// textOf is the words of body where a task holds them, and empty where
// the page is left to be read by its link.
func textOf(body string) string {
	words := body
	if questionLine.MatchString(words) {
		words = strings.TrimRight(questionLine.ReplaceAllString(words, ""), "\r\n")
	}
	if task.CheckText(words) != nil {
		return ""
	}
	return words
}
