package app

import (
	"context"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
)

// OrgWorkTasks is the organizations' tasks by garam's task operations.
// account.Client is it.
type OrgWorkTasks interface {
	OrgWorkList(ctx context.Context, only string, done bool) (worktask.List, error)
	OrgWorkTask(ctx context.Context, org, id string) (worktask.Detail, error)
	OrgWorkCreate(ctx context.Context, org string, d worktask.Draft) (worktask.Task, error)
	OrgWorkMove(ctx context.Context, org, id string, d worktask.MoveDraft) (worktask.Task, error)
	OrgWorkAnswer(ctx context.Context, org, id, question string, d worktask.AnswerDraft) (worktask.Task, error)
	OrgWorkWithdraw(ctx context.Context, org, id, question string) (worktask.Task, error)
	OrgWorkComment(ctx context.Context, org, id, comment, body string) error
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
}

// PersonalMove is how far the personal tasks' move off the pages is.
// TaskMoving is it.
type PersonalMove interface {
	// Moved says the personal tasks have left the pages.
	Moved() bool
	Left() (unmoved, unopened []string)
}

// NewWorkTaskService returns the service. It answers no personal task
// until move says they have moved.
func NewWorkTaskService(own worktask.Personal, orgs OrgWorkTasks, move PersonalMove) *WorkTaskService {
	return &WorkTaskService{own: own, orgs: orgs, move: move}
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

// Move makes one move on a task.
func (s *WorkTaskService) Move(ctx context.Context, space, id string, d worktask.MoveDraft) (worktask.Task, error) {
	if space != "" {
		return s.orgs.OrgWorkMove(ctx, space, id, d)
	}
	return ofRecords(s, func() (worktask.Task, error) { return s.own.Move(ctx, id, d) })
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
