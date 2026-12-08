package page

import (
	"cmp"
	"context"
	"crypto/rand"

	"github.com/garamsh/garam/cowork/internal/platform"
)

// idAlphabet and idLength make an ID a GRN identifier accepts: 12
// characters of 32, 60 bits, drawn from crypto/rand.
const (
	idAlphabet = "abcdefghijklmnopqrstuvwxyz234567"
	idLength   = 12
)

func newID() string {
	b := make([]byte, idLength)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = idAlphabet[int(b[i])%len(idAlphabet)]
	}
	return string(b)
}

// Create adds a page the caller writes, under a parent it writes and
// may read. The caller is its owner unless it names another, and the
// page is an organisation note unless it says otherwise.
func (s *service) Create(ctx context.Context, caller platform.Caller, org string, in CreateInput) (Page, error) {
	if len(in.Title) > maxTitle {
		return Page{}, ErrTitleTooLong
	}
	checks := []platform.Check{{Action: platform.ActionPageWrite}}
	if in.Parent != "" {
		if err := nameable(org, in.Parent); err != nil {
			return Page{}, err
		}
		checks = append(checks, platform.OnPage(platform.ActionPageWrite, in.Parent))
	}
	if err := platform.Require(ctx, s.platform, caller, org, checks...); err != nil {
		return Page{}, err
	}
	doc := Page{
		ID:        newID(),
		Org:       org,
		Parent:    in.Parent,
		Title:     in.Title,
		CreatedBy: caller.GRN,
		Kind:      cmp.Or(in.Kind, KindNote),
		Scope:     cmp.Or(in.Scope, ScopeOrganisation),
		Team:      in.Team,
		Owner:     cmp.Or(in.Owner, caller.GRN),
		Attendees: distinctGRNs(in.Attendees),
		Assignee:  in.Assignee,
		Status:    in.Status,
		Due:       in.Due,
	}
	if doc.Kind == KindTask {
		doc.Status = cmp.Or(doc.Status, StatusTodo)
	}
	if in.Parent != "" {
		parent, err := s.readableDocument(ctx, caller, org, in.Parent)
		if err != nil {
			return Page{}, err
		}
		if (in.Scope != "" && in.Scope != parent.Scope) || (in.Team != "" && in.Team != parent.Team) {
			return Page{}, ErrScopeFromParent
		}
		doc = doc.Under(parent)
	}
	if err := doc.check(); err != nil {
		return Page{}, err
	}
	return s.repo.Create(ctx, doc)
}
