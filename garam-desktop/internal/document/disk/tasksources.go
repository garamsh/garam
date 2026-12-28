package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// TaskSources answers the pages that are or were a task, for the
// personal tasks to be copied from (ADR-0475 decision 20). A template
// and a page of a bot's memory are none, and one in the trash says so.
// Only a page's body is given: what a canvas or a file holds is read by
// its task's link. A page whose task does not read is left out and
// answered in the error beside the others. It writes nothing.
func (s *Store) TaskSources(_ context.Context) ([]personaltask.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	out := []personaltask.Page{}
	var failed []error
	memory := s.reservedID("memory")
	for _, p := range s.pages {
		t := taskOf(p)
		if len(p.Tasks) == 0 && !t.Is() || isTemplate(p) || p.Reserved != "" || s.within(p, memory) {
			continue
		}
		page := personaltask.Page{
			ID: p.ID, Title: p.Title, Version: p.Version, Trashed: s.trashed(p),
			Task: task.Task{
				Status: task.Status(t.Status), Assignee: t.Assignee, Accountable: t.Accountable,
				Next: t.Next, RequestedBy: t.RequestedBy,
			},
			CreatedAt: p.CreatedAt, ChangedAt: p.ChangedAt,
		}
		if p.Kind == cowork.PageKindPage {
			page.Body = p.Body
		}
		// The page's record and a task's are one shape.
		if len(p.Tasks) > 0 {
			if err := json.Unmarshal(p.Tasks, &page.Record); err != nil {
				failed = append(failed, errorx.Wrap(err, "read the task of page "+p.ID))
				continue
			}
		}
		var due personaltask.Due
		if json.Unmarshal(p.Properties[cowork.PropertyDue], &due) == nil && due.Start != "" {
			page.Due = &due
		}
		_ = json.Unmarshal(p.Properties[cowork.PropertyOrigin], &page.Origin)
		out = append(out, page)
	}
	slices.SortFunc(out, func(a, b personaltask.Page) int { return cmp.Compare(a.ID, b.ID) })
	return out, errors.Join(failed...)
}
