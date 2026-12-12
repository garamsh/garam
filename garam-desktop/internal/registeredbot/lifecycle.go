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
	r.Name, r.State, r.SoulVersion, r.SOUL = o.Name, remote.State, remote.SoulVersion, o.SOUL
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

// activate makes what an accepted registration lacks, in an order that
// a failure repeats from: the bot first, the credential last, since the
// credential is answered once and a lost one is only rotated.
func (s *service) activate(ctx context.Context, r Registration, remote Remote) error {
	r.State, r.SoulVersion = StateActive, remote.SoulVersion
	if remote.SOUL != "" {
		r.SOUL = remote.SOUL
	}
	if r.Bot == "" {
		bot, err := s.hub.CreateBot(ctx, r.Name, r.SOUL)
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
		token, err := s.platform.Issue(ctx, r.Organization, r.Slug)
		if err != nil {
			return err
		}
		if err := s.credentials.Set(ctx, r.ID, token); err != nil {
			return err
		}
		r.Credentialed = true
	}
	return s.repository.Save(ctx, r)
}

// unlink ends the link on this PC: the tag and the credential go, the
// bot stays, and its memory is merged into no other bot.
func (s *service) unlink(ctx context.Context, r Registration) error {
	if r.Bot != "" {
		if err := s.hub.Untag(ctx, r.Organization, r.Bot); err != nil {
			return err
		}
	}
	if err := s.credentials.Delete(ctx, r.ID); err != nil {
		return err
	}
	r.State, r.Credentialed, r.EndedAt = StateEnded, false, s.now().UTC()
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
