package personaltask

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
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
	// another, until release is called.
	Lock(name string) (release func() error, err error)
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
}

// New returns the Store over records, which tells the time by now.
func New(records Records, now func() time.Time) *Store {
	return &Store{records: records, now: now}
}

// Get answers the task id.
func (s *Store) Get(_ context.Context, id string) (Task, error) {
	if err := s.records.Locked(); err != nil {
		return Task{}, err
	}
	return s.get(id)
}

// List answers every task, in the order of the IDs. A record that does
// not open is left out and logged.
func (s *Store) List(ctx context.Context) ([]Task, error) {
	names, err := s.records.Blobs(taskPrefix)
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, name := range names {
		t, err := s.get(strings.TrimPrefix(name, taskPrefix))
		if errors.Is(err, ErrUnknown) {
			// Deleted since the names were read.
			continue
		}
		if err != nil {
			slog.WarnContext(ctx, "a personal task does not open and is left out", "record", name, "error", err)
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// Create keeps t as a new task. Where one has its ID already, that one
// is answered as it stands.
func (s *Store) Create(_ context.Context, t Task) (kept Task, err error) {
	release, err := s.records.Lock(lockName)
	if err != nil {
		return Task{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	old, err := s.get(t.ID)
	if !errors.Is(err, ErrUnknown) {
		return old, err
	}
	at := s.now().UTC()
	t.Version, t.CreatedAt, t.ChangedAt, t.Source = 1, at, at, nil
	return s.put(t)
}

// Change runs change on the task id as it stands and keeps what it
// leaves as its next version. An error of change keeps nothing.
func (s *Store) Change(_ context.Context, id string, change func(*Task) error) (kept Task, err error) {
	release, err := s.records.Lock(lockName)
	if err != nil {
		return Task{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	t, err := s.get(id)
	if err != nil {
		return Task{}, err
	}
	version, source := t.Version, t.Source
	if err := change(&t); err != nil {
		return Task{}, err
	}
	t.ID, t.Version, t.Source, t.ChangedAt = id, version+1, source, s.now().UTC()
	return s.put(t)
}

// Delete removes the task id for good. The page it was copied from, if
// it was, stays on the list of those moved, so no later move makes it
// again.
func (s *Store) Delete(_ context.Context, id string) (err error) {
	release, err := s.records.Lock(lockName)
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
	if err := json.Unmarshal(data, &t); err != nil {
		return Task{}, errorx.Wrap(err, "read a task")
	}
	if t.Format > format {
		return Task{}, ErrNewer
	}
	return t, nil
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
