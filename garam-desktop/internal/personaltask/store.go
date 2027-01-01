package personaltask

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// Records keeps sealed records by name. page.Vault is it.
type Records interface {
	// Locked is nil where records can be read and written.
	Locked() error
	// Blob answers the record name, fs.ErrNotExist where there is none.
	Blob(name string) ([]byte, error)
	// PutBlob keeps the record whole or not at all.
	PutBlob(name string, data []byte) error
	RemoveBlob(name string) error
	// Blobs answers the names that begin with prefix.
	Blobs(prefix string) ([]string, error)
	// Lock holds name against every other holder, in this program or
	// another, until release is called. It gives up when ctx is done.
	Lock(ctx context.Context, name string) (release func() error, err error)
}

const (
	taskPrefix = "task."
	lockName   = "tasks"
)

// Store is the personal tasks in their records. It holds nothing in
// memory: every call reads what is on the disk, and every write holds
// the lock, so two programs over one folder lose nothing.
type Store struct {
	records Records
	now     func() time.Time
	written func(context.Context, Task)
}

// New returns the Store over records, which tells the time by now.
func New(records Records, now func() time.Time) *Store {
	return &Store{records: records, now: now}
}

// OnWritten has f told of each task as it is written through Create or
// Change, once the lock is let go. It is set before the first write. A
// task copied from a page is not told of.
func (s *Store) OnWritten(f func(context.Context, Task)) { s.written = f }

// told gives f the task a write kept, where one did.
func (s *Store) told(ctx context.Context, t Task, err *error, wrote *bool) {
	if s.written != nil && *err == nil && *wrote {
		s.written(context.WithoutCancel(ctx), t)
	}
}

// Get answers the task id.
func (s *Store) Get(_ context.Context, id string) (Task, error) {
	if err := s.records.Locked(); err != nil {
		return Task{}, err
	}
	return s.get(id)
}

// List answers every task, in the order of the IDs, and the IDs of
// those whose record does not open, damaged or written by a later
// release.
func (s *Store) List(ctx context.Context) (tasks []Task, unopened []string, err error) {
	if err := s.records.Locked(); err != nil {
		return nil, nil, err
	}
	names, err := s.records.Blobs(taskPrefix)
	if err != nil {
		return nil, nil, err
	}
	tasks = []Task{}
	for _, name := range names {
		id := strings.TrimPrefix(name, taskPrefix)
		t, err := s.get(id)
		if errors.Is(err, ErrUnknown) {
			// Deleted since the names were read.
			continue
		}
		if err != nil {
			slog.WarnContext(ctx, "a personal task does not open", "record", name, "error", err)
			unopened = append(unopened, id)
			continue
		}
		tasks = append(tasks, t)
	}
	return tasks, unopened, nil
}

// Locked answers why the tasks cannot be opened now, nil where they
// can.
func (s *Store) Locked() error { return s.records.Locked() }

