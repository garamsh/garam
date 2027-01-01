package app

import (
	"context"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/worktask"
)

// OfPage answers the tasks of a space that link a page and name the
// person, the open ones before the done ones.
func (s *WorkTaskService) OfPage(ctx context.Context, space, page string) ([]worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkLinking(ctx, space, page)
	}
	// A personal task links a page as `page/<id>`.
	link := "page/" + page
	return s.ownWhere(ctx, func(t worktask.Task) bool {
		return slices.ContainsFunc(t.Links, func(l string) bool {
			at, _, _ := strings.Cut(l, "#")
			return at == link
		})
	})
}

// ByIDs answers those of the tasks of a space a body names that the
// person is in. Nothing is said of the others.
func (s *WorkTaskService) ByIDs(ctx context.Context, space string, ids []string) ([]worktask.Task, error) {
	if len(ids) == 0 {
		return []worktask.Task{}, nil
	}
	if space != "" {
		return s.orgs.OrgWorkByIDs(ctx, space, ids)
	}
	return s.ownWhere(ctx, func(t worktask.Task) bool { return slices.Contains(ids, t.ID) })
}

// ownWhere answers the personal tasks, open and done, that keep holds
// of.
func (s *WorkTaskService) ownWhere(
	ctx context.Context, keep func(worktask.Task) bool,
) ([]worktask.Task, error) {
	return ofRecords(s, func() ([]worktask.Task, error) {
		out := []worktask.Task{}
		for _, done := range []bool{false, true} {
			own, _, err := s.own.List(ctx, done)
			if err != nil {
				return nil, err
			}
			for _, t := range own {
				if keep(t) {
					out = append(out, t)
				}
			}
		}
		return out, nil
	})
}
