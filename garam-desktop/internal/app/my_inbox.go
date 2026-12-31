package app

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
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
	move  PersonalMove
	now   func() time.Time
}

// NewMyInboxService returns the service. It has no row of a personal
// task until move says they have moved.
func NewMyInboxService(
	own inbox.Tasks, marks inbox.Repository, orgs OrgInboxRows, move PersonalMove, now func() time.Time,
) *MyInboxService {
	return &MyInboxService{own: own, marks: marks, orgs: orgs, move: move, now: now}
}

// inboxKept is how many years a row that waits for nothing is kept, as
// garam keeps its own.
const inboxKept = 1

// ownRows are this PC's rows with their marks, and the tasks whose
// record does not open.
func (s *MyInboxService) ownRows(ctx context.Context) ([]inbox.Row, []string, error) {
	rows, unopened, err := s.own.Rows(ctx, s.now().AddDate(-inboxKept, 0, 0))
	if err != nil {
		return nil, nil, err
	}
	marks, err := s.marks.Marks(ctx)
	if err != nil {
		return nil, nil, err
	}
	for i := range rows {
		m := marks[rows[i].ID]
		rows[i].Read, rows[i].Done = m.Read, m.Done
		if !m.Later.IsZero() {
			rows[i].Later = &m.Later
		}
	}
	return rows, unopened, nil
}

// Settle marks the rows of the tasks just made of pages, and forgets the
// marks of tasks that are gone. TaskMoving runs it after a move.
func (s *MyInboxService) Settle(ctx context.Context, made []string) error {
	starts, err := s.own.Settle(ctx, made)
	if err != nil {
		return err
	}
	if err := s.marks.Start(ctx, starts); err != nil {
		return err
	}
	marks, err := s.marks.Marks(ctx)
	if err != nil {
		return err
	}
	gone, err := s.own.Gone(ctx, slices.Collect(maps.Keys(marks)))
	if err != nil {
		return err
	}
	return s.marks.Drop(ctx, gone)
}

// List answers the rows of the Inbox, the rows of a link together and
// the newest first: those put away where done, and otherwise the rest.
// Where one side cannot be read it answers the other and says so.
func (s *MyInboxService) List(ctx context.Context, done bool) (inbox.List, error) {
	var mine []inbox.Row
	var unopened []string
	var locked, pcUnread bool
	moving := !s.move.Moved()
	if !moving {
		var err error
		mine, unopened, err = s.ownRows(ctx)
		switch {
		case page.IsLocked(err):
			locked = true
		case err != nil:
			slog.WarnContext(ctx, "this PC's rows of the Inbox were not read", "error", err)
			pcUnread = true
		}
	}
	waiting, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	out, err := s.orgs.OrgInboxRows(waiting, done)
	unread := orgsUnread(err)
	if err != nil {
		out = inbox.List{}
	}
	out.OrgsUnread, out.Moving, out.Locked, out.PCUnread = unread, moving, locked, pcUnread
	if !moving {
		unmoved, _ := s.move.Left()
		lacking := slices.Concat(unmoved, unopened)
		slices.Sort(lacking)
		out.Unopened = len(slices.Compact(lacking))
	}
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
	together(out.Rows)
	return out, nil
}

// together puts rows newest first with the rows of one link side by
// side, the link with the newest row first (ADR-0475 decision 9).
func together(rows []inbox.Row) {
	newest := map[string]time.Time{}
	for _, r := range rows {
		if r.At.After(newest[r.Link]) {
			newest[r.Link] = r.At
		}
	}
	slices.SortStableFunc(rows, func(a, b inbox.Row) int {
		return cmp.Or(newest[b.Link].Compare(newest[a.Link]), cmp.Compare(a.Link, b.Link),
			b.At.Compare(a.At), cmp.Compare(a.ID, b.ID))
	})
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

// errLaterFar refuses a time further off than garam takes one.
var errLaterFar = errorx.NewWithCode(errorx.KindInvalidArgument, "inbox.later",
	"a row is put off for a year at most", nil)

func (s *MyInboxService) markOwn(ctx context.Context, ids []string, m inbox.Marks) error {
	change := inbox.Change{Read: m.Read, Done: m.Done}
	if m.Later != nil {
		var later time.Time
		if *m.Later != "" {
			var err error
			if later, err = time.Parse(time.RFC3339, *m.Later); err != nil {
				return errorx.Wrap(err, "read the time to put the row off until", errorx.KindInvalidArgument)
			}
			if later.After(s.now().AddDate(1, 0, 0)) {
				return errLaterFar
			}
		}
		change.Later = &later
	}
	if !s.move.Moved() {
		return worktask.ErrNotMoved
	}
	rows, _, err := s.ownRows(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		i := slices.IndexFunc(rows, func(r inbox.Row) bool { return r.ID == id })
		if i < 0 {
			return inbox.ErrUnknown
		}
		if m.Done != nil && *m.Done && rows[i].Ask != nil {
			return inbox.ErrYourTurn
		}
	}
	return s.marks.Set(ctx, ids, change)
}
