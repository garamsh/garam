package message

import (
	"context"
	"errors"

	"github.com/garamsh/garam/lib/errorx"
)

// RunStart is what a turn is as it begins.
type RunStart struct {
	// Lane is the side Bot whose turn it is, which works beside the bot's
	// own turn, and empty for a turn of the bot itself.
	Lane string
	// ByPerson says the owner themselves sent its words in the chat.
	ByPerson bool
	// Outside says it holds outside words.
	Outside bool
	// Given says it is of given work, whose run began before the turn was
	// made and is never begun for it.
	Given bool
	// SplitFrom is garam's run of given work that this turn's run is split
	// from, empty for none (ADR-0505 decision 22).
	SplitFrom string
}

// Runs tells garam of the turns of a bot that acts in an organization
// (ADR-0481). Both calls do nothing for any other bot, and for one
// whose garam is from before.
type Runs interface {
	// Begin has garam begin the run of bot's turn, and answers nil of one
	// it began before. It is ErrRunAsked where garam has not answered yet
	// and is not to be waited for, and the same is asked again later. It
	// is ErrRunWaits or ErrRunSignedOut where garam cannot be asked now,
	// and ErrRunRefused or ErrRunStopped where the turn is not to begin.
	Begin(ctx context.Context, bot, turn string, start RunStart) error
	// Outside tells garam that outside words are about to come into the
	// turn. Where it fails they may not.
	Outside(ctx context.Context, bot, turn string) error
}

// RunTurns says how turns stand and stops them, as the runs of this PC's
// bots are read and stopped by.
type RunTurns interface {
	WorksOf(ctx context.Context, turns []string) ([]Work, error)
	StopWork(ctx context.Context, turn string) error
}

// WithRuns has each turn begin with garam's word, asked of r.
func WithRuns(r Runs) Option {
	return func(s *service) { s.runs = r }
}

// WithTold has a turn that begins open with what told says of it, which
// is garam's and not the sender's. Empty says nothing.
func WithTold(told func(bot, turn string) string) Option {
	return func(s *service) { s.told = told }
}

// telling is content with what the bot is told as its turn begins. One
// near the longest a task takes goes without it.
func (s *service) telling(bot, turn, content string) string {
	if s.told == nil {
		return content
	}
	said := s.told(bot, turn)
	if said == "" || !s.bots.Fits(said+"\n\n"+content) {
		return content
	}
	return said + "\n\n" + content
}

// The errors of Runs.
var (
	ErrRunAsked     = errorx.New(errorx.KindUnavailable, "garam was asked whether the bot may begin and has not answered yet")
	ErrRunWaits     = errorx.New(errorx.KindUnavailable, "garam cannot be asked now whether the bot may begin")
	ErrRunSignedOut = errorx.New(errorx.KindUnauthenticated, "the bot acts in an organization, and nobody is signed in to garam")
	ErrRunRefused   = errorx.New(errorx.KindPermissionDenied, "garam did not let the bot begin")
	ErrRunStopped   = errorx.New(errorx.KindFailedPrecondition, "the bot was stopped at garam")
)

// begins asks garam to begin the run of task. It answers false where the
// task is not to be given now: it waits, or has ended.
func (s *service) begins(ctx context.Context, task Task) (bool, error) {
	if s.runs == nil {
		return true, nil
	}
	m := task.Message
	err := s.runs.Begin(ctx, task.Bot, m.ID, RunStart{
		ByPerson:  m.turnOfChat() && m.Own && !m.Pressed,
		Outside:   task.Sends().Outside() || m.Outside != "",
		Given:     m.given() != nil && m.byWorkers() == nil,
		SplitFrom: m.splitFrom(),
	})
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrRunAsked):
		return false, nil
	case errors.Is(err, ErrRunSignedOut):
		return false, s.waitFor(ctx, task, ReasonOrganizationSignedOut)
	case errors.Is(err, ErrRunWaits):
		return false, s.waitFor(ctx, task, ReasonOrganizationUnreached)
	case errors.Is(err, ErrRunStopped):
		return false, s.notRun(ctx, m.ID, ReasonOrganizationStopped)
	case errors.Is(err, ErrRunRefused):
		return false, s.notRun(ctx, m.ID, ReasonOrganizationRefused)
	}
	return false, err
}

// waitFor keeps why task is not given yet.
func (s *service) waitFor(ctx context.Context, task Task, reason string) error {
	if task.Reason == reason {
		return nil
	}
	return s.repository.Reason(ctx, task.Message.ID, reason)
}
