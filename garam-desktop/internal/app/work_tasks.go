package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
)

// OrgWorkTasks is the organizations' tasks by garam's task operations.
// account.Client is it.
type OrgWorkTasks interface {
	OrgWorkList(ctx context.Context, only string, done bool) (worktask.List, error)
	OrgWorkTask(ctx context.Context, org, id string) (worktask.Detail, error)
	OrgWorkCreate(ctx context.Context, org string, d worktask.Draft) (worktask.Task, error)
	OrgWorkPageLines(ctx context.Context, org, page string) ([]worktask.PageLine, error)
	OrgWorkMove(ctx context.Context, org, id string, d worktask.MoveDraft) (worktask.Task, error)
	OrgWorkSetDue(ctx context.Context, org, id, due string, version int) (worktask.Task, error)
	OrgWorkAnswer(ctx context.Context, org, id, question string, d worktask.AnswerDraft) (worktask.Task, error)
	OrgWorkWithdraw(ctx context.Context, org, id, question string) (worktask.Task, error)
	OrgWorkChange(ctx context.Context, org, id string, title, text *string, version int) (worktask.Task, error)
	OrgWorkUnlink(ctx context.Context, org, id, link string, version int) (worktask.Task, error)
	OrgWorkEditComment(ctx context.Context, org, id, comment, body string) error
	OrgWorkDeleteComment(ctx context.Context, org, id, comment string) error
	OrgWorkComment(ctx context.Context, org, id, comment, body string) error
	OrgWorkDelete(ctx context.Context, org, id string) error
	OrgWorkLink(ctx context.Context, org, id, link string, version int) (worktask.Task, error)
	OrgWorkGive(ctx context.Context, org, id, errand, bot, over string) (worktask.Task, error)
	OrgWorkShare(ctx context.Context, org, id, link, assignee string) error
	OrgWorkTakeBack(ctx context.Context, org, id string) error
	OrgWorkLinking(ctx context.Context, org, page string) ([]worktask.Task, error)
	OrgWorkByIDs(ctx context.Context, org string, ids []string) ([]worktask.Task, error)
}

// WorkTaskService is the tasks of both spaces by what replaces the
// pages that were tasks (ADR-0475): an empty space is the person's own,
// whose ID is empty, and any other an organization's slug.
// CoworkTaskService is the same over the pages, and no space's task is
// written by both.
type WorkTaskService struct {
	own  worktask.Personal
	orgs OrgWorkTasks
	move PersonalMove
	// errands runs this PC's, and is nil where it runs none.
	errands Errands
	// names is what a signed-in owner is called, and nil where nobody
	// signs in.
	names *OwnName
}

// PersonalMove is how far the personal tasks' move off the pages is.
// TaskMoving is it.
type PersonalMove interface {
	// Moved says the personal tasks have left the pages.
	Moved() bool
	Left() (unmoved, unopened []string)
}

// WorkTaskOption sets what a WorkTaskService may be without.
type WorkTaskOption func(*WorkTaskService)

// WithWorkErrands has an errand just given to a bot of this PC taken at
// once, rather than at garam's next answer.
func WithWorkErrands(errands Errands) WorkTaskOption {
	return func(s *WorkTaskService) { s.errands = errands }
}

// WithOwnName has the owner called by the name they are signed in under.
func WithOwnName(names *OwnName) WorkTaskOption {
	return func(s *WorkTaskService) { s.names = names }
}

// NewWorkTaskService returns the service. It answers no personal task
// until move says they have moved.
func NewWorkTaskService(
	own worktask.Personal, orgs OrgWorkTasks, move PersonalMove, opts ...WorkTaskOption,
) *WorkTaskService {
	s := &WorkTaskService{own: own, orgs: orgs, move: move}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ofRecords runs a call on the personal tasks.
func ofRecords[T any](s *WorkTaskService, call func() (T, error)) (T, error) {
	var none T
	if !s.move.Moved() {
		return none, worktask.ErrNotMoved
	}
	out, err := call()
	if err != nil {
		return none, refusedOwn(err)
	}
	return out, nil
}

// List answers the open or the done tasks that name the person, of
// every space. Where one part cannot be read it answers the other and
// says so.
func (s *WorkTaskService) List(ctx context.Context, done bool) (worktask.List, error) {
	out := worktask.List{Tasks: []worktask.Task{}, Orgs: []worktask.OrgRead{}, Moving: !s.move.Moved()}
	out.Locked = page.IsLocked(s.own.Store.Locked())
	if !out.Moving && !out.Locked {
		own, unopened, err := s.own.List(ctx, done)
		switch {
		case page.IsLocked(err):
			out.Locked = true
		case err != nil:
			slog.WarnContext(ctx, "the personal tasks were not listed", "error", err)
			out.PCUnread = true
		}
		out.Tasks = append(out.Tasks, own...)
		unmoved, _ := s.move.Left()
		// A record that does not open fails its page's move too.
		lacking := slices.Concat(unmoved, unopened)
		slices.Sort(lacking)
		out.Unopened = len(slices.Compact(lacking))
	}
	waiting, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	orgs, err := s.orgs.OrgWorkList(waiting, "", done)
	out.OrgsUnread = orgsUnread(err)
	if err == nil {
		out.Tasks = append(out.Tasks, orgs.Tasks...)
		out.Orgs, out.More = append(out.Orgs, orgs.Orgs...), orgs.More
	}
	worktask.Sort(out.Tasks, done)
	return out, nil
}

// OwnName is what the owner is called where that is not this PC's
// account's name, for the list of whom a task of theirs may go to.
func (s *WorkTaskService) OwnName(ctx context.Context) string {
	if s.names == nil {
		return ""
	}
	return s.names.Nickname(ctx)
}

// FromChat answers the personal tasks made from a message of a chat,
// which is how their cards are found again. It asks garam nothing.
func (s *WorkTaskService) FromChat(ctx context.Context) ([]worktask.Task, error) {
	out := []worktask.Task{}
	if !s.move.Moved() || page.IsLocked(s.own.Store.Locked()) {
		return out, nil
	}
	for _, done := range []bool{false, true} {
		own, _, err := s.own.List(ctx, done)
		if err != nil {
			return nil, refusedOwn(err)
		}
		for _, t := range own {
			if strings.HasPrefix(t.Origin, "chat/") {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// Task answers one task with what happened to it.
func (s *WorkTaskService) Task(ctx context.Context, space, id string) (worktask.Detail, error) {
	if space != "" {
		return s.orgs.OrgWorkTask(ctx, space, id)
	}
	return ofRecords(s, func() (worktask.Detail, error) { return s.own.Task(ctx, id) })
}

// Create makes a task.
func (s *WorkTaskService) Create(ctx context.Context, space string, d worktask.Draft) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkCreate(ctx, space, d)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Create(ctx, d) })
}

// PageLines answers the lines of the tasks made in an organization's
// page. A person's own page has none (ADR-0521).
func (s *WorkTaskService) PageLines(ctx context.Context, org, page string) ([]worktask.PageLine, error) {
	if org == "" {
		return []worktask.PageLine{}, nil
	}
	return s.orgs.OrgWorkPageLines(ctx, org, page)
}

// Move makes one move on a task.
func (s *WorkTaskService) Move(ctx context.Context, space, id string, d worktask.MoveDraft) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkMove(ctx, space, id, d)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Move(ctx, id, d) })
}

