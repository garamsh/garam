// Package filestore keeps the owner's automations as files beside the
// hub's database (ADR-0320): each one's spec and instruction in
// <id>.md, the markdown file automation.Marshal writes, which the owner
// may write too, and what the hub records of it in <id>.status.json.
// Every change takes the lock on .lock, so two processes change nothing
// between each other's read and write, and each file is written whole
// to a temporary file first and then renamed over the old.
package filestore

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
	ext      = ".md"
	// statusExt is the extension of the file of an automation's status.
	statusExt = ".status.json"
	lockName  = ".lock"
)

// validID is the name of an automation's file without its extension:
// no folder, no dot, so it names one file of the folder.
var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Dir is the folder the automations are kept in: automations beside the
// hub's database, whose path is hubPath.
func Dir(hubPath string) string {
	return filepath.Join(filepath.Dir(hubPath), "automations")
}

// Store is the automation.Repository over the files of one folder.
type Store struct {
	dir string
}

var _ automation.Repository = (*Store)(nil)

// Open opens the automations kept in dir, creating it (0700) where it
// is missing.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, errorx.Wrap(err, "create the automations folder")
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return nil, errorx.Wrap(err, "make the automations folder private")
	}
	return &Store{dir: dir}, nil
}

// Location is the folder the automations are kept in.
func (s *Store) Location() string { return s.dir }

// status is what the status file holds: the status the hub records and
// keeps, and the times the service orders and fires by.
type status struct {
	LastFiredAt *time.Time `json:"lastFiredAt,omitempty"`
	Error       string     `json:"error,omitempty"`
	Since       time.Time  `json:"since"`
	Created     time.Time  `json:"created"`
	Waiting     string     `json:"waiting,omitempty"`
	Requests    []string   `json:"requests,omitempty"`
	HookedBy    string     `json:"hookedBy,omitempty"`
	Read        *reading   `json:"read,omitempty"`
}

// reading is githubwait.Reading as the status file holds it.
type reading = githubwait.Reading

func (s *Store) file(id string) string       { return filepath.Join(s.dir, id+ext) }
func (s *Store) statusFile(id string) string { return filepath.Join(s.dir, id+statusExt) }

// Add implements automation.Repository.
func (s *Store) Add(ctx context.Context, r automation.Resource) (err error) {
	if !validID.MatchString(r.ID) {
		return errorx.New(errorx.KindInvalidArgument, "an automation's ID names no file")
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if _, err := os.Lstat(s.file(r.ID)); err == nil {
		return errorx.New(errorx.KindAlreadyExists, "an automation has the ID "+r.ID)
	}
	return s.write(r, nil)
}

// Get implements automation.Repository.
func (s *Store) Get(ctx context.Context, id string) (_ automation.Resource, err error) {
	unlock, err := s.lock()
	if err != nil {
		return automation.Resource{}, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	r, _, err := s.read(id)
	return r, err
}

// List implements automation.Repository: by when each was made, and by
// ID where two were made at once.
func (s *Store) List(ctx context.Context) (_ []automation.Resource, err error) {
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, errorx.Wrap(err, "list the automations")
	}
	var all []automation.Resource
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ext)
		if !ok || e.IsDir() || !validID.MatchString(id) {
			continue
		}
		r, _, err := s.read(id)
		if errors.Is(err, automation.ErrUnknown) {
			continue
		}
		if err != nil {
			// The owner may have written a file that holds no automation:
			// it is listed with why, and fires nothing.
			created := time.Time{}
			if info, statErr := e.Info(); statErr == nil {
				created = info.ModTime()
			}
			r = automation.Resource{ID: id, Status: automation.Status{Error: err.Error()}, Created: created}
		}
		all = append(all, r)
	}
	slices.SortFunc(all, func(a, b automation.Resource) int {
		return cmp.Or(a.Created.Compare(b.Created), strings.Compare(a.ID, b.ID))
	})
	return all, nil
}

