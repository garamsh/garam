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
	// Trashed is a page in the trash, which gives no task and leaves one
	// it gave as it stands.
	Trashed bool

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

func (s *Store) moved() (moved, error) {
	out := moved{Format: format, Pages: map[string]entry{}}
	data, err := s.records.Blob(movedName)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return moved{}, errorx.Wrap(err, "read the pages that were moved")
	}
	if err := decode(data, &out); err != nil {
		return moved{}, errorx.Wrap(err, "read the pages that were moved")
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
// A page whose task does not open is left and answered in the error; the
// others are copied.
func (s *Store) Copy(ctx context.Context, pages []Page) (done Copied, err error) {
	release, err := s.records.Lock(ctx, lockName)
	if err != nil {
		return Copied{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	list, err := s.moved()
	if err != nil {
		return Copied{}, err
	}
	var failed []error
	for _, p := range pages {
		if err := ctx.Err(); err != nil {
			return done, errorx.Wrap(err, "copy the tasks")
		}
		if err := s.copyPage(&list, p, &done); err != nil {
			failed = append(failed, errorx.Wrap(err, "copy the task of page "+p.ID))
		}
	}
	// An empty list says too that the pages were moved, which Listed
	// reads.
	if !list.kept && len(list.Pages) == 0 && len(failed) == 0 {
		if err := s.putMoved(list); err != nil {
			failed = append(failed, err)
		}
	}
	return done, errors.Join(failed...)
}

// Listed records on the list that this version is about to write p, so
// that Copy passes over what it wrote (ADR-0475 decision 20). Before
// the first Copy there is no list and it records nothing. made is a
// write that gives the page its assignee, which puts it on the list: a
// page not copied yet stays off it until Copy takes it.
func (s *Store) Listed(ctx context.Context, p Page, made bool) (err error) {
	release, err := s.records.Lock(ctx, lockName)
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
	digest, err := digestOf(p)
	if err != nil {
		return err
	}
	if listed && e.Digest == digest {
		return nil
	}
	e.Page, e.Digest = p.Version, digest
	list.Pages[p.ID] = e
	return s.putMoved(list)
}

// copyPage writes the task before the list: stopped between the two, the
// task says what it was copied from. The other order would list a page
// whose task was never made, which would read as deleted.
func (s *Store) copyPage(list *moved, p Page, done *Copied) error {
	held, err := s.get(p.ID)
	exists := err == nil
	if err != nil && !errors.Is(err, ErrUnknown) {
		return err
	}
	if exists && list.recover(held) {
		if err := s.putMoved(*list); err != nil {
			return err
		}
	}
	digest, err := digestOf(p)
	if err != nil {
		return err
	}
	e, listed := list.Pages[p.ID]
	// A task made again under a deleted one's ID was copied from nothing,
	// and may stand at the same version.
	unchanged := exists && held.Version == e.Task && held.Source != nil && held.Source.Version == held.Version
	switch {
	case !listed && (exists || p.Trashed || p.Task.Assignee == ""):
		return nil
	case listed && e.Digest == digest:
		return nil
	case listed && p.Trashed && !exists:
		// The task and its page are both gone.
		e.Page, e.Digest = p.Version, digest
		list.Pages[p.ID] = e
		return s.putMoved(*list)
	case listed && (!unchanged || p.Trashed || p.Task.Assignee == ""):
		at := s.now().UTC()
		e.Page, e.Digest, e.Diverged = p.Version, digest, &at
		done.Diverged = append(done.Diverged, p.ID)
		list.Pages[p.ID] = e
		return s.putMoved(*list)
	}
	t := taskFrom(p)
	t.Version = held.Version + 1
	t.Written = t.Version
	t.Source = &Source{Page: p.Version, Digest: digest, Version: t.Version}
	if _, err := s.put(t); err != nil {
		return err
	}
	list.Pages[p.ID] = entry{Page: p.Version, Digest: digest, Task: t.Version}
	if err := s.putMoved(*list); err != nil {
		return err
	}
	if exists {
		done.Again = append(done.Again, p.ID)
	} else {
		done.Made = append(done.Made, p.ID)
	}
	return nil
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
