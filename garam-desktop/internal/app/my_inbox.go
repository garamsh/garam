package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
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
	// waiting is what of this PC's waits for the owner, nil for none.
	waiting *OwnerWaiting
	// mail is the organizations' mail to every member, nil for none.
	mail OrgMails
	// pages tells the comments on this PC's pages, nil for none.
	pages PageNotices
}

// MyInboxOption sets what a MyInboxService may be without.
type MyInboxOption func(*MyInboxService)

// NewMyInboxService returns the service. It has no row of a personal
// task until move says they have moved.
func NewMyInboxService(
	own inbox.Tasks, marks inbox.Repository, orgs OrgInboxRows, move PersonalMove, now func() time.Time,
	opts ...MyInboxOption,
) *MyInboxService {
	s := &MyInboxService{own: own, marks: marks, orgs: orgs, move: move, now: now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// inboxKept is how many years a row that waits for nothing is kept, as
// garam keeps its own.
const inboxKept = 1

// ownRows are this PC's rows with their marks: those of the personal
// tasks once they have moved, and those of what waits on this PC.
func (s *MyInboxService) ownRows(ctx context.Context) (own ownRead) {
	if s.move.Moved() {
		rows, unopened, err := s.own.Rows(ctx, s.now().AddDate(-inboxKept, 0, 0))
		switch {
		case page.IsLocked(err):
			own.locked = err
		case err != nil:
			own.failed = err
		default:
			own.rows, own.unopened = rows, unopened
		}
	}
	waiting, unread, err := s.waitingRows(ctx)
	if err != nil {
		own.failed = errors.Join(own.failed, err)
	}
	own.rows, own.unread = append(own.rows, waiting...), unread
	noticed, err := s.noticeRows(ctx, s.now().AddDate(-inboxKept, 0, 0))
	switch {
	case page.IsLocked(err):
		own.locked = err
	case err != nil:
		own.failed = errors.Join(own.failed, err)
	}
	own.rows = append(own.rows, noticed...)
	mail, err := s.mailRows(ctx, s.now().AddDate(-inboxKept, 0, 0))
	if err != nil {
		own.failed = errors.Join(own.failed, err)
	}
	own.rows = append(own.rows, mail...)
	if own.locked != nil && len(own.rows) == 0 {
		return own
	}
	marks, err := s.marks.Marks(ctx)
	if err != nil {
		own.rows, own.failed = nil, errors.Join(own.failed, err)
		return own
	}
	for i := range own.rows {
		m, marked := marks[own.rows[i].ID]
		// What the mail says of being read holds until the reader marks.
		if marked {
			own.rows[i].Read = m.Read
		}
		// One that has ended is put away, whatever was marked before.
		own.rows[i].Read, own.rows[i].Done = own.rows[i].Read || own.rows[i].Done, m.Done || own.rows[i].Done
		if !m.Later.IsZero() {
			own.rows[i].Later = &m.Later
		}
	}
	return own
}

// ownRead is what was read of this PC's rows.
type ownRead struct {
	rows []inbox.Row
	// unopened are the tasks whose record does not open.
	unopened []string
	// locked is why the records do not open: the keyring is locked.
	locked error
	// unread says a part of what waits on this PC was not read.
	unread bool
	// failed is why rows are missing otherwise.
	failed error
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
	moving := !s.move.Moved()
	mine := s.ownRows(ctx)
	if mine.failed != nil {
		slog.WarnContext(ctx, "this PC's rows of the Inbox were not read", "error", mine.failed)
	}
	bounded, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	out, err := s.orgs.OrgInboxRows(bounded, done)
	unread := orgsUnread(err)
	if err != nil {
		out = inbox.List{}
	}
	out.OrgsUnread, out.Moving, out.Locked = unread, moving, mine.locked != nil
	out.PCUnread = mine.unread || mine.failed != nil
	if !moving {
		unmoved, _ := s.move.Left()
		lacking := slices.Concat(unmoved, mine.unopened)
		slices.Sort(lacking)
		out.Unopened = len(slices.Compact(lacking))
	}
	out.Rows = append([]inbox.Row{}, out.Rows...)
	if out.Orgs == nil {
		out.Orgs = []worktask.OrgRead{}
	}
	announced, err := s.announcements(ctx)
	if err != nil {
		out.OrgsUnread = out.OrgsUnread || orgsUnread(err)
		slog.WarnContext(ctx, "the organizations' mail was not read", "error", err)
	}
	mine.rows = append(mine.rows, announced...)
	for _, r := range mine.rows {
		if r.Done == done {
			out.Rows = append(out.Rows, r)
		}
		if !r.Done && !r.Read {
			out.Unread++
		}
	}
	nameOrgs(out.Rows, out.Orgs)
	together(out.Rows)
	return out, nil
}

// nameOrgs names the organization of each row that holds its identifier
// alone, as what this PC makes of an organization's does.
func nameOrgs(rows []inbox.Row, orgs []worktask.OrgRead) {
	names := map[string]string{}
	for _, o := range orgs {
		names[o.Org] = o.Name
	}
	for i := range rows {
		if rows[i].OrgName == "" {
			rows[i].OrgName = names[rows[i].Org]
		}
	}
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
	var mine, theirs, announced []string
	for _, id := range m.IDs {
		if inbox.OfAnnouncement(id) {
			announced = append(announced, id)
		} else if inbox.Own(id) {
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
	if len(announced) > 0 {
		// Nothing of such a row is asked, so its mark needs no read of it.
		change, err := s.change(m)
		if err == nil {
			err = s.marks.Set(ctx, announced, change)
		}
		if err != nil {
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

// change is what m sets on a row this PC keeps the marks of.
func (s *MyInboxService) change(m inbox.Marks) (inbox.Change, error) {
	change := inbox.Change{Read: m.Read, Done: m.Done}
	if m.Later != nil {
		var later time.Time
		if *m.Later != "" {
			var err error
			if later, err = time.Parse(time.RFC3339, *m.Later); err != nil {
				return inbox.Change{}, errorx.Wrap(err, "read the time to put the row off until",
					errorx.KindInvalidArgument)
			}
			if later.After(s.now().AddDate(1, 0, 0)) {
				return inbox.Change{}, errLaterFar
			}
		}
		change.Later = &later
	}
	return change, nil
}

func (s *MyInboxService) markOwn(ctx context.Context, ids []string, m inbox.Marks) error {
	change, err := s.change(m)
	if err != nil {
		return err
	}
	// What waits on this PC is marked whether the tasks have moved or not.
	if !s.move.Moved() && slices.ContainsFunc(ids, inbox.OfTask) {
		return worktask.ErrNotMoved
	}
	mine := s.ownRows(ctx)
	if mine.failed != nil {
		return mine.failed
	}
	if mine.locked != nil && slices.ContainsFunc(ids, inbox.OfTask) {
		return mine.locked
	}
	rows := mine.rows
	// A mail already read stays read where only another mark is set.
	read, mails, noticed := map[string]inbox.Mark{}, []string{}, []string{}
	for _, id := range ids {
		i := slices.IndexFunc(rows, func(r inbox.Row) bool { return r.ID == id })
		if i < 0 {
			return inbox.ErrUnknown
		}
		if m.Done != nil && *m.Done && (rows[i].Ask != nil || waits(rows[i])) {
			return inbox.ErrYourTurn
		}
		if rows[i].Kind == "mail" {
			read[id] = inbox.Mark{Read: rows[i].Read}
			mails = append(mails, rows[i].Of.ID)
		}
		if notice, ok := inbox.NoticeOf(id); ok {
			read[id] = inbox.Mark{Read: rows[i].Read}
			noticed = append(noticed, notice)
		}
	}
	if err := s.marks.Start(ctx, read); err != nil {
		return err
	}
	if m.Read != nil && *m.Read {
		for _, id := range mails {
			if err := s.waiting.Asked.MarkRead(ctx, id); err != nil {
				return err
			}
		}
		// The page's own count of what is unread follows.
		if len(noticed) > 0 {
			if err := s.pages.ReadNotices(ctx, participant.OwnerID, noticed, ""); err != nil {
				return err
			}
		}
	}
	return s.marks.Set(ctx, ids, change)
}
