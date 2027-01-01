package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// TaskRecords are the personal tasks kept beside the pages.
func (s *Store) TaskRecords() *personaltask.Store {
	if s == nil {
		return nil
	}
	return s.personal
}

// TaskSources are the pages that are or were a task, those in the trash
// among them, as the move to task files reads them (ADR-0475
// decision 20). A page whose kind is no page gives no text, which stays
// its task's link. A page whose task does not read is left out and
// answered in the error beside the others. It writes nothing.
func (s *Store) TaskSources(_ context.Context) ([]personaltask.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	return s.taskSources()
}

// moveBatch is how many pages one hold of the store copies, so that a
// first move of many keeps no reader of a page waiting for all of them.
const moveBatch = 50

// TasksMoved says a move of this run made the tasks, so the records
// hold them. Single pages it left without one do not take that back.
func (s *Store) TasksMoved() bool { return s.tasksMoved.Load() }

// MoveTasks makes a personal task of each page of the personal Cowork
// that is one, writing no page (ADR-0475 decision 20). From the first
// move on, this store lists a page before it changes it or gives it an
// assignee, so a later move reads as written only what an earlier
// version wrote. It can be run again, as after the keychain opens. It
// lets the store go between batches.
func (s *Store) MoveTasks(ctx context.Context) (_ personaltask.Copied, err error) {
	ids, failed, unread, err := s.moveList(ctx)
	if err != nil {
		return personaltask.Copied{}, err
	}
	done := personaltask.Copied{Failed: failed}
	errs := []error{unread}
	// whole stays while what fails is single pages (ADR-0475 decision
	// 20): one that never reads must not keep every other task shut.
	whole := true
	for first := true; first || len(ids) > 0; first = false {
		n := min(len(ids), moveBatch)
		some := ids[:n]
		batch, err := s.moveSome(ctx, some)
		ids = ids[n:]
		done.Made = append(done.Made, batch.Made...)
		done.Again = append(done.Again, batch.Again...)
		done.Diverged = append(done.Diverged, batch.Diverged...)
		done.Failed = append(done.Failed, batch.Failed...)
		if err != nil {
			errs = append(errs, err)
			whole = whole && errors.Is(err, personaltask.ErrLeft)
			// A batch that wrote nothing would fail the rest alike.
			if len(batch.Failed) == 0 {
				copied := append(slices.Clone(batch.Made), batch.Again...)
				for _, id := range append(slices.Clone(some), ids...) {
					if !slices.Contains(copied, id) {
						done.Failed = append(done.Failed, id)
					}
				}
				break
			}
		}
		if s.between != nil {
			s.between()
		}
	}
	if whole {
		s.tasksMoved.Store(true)
	}
	return done, errors.Join(errs...)
}

// moveList are the IDs of the pages a move copies, and those that do not
// read.
func (s *Store) moveList(ctx context.Context) (ids, failed []string, unread, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, nil, nil, err
	}
	if err := s.mendList(ctx); err != nil {
		return nil, nil, nil, err
	}
	sources, unread := s.taskSources()
	for _, p := range sources {
		ids = append(ids, p.ID)
	}
	for id, p := range s.pages {
		if _, _, err := s.taskSource(p); err != nil {
			failed = append(failed, id)
		}
	}
	slices.Sort(failed)
	return ids, failed, unread, nil
}

// moveSome copies the pages of ids as they stand now.
func (s *Store) moveSome(ctx context.Context, ids []string) (personaltask.Copied, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return personaltask.Copied{}, err
	}
	var sources []personaltask.Page
	for _, id := range ids {
		p, ok := s.pages[id]
		if !ok {
			continue
		}
		// One that no longer reads was answered by the list of them.
		if source, ok, err := s.taskSource(p); ok && err == nil {
			sources = append(sources, source)
		}
	}
	return s.personal.Copy(ctx, sources)
}

// mendList rebuilds a list of the pages moved that does not open, where
// the key is the one the files were sealed under. The caller holds s.mu.
func (s *Store) mendList(ctx context.Context) error {
	_, err := s.personal.Diverged(ctx)
	if !errors.Is(err, personaltask.ErrList) {
		return err
	}
	if !s.opensFiles(ctx) {
		return err
	}
	sources, unread := s.taskSources()
	if unread != nil {
		slog.WarnContext(ctx, "some pages do not read as their task", "error", unread)
	}
	stamp := s.now().UTC().Format("20060102T150405")
	lost, rerr := s.personal.Rebuild(ctx, sources, func(name string) error {
		return s.vault.SetBlobAside(name, stamp)
	})
	if rerr != nil {
		return errors.Join(err, rerr)
	}
	s.damaged = errors.Join(s.damaged, errorx.New(errorx.KindInternal, fmt.Sprintf(
		"the list of the pages moved to tasks did not open and was made again: "+
			"%d of them have no task, which may have been deleted", lost)))
	return nil
}

