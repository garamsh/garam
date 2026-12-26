package registeredbot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"

	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Request(ctx context.Context, org string, o Offer) (Registration, error) {
	o, err := validOffer(o)
	if err != nil {
		return Registration{}, err
	}
	remote, err := s.platform.Request(ctx, org, o)
	if err != nil {
		return Registration{}, err
	}
	r := s.kept(org, remote, o.SOUL)
	r.Isolation, r.WorkspaceKind = o.Isolation, o.WorkspaceKind
	return r, s.repository.Add(ctx, r)
}

// alone waits until no other Sync, End or Leave runs, or ctx ends, and
// answers the function that lets the next one run. Each reads a
// registration, asks the organization and saves what it read changed,
// so one beside another would write back a registration the other ended.
func (s *service) alone(ctx context.Context) (func(), error) {
	select {
	case s.turn <- struct{}{}:
		return func() { <-s.turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *service) Sync(ctx context.Context) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	failed := s.withhold(ctx)
	all, err := s.repository.List(ctx)
	if err != nil {
		return errors.Join(failed, err)
	}
	failed = errors.Join(failed, s.keepSandboxed(ctx, all))
	for _, r := range all {
		if r.State == StateEnded {
			// An end whose clean-up did not finish is finished again. Only
			// a seat that answers the bot is in it brings it back.
			if !r.Disconnected {
				if err := s.finish(ctx, r); err != nil {
					failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("disconnect the bot %q", r.Name)))
				} else {
					// The owner is told once the bot is cut off, which the
					// end that began the clean-up could not say.
					s.hub.Ended(ctx, r.Organization, r.Name)
				}
			}
		}
	}
	claimed, err := s.syncSeats(ctx)
	failed = errors.Join(failed, err)
	if all, err = s.repository.List(ctx); err != nil {
		return errors.Join(failed, err)
	}
	for _, r := range all {
		// A registration a seat speaks for, or once did, is not read by
		// the routes of before: a seat list that cannot be read leaves it
		// as it is.
		if r.Seat != "" || claimed[r.ID] {
			continue
		}
		if r.State == StateEnded {
			if r.Aside && r.Disconnected {
				if err := s.comeBack(ctx, r); err != nil {
					failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("connect the registered bot %q again", r.Name)))
				}
			}
			continue
		}
		if err := s.sync(ctx, r); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("sync the registered bot %q", r.Name)))
		}
	}
	return errors.Join(failed, s.bringMemories(ctx))
}

// sync follows what the organization says of r. Only an answer that
// names r and a state it can be in changes anything: a failure of any
// kind, not found included, leaves r as it is, since a server that
// cannot be read, or reads another account, says so the same way.
func (s *service) sync(ctx context.Context, r Registration) error {
	remote, err := s.platform.Get(ctx, r.Organization, r.Slug)
	if err != nil {
		return err
	}
	if remote.Slug != r.Slug {
		return errorx.New(errorx.KindUnavailable, "the organization answered for another registration")
	}
	switch remote.State {
	case StateEnded:
		return s.unlink(ctx, r)
	case StateActive:
		return s.activate(ctx, r, remote)
	case StateRequested:
		if r.State != StateRequested || r.Bot != "" {
			return nil
		}
		r.SoulVersion = remote.SoulVersion
		return s.repository.Save(ctx, r)
	}
	return errorx.New(errorx.KindUnavailable, fmt.Sprintf("the organization answered the state %q", remote.State))
}

// comeBack connects again a registration set aside, once garam answers
// it active with its SOUL, which it answers to the owner alone: the
// account signed in may be another member's. A read that fails says that
// this account cannot read it, so nothing changes and nothing is
// reported.
func (s *service) comeBack(ctx context.Context, r Registration) error {
	remote, err := s.platform.Get(ctx, r.Organization, r.Slug)
	if err != nil || remote.Slug != r.Slug {
		return nil
	}
	switch {
	case remote.State == StateEnded:
		r.Aside = false
		return s.repository.Save(ctx, r)
	case remote.State != StateActive || remote.SOUL == "":
		return nil
	}
	r.State, r.EndedAt, r.Disconnected, r.Halted, r.Aside = StateRequested, time.Time{}, false, false, false
	if err := s.repository.Save(ctx, r); err != nil {
		return err
	}
	return s.activate(ctx, r, remote)
}

// tell tells the organization what of the bot changed on this PC since
// it was last told: how it is isolated, which AI it runs on and how it is
// drawn. A bot runs on a member's PC, which does not change, so that is all
// there is to tell. One that cannot be told does not keep the others back.
func (s *service) tell(ctx context.Context, r Registration, remote Remote) error {
	if r.Bot == "" || r.State != StateActive || r.Paused != "" {
		return nil
	}
	isolated := s.isolate(ctx, &r)
	told := s.tellAI(ctx, &r, remote)
	return errors.Join(isolated, told, s.tellLook(ctx, &r))
}

func (s *service) isolate(ctx context.Context, r *Registration) error {
	now, err := s.hub.Isolation(ctx, r.Bot)
	if err != nil {
		return err
	}
	if now == r.Isolation {
		return nil
	}
	if err := s.platform.SetIsolation(ctx, r.Organization, r.Slug, now); err != nil {
		return err
	}
	r.Isolation = now
	return s.repository.Save(ctx, *r)
}

