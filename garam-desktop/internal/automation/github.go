package automation

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// DefaultDays and MaxDays are how long a GitHub automation waits, as
	// a bot's wait does (ADR-0450 decision 21).
	DefaultDays = 7
	MaxDays     = 30
	// unanswered is how long past its end one that GitHub does not answer
	// about is still asked about, as for a PC that has just woken.
	unanswered = 24 * time.Hour
)

// Why a GitHub automation ended without starting, in its status's Error.
const (
	ReasonExpired    = "githubExpired"
	ReasonUngiven    = "githubUngiven"
	ReasonUnreadable = "githubUnreadable"
	// ReasonInterrupted stands from when one is turned off to start until
	// the send is recorded: the app ended in between.
	ReasonInterrupted = "githubInterrupted"
)

var (
	// ErrGitHubDone is an event that has happened already, so that there
	// is nothing to wait for.
	ErrGitHubDone = errorx.NewWithCode(errorx.KindFailedPrecondition, "automation.github_done",
		"it is closed, merged or finished already: there is nothing to wait for", nil)
	// ErrNoGitHub is a GitHub automation on a PC that reads none.
	ErrNoGitHub = errorx.New(errorx.KindFailedPrecondition, "this PC cannot wait for GitHub")
)

// GitHub reads what starts a GitHub automation. githubwait.Service is
// it: the path and the sign-in of a bot's own wait, and only for a bot
// given the GitHub connector.
type GitHub interface {
	Look(ctx context.Context, bot string, target githubwait.Target, last githubwait.Reading) (githubwait.Reading, error)
}

// Watch implements Service.
func (s *service) Watch(g GitHub) { s.github.Store(&g) }

func (e GitHubEvent) target() githubwait.Target {
	return githubwait.Target{
		Repository: e.Repository, PullRequest: e.PullRequest, Ref: e.Ref,
		// A ref is its CI alone, so only a pull request says which.
		Checks: e.Checks && e.PullRequest != 0,
	}
}

func (e GitHubEvent) until(since time.Time) time.Time {
	return since.Add(time.Duration(e.Days) * 24 * time.Hour)
}

func (e GitHubEvent) normalized() (GitHubEvent, error) {
	if e.Ref != "" {
		e.Checks = true
	}
	if e.Days == 0 {
		e.Days = DefaultDays
	}
	if e.Days < 1 || e.Days > MaxDays {
		return GitHubEvent{}, errorx.New(errorx.KindInvalidArgument, "it waits from 1 to 30 days")
	}
	return e, e.target().Check()
}

// rearmed says whether to is a GitHub automation turned on anew, or
// waiting for something else or for another bot than from.
func rearmed(from, to Spec) bool {
	if to.GitHub == nil || !to.On {
		return false
	}
	return !from.On || from.GitHub == nil || *from.GitHub != *to.GitHub || from.Bot != to.Bot
}

// readable reads the event of a GitHub automation that is on, and
// refuses one that cannot be read or has happened.
func (s *service) readable(ctx context.Context, spec Spec) (githubwait.Reading, error) {
	if spec.GitHub == nil || !spec.On {
		return githubwait.Reading{}, nil
	}
	g := s.github.Load()
	if g == nil {
		return githubwait.Reading{}, ErrNoGitHub
	}
	read, err := (*g).Look(ctx, spec.Bot, spec.GitHub.target(), githubwait.Reading{})
	if err == nil && read.Done() {
		err = ErrGitHubDone
	}
	return read, err
}

// fireGitHub reads the event of r and, where it happened before r's end,
// turns r off and sends its instruction, once, however late it is read.
// One whose event came later or not by its end, or that can no longer be
// read, is turned off with why and sends nothing.
func (s *service) fireGitHub(ctx context.Context, r Resource) error {
	g := s.github.Load()
	if g == nil {
		return nil
	}
	read, err := (*g).Look(ctx, r.Spec.Bot, r.Spec.GitHub.target(), r.Read)
	end := r.Spec.GitHub.until(r.Since)
	past := !s.now().Before(end)
	switch {
	case errors.Is(err, githubwait.ErrStopped):
		return nil
	case errors.Is(err, githubwait.ErrUngiven):
		return s.give(ctx, r, ReasonUngiven)
	case errors.Is(err, githubwait.ErrUnreadable):
		return s.give(ctx, r, ReasonUnreadable)
	case errors.Is(err, githubwait.ErrLater):
		if s.now().After(end.Add(unanswered)) {
			return s.give(ctx, r, ReasonExpired)
		}
		return nil
	case err != nil:
		return err
	case !read.Done() && past:
		return s.give(ctx, r, ReasonExpired)
	case !read.Done():
		if read == r.Read {
			return nil
		}
		_, err := s.repository.Update(ctx, r.ID, func(now *Resource) bool {
			now.Read = read
			return armedAs(*now, r)
		})
		return gone(err)
	}
	// One with no time of its own counts as happening as it is read.
	happened := read.Ended
	if happened.IsZero() {
		happened = s.now()
	}
	if happened.After(end) {
		return s.give(ctx, r, ReasonExpired)
	}
	// It is turned off only where the send can be tried: one whose bot
	// has yet to start on its key, or whose bot cannot be read now, stays
	// on and is read again.
	if waits, err := s.waitsForKey(ctx, r.Spec.Bot); err != nil || waits {
		return err
	}
	if _, err := s.engines.LacksModel(ctx, r.Spec.Bot); err != nil {
		return errorx.Wrap(err, "read whether the bot's key allows its model")
	}
	claimed := false
	sent, err := s.repository.Update(ctx, r.ID, func(now *Resource) bool {
		claimed = armedAs(*now, r)
		if claimed {
			now.Spec.On, now.Read, now.Status.Error = false, read, ReasonInterrupted
		}
		return claimed
	})
	if err != nil || !claimed {
		return gone(err)
	}
	if err := s.send(ctx, sent); !errors.Is(err, message.ErrStopped) {
		return err
	}
	// The switch was turned on since Fire read it, so it stays on.
	_, err = s.repository.Update(ctx, r.ID, func(now *Resource) bool {
		if now.Spec.On || !now.Since.Equal(r.Since) {
			return false
		}
		now.Spec.On, now.Status.Error = true, ""
		return true
	})
	return gone(err)
}

// armedAs says whether now still waits for what listed waited for.
func armedAs(now, listed Resource) bool {
	return now.Spec.On && now.Since.Equal(listed.Since) && now.Spec.GitHub != nil &&
		*now.Spec.GitHub == *listed.Spec.GitHub && now.Spec.Bot == listed.Spec.Bot
}

// give turns r off with why it will not start.
func (s *service) give(ctx context.Context, r Resource, reason string) error {
	_, err := s.repository.Update(ctx, r.ID, func(now *Resource) bool {
		if !armedAs(*now, r) {
			return false
		}
		now.Spec.On, now.Status.Error = false, reason
		return true
	})
	return gone(err)
}

// gone is err, and nil for an automation removed meanwhile.
func gone(err error) error {
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	return err
}
