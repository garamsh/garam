package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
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

// MoveTasks makes a personal task of each page of the personal Cowork
// that is one, writing no page (ADR-0475 decision 20). From the first
// move on, this store lists a page before it changes it or gives it an
// assignee, so a later move reads as written only what an earlier
// version wrote. It can be run again, as after the keychain opens.
func (s *Store) MoveTasks(ctx context.Context) (personaltask.Copied, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return personaltask.Copied{}, err
	}
	sources, unread := s.taskSources()
	done, err := s.personal.Copy(ctx, sources)
	return done, errors.Join(unread, err)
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
	// A write waits for another program no longer than this.
	ctx, cancel := context.WithTimeout(context.Background(), listWait)
	defer cancel()
	made := taskOf(had).Assignee == "" && now.Task.Assignee != ""
	return errorx.Wrap(s.personal.Listed(ctx, now, made), "list a page before it is written")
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
		ID: p.ID, Title: p.Title, Version: p.Version, Trashed: s.trashed(p),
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