// tellAI leaves an organization whose server takes no AI yet untold,
// which is no failure: the next Sync tells it once the server does. Of a
// bot that is not on this PC it keeps what the organization answers.
func (s *service) tellAI(ctx context.Context, r *Registration, remote Remote) error {
	now, err := s.hub.AI(ctx, r.Bot)
	if err != nil {
		return err
	}
	if now.Engine == "" {
		if remote.AI.Engine == "" || (remote.AI == r.AI && remote.AIToldAt.Equal(r.AIToldAt)) {
			return nil
		}
		r.AI, r.AIToldAt = remote.AI, remote.AIToldAt
		return s.repository.Save(ctx, *r)
	}
	if now == r.AI {
		return nil
	}
	told, err := s.platform.SetAI(ctx, r.Organization, r.Slug, now)
	if errors.Is(err, ErrUntold) {
		return nil
	}
	if err != nil {
		return err
	}
	r.AI, r.AIToldAt = now, told
	return s.repository.Save(ctx, *r)
}

// tellLook tells the organization the look this PC draws the bot with:
// that of the owner's bot it is shown as one with, or its own.
func (s *service) tellLook(ctx context.Context, r *Registration) error {
	var now participant.Drawn
	for _, bot := range []string{r.Personal, r.Bot} {
		if bot == "" || now != (participant.Drawn{}) {
			continue
		}
		var err error
		if now, err = s.hub.Look(ctx, bot); err != nil {
			return err
		}
	}
	if now == (participant.Drawn{}) || now == r.Look {
		return nil
	}
	err := s.platform.SetLook(ctx, r.Organization, r.Slug, now)
	if errors.Is(err, ErrUntold) {
		return nil
	}
	if err != nil {
		return err
	}
	r.Look = now
	return s.repository.Save(ctx, *r)
}

// activate makes what an accepted registration lacks, in an order that
// a failure, or a stop between two steps, repeats from: the bot, kept at
// once and not yet active, then its containment, which makes the
// registration active, then its tag. A bot kept and not yet contained
// holds a registration that is not active, so it is served what a
// registered bot is and opens nothing, and the next Sync contains it:
// it takes no task with nothing the organization decided on, and a bot
// that could not be contained is not left as one that is none of an
// organization's.
func (s *service) activate(ctx context.Context, r Registration, remote Remote) error {
	r.SoulVersion = remote.SoulVersion
	if remote.SOUL != "" {
		r.SOUL = remote.SOUL
	}
	if r.Bot == "" {
		bot, err := s.hub.CreateBot(ctx, r.Name, r.SOUL, r.WorkspaceKind)
		if err != nil {
			return err
		}
		r.Bot = bot
		if err := s.repository.Save(ctx, r); err != nil {
			return errors.Join(err, s.hub.Remove(ctx, bot))
		}
	}
	if r.State != StateActive {
		if err := s.hub.Contain(ctx, r.Bot); err != nil {
			return err
		}
		r.State = StateActive
		if err := s.repository.Save(ctx, r); err != nil {
			return err
		}
	}
	if err := s.hub.Tag(ctx, r.Organization, r.Bot); err != nil {
		return err
	}
	if err := s.repository.Save(ctx, r); err != nil {
		return err
	}
	return s.tell(ctx, r, remote)
}

// unlink ends the registration on this PC. The state goes first, so the
// bot has no standing with the organization at once. Then what the
// organization gave it goes, and the bot stays, paused, with its memory,
// files and its owner's chats, for its owner to go on with or delete.
// A step that fails is repeated by the next Sync.
func (s *service) unlink(ctx context.Context, r Registration) error {
	r.State, r.EndedAt = StateEnded, s.now().UTC()
	r.Disconnected = r.Bot == ""
	if err := s.repository.Save(ctx, r); err != nil {
		return err
	}
	if err := s.finish(ctx, r); err != nil {
		return err
	}
	s.hub.Ended(ctx, r.Organization, r.Name)
	return nil
}

// finish cuts an ended registration's bot off from the organization.
// The bot is stopped once and no more, so that one its owner started
// again is left running while a later step is repeated. Each of the
// others answers nothing when it was done already.
func (s *service) finish(ctx context.Context, r Registration) error {
	if r.Bot != "" {
		if !r.Halted {
			if err := s.hub.Halt(ctx, r.Bot); err != nil {
				return err
			}
			r.Halted = true
			if err := s.repository.Save(ctx, r); err != nil {
				return err
			}
		}
		if err := s.hub.Untag(ctx, r.Organization, r.Bot); err != nil {
			return err
		}
		if err := s.hub.Release(ctx, r.Bot); err != nil {
			return err
		}
	}
	r.Disconnected = true
	return s.repository.Save(ctx, r)
}

func (s *service) End(ctx context.Context, id string) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if r.State == StateEnded {
		return nil
	}
	if err := s.platform.End(ctx, r.Organization, r.Slug); err != nil && !errorx.IsKind(err, errorx.KindNotFound) {
		return err
	}
	return s.unlink(ctx, r)
}

func (s *service) Leave(ctx context.Context, organization string) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.Organization != organization || r.State == StateEnded {
			continue
		}
		// What a seat holds comes back with the seat.
		r.Aside = r.Seat == ""
		if err := s.unlink(ctx, r); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("end the registered bot %q", r.Name)))
		}
	}
	return failed
}