// SetDue sets the day a task is due, over the version of it the person
// read. An empty due takes it off.
func (s *WorkTaskService) SetDue(ctx context.Context, space, id, due string, version int) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkSetDue(ctx, space, id, due, version)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.SetDue(ctx, id, due, version) })
}

// Answer answers a question of a task.
func (s *WorkTaskService) Answer(
	ctx context.Context, space, id, question string, d worktask.AnswerDraft,
) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkAnswer(ctx, space, id, question, d)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Answer(ctx, id, question, d) })
}

// Withdraw takes back a question the person asked.
func (s *WorkTaskService) Withdraw(ctx context.Context, space, id, question string) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkWithdraw(ctx, space, id, question)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Withdraw(ctx, id, question) })
}

// Comment writes the person's comment on a task, under the ID the page
// made for it.
func (s *WorkTaskService) Comment(ctx context.Context, space, id, comment, body string) error {
	if space != "" {
		return s.orgs.OrgWorkComment(ctx, space, id, comment, body)
	}
	_, err := ofRecords(s, func() (struct{}, error) { return struct{}{}, s.own.Comment(ctx, id, comment, body) })
	return err
}

// Change rewrites the title or the text of a task, over the version of
// it the person read. A null one stays.
func (s *WorkTaskService) Change(
	ctx context.Context, space, id string, title, text *string, version int,
) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkChange(ctx, space, id, title, text, version)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Change(ctx, id, title, text, version) })
}

// Unlink takes a link off a task.
func (s *WorkTaskService) Unlink(ctx context.Context, space, id, link string, version int) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkUnlink(ctx, space, id, link, version)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Unlink(ctx, id, link, version) })
}

// EditComment changes a comment of the person's on a task.
func (s *WorkTaskService) EditComment(ctx context.Context, space, id, comment, body string) error {
	if space != "" {
		return s.orgs.OrgWorkEditComment(ctx, space, id, comment, body)
	}
	_, err := ofRecords(s, func() (struct{}, error) { return struct{}{}, s.own.EditComment(ctx, id, comment, body) })
	return err
}

// DeleteComment deletes a comment from a task.
func (s *WorkTaskService) DeleteComment(ctx context.Context, space, id, comment string) error {
	if space != "" {
		return s.orgs.OrgWorkDeleteComment(ctx, space, id, comment)
	}
	_, err := ofRecords(s, func() (struct{}, error) { return struct{}{}, s.own.DeleteComment(ctx, id, comment) })
	return err
}

// Delete deletes a task for good. The four calls below are of an
// organization's task alone.
func (s *WorkTaskService) Delete(ctx context.Context, space, id string) error {
	if space != "" {
		return s.orgs.OrgWorkDelete(ctx, space, id)
	}
	_, err := ofRecords(s, func() (struct{}, error) { return struct{}{}, s.own.Delete(ctx, id) })
	return err
}

// Link links a page to a task, over the version of it the person read.
func (s *WorkTaskService) Link(ctx context.Context, org, id, link string, version int) (worktask.Task, error) {
	return s.orgs.OrgWorkLink(ctx, org, id, link, version)
}

// Give has a bot of the person's do a task assigned to them.
func (s *WorkTaskService) Give(ctx context.Context, org, id, errand, bot, over string) (worktask.Task, error) {
	t, err := s.orgs.OrgWorkGive(ctx, org, id, errand, bot, over)
	if err == nil && s.errands != nil {
		s.errands.Touch()
	}
	return t, err
}

// TakeBack takes a task back from the person's bot.
func (s *WorkTaskService) TakeBack(ctx context.Context, org, id string) error {
	err := s.orgs.OrgWorkTakeBack(ctx, org, id)
	if err == nil && s.errands != nil {
		s.errands.Touch()
	}
	return err
}

// Share lets a task's assignee, the one shown to the person, edit one
// page the task links.
func (s *WorkTaskService) Share(ctx context.Context, org, id, link, assignee string) error {
	return s.orgs.OrgWorkShare(ctx, org, id, link, assignee)
}
