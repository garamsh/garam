package personaltask

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// ErrUnknownComment refuses the ID of a comment the task holds none of.
var ErrUnknownComment = errorx.NewWithCode(errorx.KindNotFound, "task.unknown",
	"there is no such comment", nil)

// errAsItStands leaves a task unwritten.
var errAsItStands = errors.New("the task stands as it is")

// Comment adds who's comment to the task, under an ID its writer drew:
// one sent again is the same comment and is added once.
func (s *Store) Comment(ctx context.Context, id, who, comment, body string) (Task, error) {
	if !validID.MatchString(comment) {
		return Task{}, ErrID
	}
	return s.Change(ctx, id, 0, func(t *Task) error {
		if held := t.comment(comment); held >= 0 {
			if t.Comments[held].By != who {
				return task.ErrCommentAuthor
			}
			return errAsItStands
		}
		if len(t.Comments) >= task.MaxComments {
			return task.ErrComments
		}
		if err := task.CheckComment(body, t.In); err != nil {
			return err
		}
		t.Comments = append(t.Comments, Comment{ID: comment, By: who, Body: body, At: s.now().UTC()})
		return nil
	})
}

// EditComment changes a comment, which is its writer's alone to do.
func (s *Store) EditComment(ctx context.Context, id, who, comment, body string) (Task, error) {
	return s.Change(ctx, id, 0, func(t *Task) error {
		held := t.comment(comment)
		if held < 0 {
			return ErrUnknownComment
		}
		if t.Comments[held].By != who {
			return task.ErrCommentAuthor
		}
		if err := task.CheckComment(body, t.In); err != nil {
			return err
		}
		at := s.now().UTC()
		t.Comments[held].Body, t.Comments[held].EditedAt = body, &at
		return nil
	})
}

// DeleteComment removes a comment, for its writer or whoever asked for
// the task.
func (s *Store) DeleteComment(ctx context.Context, id, who, comment string) (Task, error) {
	return s.Change(ctx, id, 0, func(t *Task) error {
		held := t.comment(comment)
		if held < 0 {
			return ErrUnknownComment
		}
		if !t.Rules().DeletesComment(who, t.Comments[held].By) {
			return task.ErrCommentAuthor
		}
		t.Comments = slices.Delete(t.Comments, held, held+1)
		return nil
	})
}

func (t Task) comment(id string) int {
	return slices.IndexFunc(t.Comments, func(c Comment) bool { return c.ID == id })
}

// In reports whether who is in the task: a party to it, a reader of it
// or one a question of it asked.
func (t Task) In(who string) bool {
	return slices.Contains(t.Rules().Parties(), who) || slices.Contains(t.Readers, who) ||
		slices.ContainsFunc(t.Questions, func(q Question) bool { return q.To == who })
}