// Create keeps t as a new task. Where one has its ID already, that one
// is answered as it stands.
func (s *Store) Create(ctx context.Context, t Task) (kept Task, err error) {
	var wrote bool
	// Deferred first, so it runs after the lock is let go.
	defer func() { s.told(ctx, kept, &err, &wrote) }()
	release, err := s.records.Lock(ctx, lockName)
	if err != nil {
		return Task{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	old, err := s.get(t.ID)
	if !errors.Is(err, ErrUnknown) {
		return old, err
	}
	at := s.now().UTC()
	t.Version, t.Written, t.CreatedAt, t.ChangedAt, t.Source = 1, 1, at, at, nil
	wrote = true
	return s.put(t)
}

// Change runs change on the task id as it stands and keeps what it
// leaves as its next version. read is the Version its caller read the
// task's words at: where the title, text, due date, links or readers
// were written since, it is task.ErrChanged (ADR-0475 decision 3). A move
// reads none and passes 0. An error of change keeps nothing.
func (s *Store) Change(ctx context.Context, id string, read int, change func(*Task) error) (kept Task, err error) {
	var wrote bool
	// Deferred first, so it runs after the lock is let go.
	defer func() { s.told(ctx, kept, &err, &wrote) }()
	release, err := s.records.Lock(ctx, lockName)
	if err != nil {
		return Task{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	t, err := s.get(id)
	if err != nil {
		return Task{}, err
	}
	if read != 0 && read < t.Written {
		return Task{}, task.ErrChanged
	}
	version, written, source := t.Version, t.Written, t.Source
	old, err := copyOf(t)
	if err != nil {
		return Task{}, err
	}
	before, err := wordsOf(t)
	if err != nil {
		return Task{}, err
	}
	if err := change(&t); errors.Is(err, errAsItStands) {
		return t, nil
	} else if err != nil {
		return Task{}, err
	}
	if err := checkChanged(old, t); err != nil {
		return Task{}, err
	}
	after, err := wordsOf(t)
	if err != nil {
		return Task{}, err
	}
	t.ID, t.Version, t.Written, t.Source, t.ChangedAt = id, version+1, written, source, s.now().UTC()
	if !bytes.Equal(before, after) {
		t.Written = t.Version
	}
	wrote = true
	return s.put(t)
}

// copyOf is t with nothing it shares with t.
func copyOf(t Task) (Task, error) {
	data, err := json.Marshal(t)
	if err != nil {
		return Task{}, errorx.Wrap(err, "copy a task")
	}
	var out Task
	if err := json.Unmarshal(data, &out); err != nil {
		return Task{}, errorx.Wrap(err, "copy a task")
	}
	return out, nil
}

// checkChanged holds to the limits what a change wrote and nothing else:
// a task copied from a page may stand over one.
func checkChanged(was, now Task) error {
	var errs []error
	if now.Title != was.Title {
		errs = append(errs, task.CheckTitle(now.Title))
	}
	if now.Text != was.Text {
		errs = append(errs, task.CheckText(now.Text))
	}
	if now.Due != nil && (was.Due == nil || *now.Due != *was.Due) {
		errs = append(errs, task.CheckDue(now.Due.Start), task.CheckDue(now.Due.End))
	}
	if !slices.Equal(now.Links, was.Links) {
		errs = append(errs, task.CheckLinks(now.Links))
	}
	if !slices.Equal(now.Readers, was.Readers) {
		errs = append(errs, task.CheckReaders(now.Readers))
	}
	return errors.Join(errs...)
}

// wordsOf is what a writer names the version of.
func wordsOf(t Task) ([]byte, error) {
	data, err := json.Marshal([]any{t.Title, t.Text, t.Due, t.Links, t.Readers})
	if err != nil {
		return nil, errorx.Wrap(err, "read a task's words")
	}
	return data, nil
}

// Delete removes the task id for good. The page it was copied from, if
// it was, stays on the list of those moved, so no later move makes it
// again.
func (s *Store) Delete(ctx context.Context, id string) (err error) {
	release, err := s.records.Lock(ctx, lockName)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	t, err := s.get(id)
	if err != nil {
		return err
	}
	if t.Source != nil {
		list, err := s.moved()
		if err != nil {
			return err
		}
		if list.recover(t) {
			if err := s.putMoved(list); err != nil {
				return err
			}
		}
	}
	return s.records.RemoveBlob(taskPrefix + id)
}

func (s *Store) get(id string) (Task, error) {
	if !validID.MatchString(id) {
		return Task{}, ErrID
	}
	data, err := s.records.Blob(taskPrefix + id)
	if errors.Is(err, fs.ErrNotExist) {
		return Task{}, ErrUnknown
	}
	if err != nil {
		return Task{}, err
	}
	var t Task
	if err := decode(data, &t); err != nil {
		return Task{}, errorx.Wrap(err, "read a task")
	}
	return t, nil
}

// decode reads a record into out. Its format is read first: a later
// release may have changed what a field holds, which is ErrNewer and no
// damage.
func decode(data []byte, out any) error {
	var head struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	if head.Format > format {
		return ErrNewer
	}
	return json.Unmarshal(data, out)
}

// put writes t and reads it back.
func (s *Store) put(t Task) (Task, error) {
	if !validID.MatchString(t.ID) {
		return Task{}, ErrID
	}
	t.Format = format
	data, err := json.Marshal(t)
	if err != nil {
		return Task{}, errorx.Wrap(err, "keep a task")
	}
	if err := s.records.PutBlob(taskPrefix+t.ID, data); err != nil {
		return Task{}, err
	}
	back, err := s.records.Blob(taskPrefix + t.ID)
	if err != nil {
		return Task{}, errorx.Wrap(err, "read a task back")
	}
	if !bytes.Equal(back, data) {
		return Task{}, errorx.New(errorx.KindInternal, "a task read back other than it was written")
	}
	return s.get(t.ID)
}
