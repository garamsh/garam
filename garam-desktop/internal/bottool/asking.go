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

// seen is what one call has asked, so that a list asks each but once.
type seen struct {
	// open is whether the bot runs with no sandbox, nil until asked.
	open *bool
	// anothers says of each item asked about whether it is another's task.
	anothers map[string]bool
}

// open says whether c's bot runs with no sandbox.
func (s *service) open(ctx context.Context, c Call) (bool, error) {
	if s.unisolated == nil {
		return false, nil
	}
	if c.seen != nil && c.seen.open != nil {
		return *c.seen.open, nil
	}
	open, err := s.unisolated(ctx, c.Bot)
	if err == nil && c.seen != nil {
		c.seen.open = &open
	}
	return open, err
}

// mayAsk says whether words of who reach a bot with no sandbox: its
// owner's and its own.
// askers are those chosen for the bot whose request what is being read
// was started for, none where it was not.
func mayAsk(c Call, askers []string, who string) bool {
	return who == participant.OwnerID || who == c.Bot || slices.Contains(askers, who)
}

// askersOf is AskersOf of the request ref for c's bot.
func (s *service) askersOf(ctx context.Context, c Call, ref string) ([]string, error) {
	return s.messages.AskersOf(ctx, c.Bot, ref)
}

// asks says whether p is a task that c's bot, which runs with no sandbox,
// may be given: one asked for by who may ask it, and handed on by none
// else since its owner last handed it on. A bot that gives one in the
// owner's chat gives it in the owner's name, so the name it was asked in
// does not do alone. A task is handed on by an assign, and by a change of
// its values that names a new assignee. Where the moves read hold no
// hand-over of the owner's and there were earlier ones, it cannot be
// told.
func asks(c Call, askers []string, p tasktool.Page) bool {
	if !mayAsk(c, askers, p.Task.RequestedBy.ID) {
		return false
	}
	for _, m := range slices.Backward(p.Moves) {
		if m.Move != tasktool.MoveAssign && (m.Move != moveChange || m.To == nil) {
			continue
		}
		if m.By.ID == participant.OwnerID {
			return true
		}
		if !mayAsk(c, askers, m.By.ID) {
			return false
		}
	}
	return !p.More
}

// moveChange is the record of a task's values written by something that is
// no move, which no tool of a task makes.
const moveChange = "change"

// personalTask is the task of this PC that id names, and false where it
// names none.
func (s *service) personalTask(ctx context.Context, c Call, id string) (tasktool.Page, bool, error) {
	page, err := s.coworks.PersonalTasks.As(c.Bot, "").Read(ctx, id)
	if errors.Is(err, cowork.ErrTask) || errorx.IsKind(err, errorx.KindNotFound) {
		return tasktool.Page{}, false, nil
	}
	return page, err == nil, err
}

// anothersTask says whether id is a task of this PC that c's bot, which
// runs with no sandbox, is not given. Of an isolated bot nothing is read.
func (s *service) anothersTask(ctx context.Context, c Call, id string) (bool, error) {
	if s.coworks.PersonalTasks == nil {
		return false, nil
	}
	if open, err := s.open(ctx, c); err != nil || !open {
		return false, err
	}
	if c.seen != nil {
		if anothers, ok := c.seen.anothers[id]; ok {
			return anothers, nil
		}
	}
	page, is, err := s.personalTask(ctx, c, id)
	if err != nil {
		return false, err
	}
	anothers := false
	if is {
		askers, err := s.askersOf(ctx, c, id)
		if err != nil {
			return false, err
		}
		anothers = !asks(c, askers, page)
	}
	if c.seen != nil {
		c.seen.anothers[id] = anothers
	}
	return anothers, nil
}

// notAnothers is errWaiting where id is a task that c's bot is not given.
func (s *service) notAnothers(ctx context.Context, c Call, id string) error {
	if anothers, err := s.anothersTask(ctx, c, id); err != nil {
		return err
	} else if anothers {
		return errWaiting
	}
	return nil
}

// shownTask is t, a task of this PC that a call of c's is answered with
// outside a read of it, as c's bot is given it.
func (s *service) shownTask(ctx context.Context, c Call, t tasktool.Task) (tasktool.Task, error) {
	if open, err := s.open(ctx, c); err != nil || !open {
		return t, err
	}
	instead, err := s.withheld(ctx, c, t.ID)
	if err != nil {
		return tasktool.Task{}, err
	}
	if instead != "" {
		t.Title, t.Last.Note = instead, ""
		return t, nil
	}
	askers, err := s.askersOf(ctx, c, t.ID)
	if err != nil {
		return tasktool.Task{}, err
	}
	return askedLast(c, askers, t), nil
}

// askedLast is t without a note another wrote with its last move.
func askedLast(c Call, askers []string, t tasktool.Task) tasktool.Task {
	if t.Last.Note != "" && !mayAsk(c, askers, t.Last.By.ID) {
		t.Last.Note = waiting
	}
	return t
}

// askedPage is p, a task that c's bot may be given, without what others
// wrote into it by its moves and questions.
func askedPage(c Call, askers []string, p tasktool.Page) tasktool.Page {
	for i, m := range p.Moves {
		if m.Note != "" && !mayAsk(c, askers, m.By.ID) {
			p.Moves[i].Note = waiting
		}
	}
	for i, q := range p.Questions {
		if !mayAsk(c, askers, q.By.ID) {
			p.Questions[i].Text, p.Questions[i].Buttons = waiting, nil
		}
		if a := q.Answer; a != nil && !mayAsk(c, askers, a.By.ID) {
			answer := *a
			answer.Label, answer.Words = waiting, ""
			p.Questions[i].Answer = &answer
		}
	}
	p.Task = askedLast(c, askers, p.Task)
	return p
}

// askedQuestions is questions of a page as c's bot, which runs with no
// sandbox, is given them.
func askedQuestions(c Call, askers []string, questions []tasktool.Question) []tasktool.Question {
	return askedPage(c, askers, tasktool.Page{Questions: questions}).Questions
}

// mayWrite is errWaiting where c's bot is not given the task of id, which
// it is about to write.
func (t markedTasks) mayWrite(ctx context.Context, id string) error {
	if t.limited {
		return nil
	}
	return t.service.notAnothers(ctx, t.call, id)
}
