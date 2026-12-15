package registeredbot

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Deliver(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.State != StateActive || r.Bot == "" || !r.Credentialed {
			continue
		}
		if err := s.carry(ctx, r); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("carry the mail of %q", r.Name)))
		}
	}
	return failed
}

// Present implements Service.
func (s *service) Present(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.State != StateActive || r.Bot == "" || !r.Credentialed {
			continue
		}
		token, err := s.credentials.Get(ctx, r.ID)
		if err == nil {
			err = s.platform.Present(ctx, r.Organization, r.Slug, token, "online")
		}
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("tell the organization %q is here", r.Name)))
		}
	}
	return failed
}

// carry moves one registered bot's mail, with its own credential.
func (s *service) carry(ctx context.Context, r Registration) error {
	token, err := s.credentials.Get(ctx, r.ID)
	if err != nil {
		return err
	}
	from, err := s.hub.Correspondent(ctx, r.Organization)
	if err != nil {
		return err
	}
	if err := s.receive(ctx, r, token, from); err != nil {
		return err
	}
	return s.reply(ctx, r, token, from)
}

// receive keeps each mail waiting for the bot in its inbox once, then
// takes it, so that one the PC could not take is not kept twice.
func (s *service) receive(ctx context.Context, r Registration, token, from string) error {
	waiting, err := s.platform.Mail(ctx, r.Organization, r.Slug, token)
	if err != nil {
		return err
	}
	for _, mail := range waiting {
		done, err := s.repository.Delivered(ctx, r.ID, mail.ID)
		if err != nil {
			return err
		}
		if !done {
			m, err := s.hub.Receive(ctx, r.Bot, from, mail.Person+":\n"+mail.Body, mail.Standing)
			if err != nil {
				return err
			}
			if err := s.repository.AddMail(ctx, r.ID, m.ID, mail.ID, true); err != nil {
				return err
			}
		}
		if err := s.platform.Take(ctx, r.Organization, r.Slug, token, mail.ID); err != nil {
			return err
		}
	}
	return nil
}

// reply tells the organization of what the bot answered to its mail. A
// mail of the bot that answers none of the organization's crosses
// nowhere: the organization's mail is answered, not started.
func (s *service) reply(ctx context.Context, r Registration, token, from string) error {
	sent, err := s.hub.Replies(ctx, from)
	if err != nil {
		return err
	}
	for _, m := range sent {
		if m.Sender != r.Bot || m.RepliedTo == "" {
			continue
		}
		remote, ok, err := s.repository.Remote(ctx, r.ID, m.RepliedTo)
		if err != nil {
			return err
		}
		told, err := s.repository.ReplyTold(ctx, r.ID, remote)
		if err != nil {
			return err
		}
		if !ok || told {
			continue
		}
		if err := s.platform.Reply(ctx, r.Organization, r.Slug, token, remote, m.Body); err != nil {
			return err
		}
		if err := s.repository.AddMail(ctx, r.ID, m.ID, remote, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) Trace(ctx context.Context, e botaccess.Entry) error {
	r, ok, err := s.repository.ByBot(ctx, e.Bot)
	if err != nil {
		return err
	}
	if !ok || r.State == StateEnded {
		return botaccess.ErrEnded
	}
	if r.State != StateActive || !r.Credentialed {
		return ErrNoCredential
	}
	token, err := s.credentials.Get(ctx, r.ID)
	if err != nil {
		return err
	}
	return s.platform.Access(ctx, r.Organization, r.Slug, token, e)
}
