package app

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
)

// OrgInboxRows is garam's Inbox of the person. account.Client is it.
type OrgInboxRows interface {
	OrgInboxRows(ctx context.Context, done bool) (inbox.List, error)
	OrgMarkInbox(ctx context.Context, m inbox.Marks) error
}

// MyInboxService is the person's Inbox: garam's rows and this PC's in
// one list.
type MyInboxService struct {
	own   inbox.Tasks
	marks inbox.Repository
	orgs  OrgInboxRows
	// moved says the personal tasks have left the pages.
	moved func() bool
	now   func() time.Time
	// waiting is what of this PC's waits for the owner, nil for none.
	waiting *OwnerWaiting
}

// MyInboxOption sets what a MyInboxService may be without.
type MyInboxOption func(*MyInboxService)

// NewMyInboxService returns the service. It has no row of a personal
// task until moved does.
func NewMyInboxService(
	own inbox.Tasks, marks inbox.Repository, orgs OrgInboxRows, moved func() bool, now func() time.Time,
	opts ...MyInboxOption,
) *MyInboxService {
	s := &MyInboxService{own: own, marks: marks, orgs: orgs, moved: moved, now: now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ownRows are this PC's rows with their marks, and whether a part of
// what waits here could not be read.
func (s *MyInboxService) ownRows(ctx context.Context) ([]inbox.Row, bool, error) {
	var rows []inbox.Row
	if s.moved() {
		var err error
		rows, err = s.own.Rows(ctx)
		if err != nil && !page.IsLocked(err) {
			return nil, false, err
		}
	}
	waiting, unread, err := s.waitingRows(ctx)
	if err != nil {
		return nil, false, err
	}
	rows = append(rows, waiting...)
	marks, err := s.marks.Marks(ctx)
	if err != nil {
		return nil, false, err
	}
	for i := range rows {
		m := marks[rows[i].ID]
		// One that has ended is put away, whatever was marked before.
		rows[i].Read, rows[i].Done = m.Read || rows[i].Done, m.Done || rows[i].Done
		if !m.Later.IsZero() {
			rows[i].Later = &m.Later
		}
	}
	return rows, unread, nil
}

// List answers the rows of the Inbox, the newest first: those put away
// where done, and otherwise the rest. Where garam cannot be read it
// answers this PC's rows and says so.
func (s *MyInboxService) List(ctx context.Context, done bool) (inbox.List, error) {
	mine, hereUnread, err := s.ownRows(ctx)
	if err != nil {
		return inbox.List{}, refusedOwn(err)
	}
	bounded, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	out, err := s.orgs.OrgInboxRows(bounded, done)
	unread := orgsUnread(err)
	if err != nil {
		out = inbox.List{}
	}
	out.OrgsUnread, out.Moving, out.HereUnread = unread, !s.moved(), hereUnread
	out.Rows = append([]inbox.Row{}, out.Rows...)
	if out.Orgs == nil {
		out.Orgs = []worktask.OrgRead{}
	}
	now := s.now()
	waits := map[string]bool{}
	for _, r := range mine {
		if r.Done == done {
			out.Rows = append(out.Rows, r)
		}
		if r.Done {
			continue
		}
		if !r.Read {
			out.Unread++
		}
		if r.Turn == inbox.TurnYours && (r.Later == nil || !r.Later.After(now)) {
			waits[r.Link] = true
		}
	}
	out.Yours += len(waits)
	slices.SortStableFunc(out.Rows, func(a, b inbox.Row) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Mark sets the reader's marks on rows, each where it is kept. A row of
// this PC whose question is open is not put away, and then none of this
// PC's rows of the call is marked.
func (s *MyInboxService) Mark(ctx context.Context, m inbox.Marks) error {
	var mine, theirs []string
	for _, id := range m.IDs {
		if inbox.Own(id) {
			mine = append(mine, id)
		} else {
			theirs = append(theirs, id)
		}
	}
	if len(mine) > 0 {
		if err := s.markOwn(ctx, mine, m); err != nil {
			return refusedOwn(err)
		}
	}
	if len(theirs) == 0 {
		return nil
	}
	m.IDs = theirs
	return s.orgs.OrgMarkInbox(ctx, m)
}

func (s *MyInboxService) markOwn(ctx context.Context, ids []string, m inbox.Marks) error {
	var later time.Time
	if m.Later != nil && *m.Later != "" {
		var err error
		if later, err = time.Parse(time.RFC3339, *m.Later); err != nil {
			return errorx.Wrap(err, "read the time to put the row off until", errorx.KindInvalidArgument)
		}
	}
	rows, _, err := s.ownRows(ctx)
	if err != nil {
		return err
	}
	kept := make([]inbox.Row, 0, len(ids))
	for _, id := range ids {
		i := slices.IndexFunc(rows, func(r inbox.Row) bool { return r.ID == id })
		if i < 0 {
			return inbox.ErrUnknown
		}
		if m.Done != nil && *m.Done && (rows[i].Ask != nil || waits(rows[i])) {
			return inbox.ErrYourTurn
		}
		kept = append(kept, rows[i])
	}
	for _, r := range kept {
		mark := inbox.Mark{Read: r.Read, Done: r.Done}
		if r.Later != nil {
			mark.Later = *r.Later
		}
		if m.Read != nil {
			mark.Read = *m.Read
		}
		if m.Done != nil {
			mark.Done = *m.Done
		}
		if m.Later != nil {
			mark.Later = later
		}
		if err := s.marks.Keep(ctx, r.ID, mark); err != nil {
			return err
		}
	}
	return nil
}