// Update implements automation.Repository.
func (s *Store) Update(
	ctx context.Context, id string, change func(*automation.Resource) bool,
) (_ automation.Resource, err error) {
	unlock, err := s.lock()
	if err != nil {
		return automation.Resource{}, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	r, kept, err := s.read(id)
	if err != nil {
		return automation.Resource{}, err
	}
	if !change(&r) {
		return r, nil
	}
	r.ID = id
	if err := s.write(r, kept); err != nil {
		return automation.Resource{}, err
	}
	return r, nil
}

// Remove implements automation.Repository.
func (s *Store) Remove(ctx context.Context, id string) (err error) {
	if !validID.MatchString(id) {
		return automation.ErrUnknown
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if err := os.Remove(s.file(id)); errors.Is(err, fs.ErrNotExist) {
		return automation.ErrUnknown
	} else if err != nil {
		return errorx.Wrap(err, "remove the automation")
	}
	if err := os.Remove(s.statusFile(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errorx.Wrap(err, "remove the automation's status")
	}
	return nil
}

// read answers the automation id and the bytes of its file, or
// ErrUnknown. A file the owner wrote with no status beside it is due
// from when it was written.
func (s *Store) read(id string) (automation.Resource, []byte, error) {
	if !validID.MatchString(id) {
		return automation.Resource{}, nil, automation.ErrUnknown
	}
	data, err := os.ReadFile(s.file(id))
	if errors.Is(err, fs.ErrNotExist) {
		return automation.Resource{}, nil, automation.ErrUnknown
	}
	if err != nil {
		return automation.Resource{}, nil, errorx.Wrap(err, "read the automation")
	}
	r, err := automation.Unmarshal(data)
	if err != nil {
		return automation.Resource{}, nil, err
	}
	r.ID = id
	raw, err := os.ReadFile(s.statusFile(id))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		info, err := os.Stat(s.file(id))
		if err != nil {
			return automation.Resource{}, nil, errorx.Wrap(err, "read the automation")
		}
		r.Since, r.Created = info.ModTime(), info.ModTime()
	case err != nil:
		return automation.Resource{}, nil, errorx.Wrap(err, "read the automation's status")
	default:
		var st status
		if err := json.Unmarshal(raw, &st); err != nil {
			return automation.Resource{}, nil, errorx.Wrap(err, "read the automation's status")
		}
		r.Status.LastFiredAt, r.Status.Error, r.Since, r.Created = st.LastFiredAt, st.Error, st.Since, st.Created
		r.Status.Waiting, r.Requests, r.HookedBy = st.Waiting, st.Requests, st.HookedBy
		if st.Read != nil {
			r.Read = *st.Read
		}
	}
	return r, data, nil
}

// write keeps r: its file where it is not kept, the bytes it was read
// from, and its status.
func (s *Store) write(r automation.Resource, kept []byte) error {
	data, err := automation.Marshal(r)
	if err != nil {
		return err
	}
	if string(data) != string(kept) {
		if err := atomic(s.file(r.ID), data); err != nil {
			return err
		}
	}
	var read *reading
	if r.Read != (reading{}) {
		read = &r.Read
	}
	raw, err := json.Marshal(status{
		LastFiredAt: r.Status.LastFiredAt, Error: r.Status.Error, Since: r.Since.UTC(), Created: r.Created.UTC(),
		Waiting: r.Status.Waiting, Requests: r.Requests, HookedBy: r.HookedBy, Read: read,
	})
	if err != nil {
		return errorx.Wrap(err, "write the automation's status")
	}
	return atomic(s.statusFile(r.ID), raw)
}

// lock takes the folder's lock, waiting for another holder, and answers
// how to let it go.
func (s *Store) lock() (func() error, error) {
	f, err := os.OpenFile(filepath.Join(s.dir, lockName), os.O_RDWR|os.O_CREATE, fileMode)
	if err != nil {
		return nil, errorx.Wrap(err, "open the automations' lock")
	}
	if err := lockFile(f); err != nil {
		return nil, errors.Join(errorx.Wrap(err, "take the automations' lock"), f.Close())
	}
	// Closing the file lets the lock go.
	return f.Close, nil
}

// atomic writes data to path through a temporary file renamed over it.
func atomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return errorx.Wrap(err, "write an automation's file")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(errorx.Wrap(err, "write an automation's file"), tmp.Close())
	}
	if err := tmp.Chmod(fileMode); err != nil {
		return errors.Join(errorx.Wrap(err, "write an automation's file"), tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return errorx.Wrap(err, "write an automation's file")
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errorx.Wrap(err, "write an automation's file")
	}
	return nil
}