// opensFiles says whether the key opens what else is kept: under another
// key nothing sealed before does, and the list is left for that key.
func (s *Store) opensFiles(ctx context.Context) bool {
	if s.damaged == nil {
		return true
	}
	for _, p := range s.pages {
		if p.Reserved == "" {
			return true
		}
	}
	tasks, _, err := s.personal.List(ctx)
	return err == nil && len(tasks) > 0
}

// UnopenedTasks are the IDs of the personal tasks whose record does not
// open.
func (s *Store) UnopenedTasks(ctx context.Context) ([]string, error) {
	_, unopened, err := s.personal.List(ctx)
	return unopened, err
}

// listTask lists p on the move's list before it is written over had.
func (s *Store) listTask(had page.Page, p page.Page) error {
	if s.personal == nil {
		return nil
	}
	now, ok, err := s.taskSource(p)
	if !ok || err != nil {
		return err
	}
	// A page that never was a task waits for no list.
	if len(had.Tasks) == 0 && len(p.Tasks) == 0 && taskOf(had).Assignee == "" && now.Task.Assignee == "" {
		return nil
	}
	// The page as it is on the disk, which no caller's copy shares.
	var before *personaltask.Page
	stored, err := s.vault.Get(p.ID)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return errorx.Wrap(err, "read a page before it is written")
	default:
		source, ok, err := s.taskSource(stored)
		if ok && err == nil {
			before = &source
		}
	}
	// A page that gets its assignee, or comes to where it is copied with
	// one, is this version's from here on.
	made := now.Task.Assignee != "" && (before == nil || before.Task.Assignee == "")
	// A write of a page waits for another program no longer than a copy.
	ctx := context.Background()
	err = s.personal.Listed(ctx, before, now, made)
	if errors.Is(err, personaltask.ErrList) {
		if err := s.mendList(ctx); err != nil {
			return err
		}
		err = s.personal.Listed(ctx, before, now, made)
	}
	return errorx.Wrap(err, "list a page before it is written")
}

// taskSources are the pages that are or were a task, by ID. It writes
// nothing.
func (s *Store) taskSources() ([]personaltask.Page, error) {
	out := []personaltask.Page{}
	var failed []error
	for _, p := range s.pages {
		source, ok, err := s.taskSource(p)
		if err != nil {
			failed = append(failed, err)
		}
		// One that was never a task has no record.
		if ok && (len(p.Tasks) > 0 || source.Task.Assignee != "") {
			out = append(out, source)
		}
	}
	slices.SortFunc(out, func(a, b personaltask.Page) int { return cmp.Compare(a.ID, b.ID) })
	return out, errors.Join(failed...)
}

// taskSource is p as the move reads it: none of a template, a reserved
// page or a page of a bot's memory.
func (s *Store) taskSource(p page.Page) (personaltask.Page, bool, error) {
	if isTemplate(p) || p.Reserved != "" || s.within(p, s.reservedID("memory")) {
		return personaltask.Page{}, false, nil
	}
	t := taskOf(p)
	out := personaltask.Page{
		ID: p.ID, Title: p.Title, Version: p.Version,
		Trashed: p.TrashedAt != nil, InTrash: s.trashed(p),
		Task: task.Task{
			Status: task.Status(t.Status), Assignee: t.Assignee, Accountable: t.Accountable,
			Next: t.Next, RequestedBy: t.RequestedBy,
		},
		CreatedAt: p.CreatedAt, ChangedAt: p.ChangedAt,
	}
	if p.Kind == cowork.PageKindPage {
		out.Body = p.Body
	}
	// The page's record and a task's are one shape.
	if len(p.Tasks) > 0 {
		if err := json.Unmarshal(p.Tasks, &out.Record); err != nil {
			return personaltask.Page{}, false, errorx.Wrap(err, "read the task of page "+p.ID)
		}
	}
	var due personaltask.Due
	if json.Unmarshal(p.Properties[cowork.PropertyDue], &due) == nil && due.Start != "" {
		out.Due = &due
	}
	_ = json.Unmarshal(p.Properties[cowork.PropertyOrigin], &out.Origin)
	return out, true, nil
}
