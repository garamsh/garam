package registeredbot

import (
	"context"
	"errors"
	"fmt"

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

func (s *service) Invitations(ctx context.Context) ([]Registration, error) {
	me, err := s.platform.Identity(ctx)
	if err != nil {
		return nil, err
	}
	orgs, err := s.organizations.IDs(ctx)
	if err != nil {
		return nil, err
	}
	known, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	var invited []Registration
	var failed error
	for _, org := range orgs {
		remotes, err := s.platform.Registrations(ctx, org)
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("list the registrations of %q", org)))
			continue
		}
		for _, remote := range remotes {
			if remote.State != StateInvited || remote.Owner != me {
				continue
			}
			r, held := find(known, org, remote.Slug)
			if !held {
				r = s.kept(org, remote, "")
				if err := s.repository.Add(ctx, r); err != nil {
					return nil, err
				}
			}
			invited = append(invited, r)
		}
	}
	return invited, failed
}

func find(all []Registration, org, slug string) (Registration, bool) {
	for _, r := range all {
		if r.Organization == org && r.Slug == slug {
			return r, true
		}
	}
	return Registration{}, false
}

func (s *service) Answer(ctx context.Context, id string, o Offer) (Registration, error) {
	o, err := validOffer(o)
	if err != nil {
		return Registration{}, err
	}
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return Registration{}, err
	}
	if r.State != StateInvited {
		return Registration{}, ErrState
	}
	remote, err := s.platform.Answer(ctx, r.Organization, r.Slug, o)
	if err != nil {
		return Registration{}, err
	}
	r.Name, r.State, r.SoulVersion, r.SOUL, r.Isolation, r.WorkspaceKind = o.Name, remote.State, remote.SoulVersion, o.SOUL, o.Isolation, o.WorkspaceKind
	return r, s.repository.Save(ctx, r)
}

func (s *service) Sync(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.State == StateEnded {
			// An end whose clean-up did not finish is finished again.
			if !r.Removed {
				if err := s.finish(ctx, r); err != nil {
					failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("remove the ended bot %q", r.Name)))
				} else {
					// The owner is told once the bot is gone, which the end that
					// began the removal could not say.
					s.hub.Ended(ctx, r.Organization, r.Name)
				}
			}
			continue
		}
		if err := s.sync(ctx, r); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("sync the registered bot %q", r.Name)))
		}
	}
	return failed
}

func (s *service) sync(ctx context.Context, r Registration) error {
	remote, err := s.platform.Get(ctx, r.Organization, r.Slug)
	if err != nil {
		if errorx.IsKind(err, errorx.KindNotFound) {
			return s.unlink(ctx, r)
		}
		return err
	}
	switch remote.State {
	case StateEnded:
		return s.unlink(ctx, r)
	case StateActive:
		return s.activate(ctx, r, remote)
	}
	r.State, r.SoulVersion = remote.State, remote.SoulVersion
	return s.repository.Save(ctx, r)
}

// isolate tells the organization how the bot is isolated here when that
// is not what it was last told. A bot runs on a member's PC, which does
// not change, so the isolation is all there is to tell.
func (s *service) isolate(ctx context.Context, r Registration) error {
	if r.Bot == "" || r.State != StateActive {
		return nil
	}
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
	return s.repository.Save(ctx, r)
}

// activate makes what an accepted registration lacks, in an order that
// a failure repeats from: the bot first, the credential last, since the
// credential is answered once and a lost one is only rotated.
func (s *service) activate(ctx context.Context, r Registration, remote Remote) error {
	r.State, r.SoulVersion = StateActive, remote.SoulVersion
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
			return err
		}
	}
	if err := s.hub.Tag(ctx, r.Organization, r.Bot); err != nil {
		return err
	}
	if !r.Credentialed {
		// Contained before the credential is issued: a bot with none
		// carries no mail and takes no task from the organization.
		if err := s.hub.Contain(ctx, r.Bot); err != nil {
			return err
		}
		token, err := s.platform.Issue(ctx, r.Organization, r.Slug)
		if err != nil {
			return err
		}
		if err := s.credentials.Set(ctx, r.ID, token); err != nil {
			return err
		}
		r.Credentialed = true
	}
	if err := s.repository.Save(ctx, r); err != nil {
		return err
	}
	return s.isolate(ctx, r)
}

// unlink ends the registration on this PC. The state goes first, so the
// bot has no standing at once: it is none of the owner's personal bots
// and the table lets it open nothing. Then the tag, the credential and
// the bot go, and the owner is told that what the bot built belongs to
// the organization once they are gone, now or on the Sync that finishes
// them. A step that fails is repeated by the next Sync.
func (s *service) unlink(ctx context.Context, r Registration) error {
	r.State, r.Credentialed, r.EndedAt = StateEnded, false, s.now().UTC()
	r.Removed = r.Bot == ""
	if err := s.repository.Save(ctx, r); err != nil {
		return err
	}
	if err := s.finish(ctx, r); err != nil {
		return err
	}
	s.hub.Ended(ctx, r.Organization, r.Name)
	return nil
}

// finish takes an ended registration's tag, credential and bot away.
// Each step answers nothing when it was done already.
func (s *service) finish(ctx context.Context, r Registration) error {
	if r.Bot != "" {
		if err := s.hub.Untag(ctx, r.Organization, r.Bot); err != nil {
			return err
		}
	}
	if err := s.credentials.Delete(ctx, r.ID); err != nil {
		return err
	}
	if r.Bot != "" {
		if err := s.hub.Remove(ctx, r.Bot); err != nil {
			return err
		}
	}
	r.Removed = true
	return s.repository.Save(ctx, r)
}

func (s *service) End(ctx context.Context, id string) error {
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
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.Organization != organization || r.State == StateEnded {
			continue
		}
		if err := s.unlink(ctx, r); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("end the registered bot %q", r.Name)))
		}
	}
	return failed
}
