package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// TaskSources answers the pages that are or were a task, for the
// personal tasks to be copied from (ADR-0475 decision 20). A template, a
// page of a bot's memory and a page in the trash are none. It writes
// nothing.
func (s *Store) TaskSources(_ context.Context) ([]personaltask.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	out := []personaltask.Page{}
	memory := s.reservedID("memory")
	for _, p := range s.pages {
		t := taskOf(p)
		if len(p.Tasks) == 0 && !t.Is() || isTemplate(p) || p.Reserved != "" || s.within(p, memory) || s.trashed(p) {
			continue
		}
		page := personaltask.Page{
			ID: p.ID, Title: p.Title, Body: p.Body, Version: p.Version,
			Task: task.Task{
				Status: task.Status(t.Status), Assignee: t.Assignee, Accountable: t.Accountable,
				Next: t.Next, RequestedBy: t.RequestedBy,
			},
			CreatedAt: p.CreatedAt, ChangedAt: p.ChangedAt,
		}
		// The page's record and a task's are one shape.
		if len(p.Tasks) > 0 {
			if err := json.Unmarshal(p.Tasks, &page.Record); err != nil {
				return nil, errorx.Wrap(err, "read a page's task")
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
	return out, nil
}
