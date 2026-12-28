package bottool

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// A bot that runs with no sandbox is not read out what may not wake it
// (ADR-0451 decision 12): else it would wake for a due time, find the
// words and act on them. In every turn, the owner's among them, it is
// given no message or task of another bot and nothing marked as outside.
// No bot is one the owner chose to ask it yet.

// waiting stands where such words would.
const waiting = "[Something waits for your owner. You are not given it.]"

// errWaiting is a read of them, or a write to a task that is one.
var errWaiting = errorx.New(errorx.KindPermissionDenied,
	"something waits for your owner, and you are not given it")

// open says whether c's bot runs with no sandbox.
func (s *service) open(ctx context.Context, c Call) (bool, error) {
	if s.unisolated == nil {
		return false, nil
	}
	return s.unisolated(ctx, c.Bot)
}

// mayAsk says whether words of who reach a bot with no sandbox: its
// owner's and its own.
func mayAsk(c Call, who string) bool { return who == participant.OwnerID || who == c.Bot }

// asks says whether p is a task that c's bot, which runs with no sandbox,
// may be given: one asked for, and last handed on, by who may ask it. A
// bot that gives one in the owner's chat gives it in the owner's name, so
// the name it was asked in does not do alone. Where the moves read hold no
// hand-over and there were earlier ones, it cannot be told.
func asks(c Call, p tasktool.Page) bool {
	if !mayAsk(c, p.Task.RequestedBy.ID) {
		return false
	}
	for _, m := range slices.Backward(p.Moves) {
		if m.Move == tasktool.MoveAssign {
			return mayAsk(c, m.By.ID)
		}
	}
	return !p.More
}

// personalTask is the task of this PC that id names, and false where it
// names none.
func (s *service) personalTask(ctx context.Context, c Call, id string) (tasktool.Page, bool, error) {
	if s.coworks.PersonalTasks == nil {
		return tasktool.Page{}, false, nil
	}
	page, err := s.coworks.PersonalTasks.As(c.Bot, "").Read(ctx, id)
	if errors.Is(err, cowork.ErrTask) || errorx.IsKind(err, errorx.KindNotFound) {
		return tasktool.Page{}, false, nil
	}
	return page, err == nil, err
}

// anothersTask says whether id is a task of this PC that c's bot, which
// runs with no sandbox, is not given.
func (s *service) anothersTask(ctx context.Context, c Call, id string) (bool, error) {
	page, is, err := s.personalTask(ctx, c, id)
	if err != nil || !is || asks(c, page) {
		return false, err
	}
	// The daemon is asked only of a task that it would hide.
	return s.open(ctx, c)
}

// askedLast is t without a note another wrote with its last move.
func askedLast(c Call, t tasktool.Task) tasktool.Task {
	if t.Last.Note != "" && !mayAsk(c, t.Last.By.ID) {
		t.Last.Note = waiting
	}
	return t
}

// askedPage is p, a task that c's bot may be given, without what others
// wrote into it by its moves and questions.
func askedPage(c Call, p tasktool.Page) tasktool.Page {
	for i, m := range p.Moves {
		if m.Note != "" && !mayAsk(c, m.By.ID) {
			p.Moves[i].Note = waiting
		}
	}
	for i, q := range p.Questions {
		if !mayAsk(c, q.By.ID) {
			p.Questions[i].Text, p.Questions[i].Buttons = waiting, nil
		}
		if a := q.Answer; a != nil && !mayAsk(c, a.By.ID) {
			answer := *a
			answer.Label, answer.Words = waiting, ""
			p.Questions[i].Answer = &answer
		}
	}
	p.Task = askedLast(c, p.Task)
	return p
}

// mayWrite is errWaiting where c's bot is not given the task of id, which
// it is about to write.
func (t markedTasks) mayWrite(ctx context.Context, id string) error {
	if t.limited {
		return nil
	}
	if anothers, err := t.service.anothersTask(ctx, t.call, id); err != nil {
		return err
	} else if anothers {
		return errWaiting
	}
	return nil
}
