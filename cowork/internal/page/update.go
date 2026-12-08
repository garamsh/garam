package page

import (
	"context"

	"github.com/garamsh/garam/cowork/internal/platform"
)

// Update changes a page the caller writes and is on the reader list
// of, and moves it only under a parent the caller writes and may read.
func (s *service) Update(ctx context.Context, caller platform.Caller, org, id string, in UpdateInput) (Page, error) {
	if in.Title != nil && len(*in.Title) > maxTitle {
		return Page{}, ErrTitleTooLong
	}
	if in.Position != nil && *in.Position < 0 {
		return Page{}, ErrPositionNegative
	}
	if err := nameable(org, id); err != nil {
		return Page{}, err
	}
	checks := []platform.Check{platform.OnPage(platform.ActionPageWrite, id)}
	if in.Parent != nil && *in.Parent != "" {
		if *in.Parent == id {
			return Page{}, ErrPageCycle
		}
		if err := nameable(org, *in.Parent); err != nil {
			return Page{}, err
		}
		checks = append(checks, platform.OnPage(platform.ActionPageWrite, *in.Parent))
	}
	if err := platform.Require(ctx, s.platform, caller, org, checks...); err != nil {
		return Page{}, err
	}
	current, err := s.listedDocument(ctx, caller, org, id)
	if err != nil {
		return Page{}, err
	}
	next := current.Described(in)
	parent := current.Parent
	if in.Parent != nil {
		parent = *in.Parent
	}
	if parent != "" {
		if in.Scope != nil || in.Team != nil {
			return Page{}, ErrScopeFromParent
		}
		if in.Parent != nil {
			above, err := s.listedDocument(ctx, caller, org, parent)
			if err != nil {
				return Page{}, err
			}
			next = next.Under(above)
		}
	}
	if err := next.check(); err != nil {
		return Page{}, err
	}
	return s.repo.Update(ctx, org, id, in)
}
