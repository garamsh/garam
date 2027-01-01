package registeredbot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

func (s *service) Deliver(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.State != StateActive || r.Bot == "" || r.Paused != "" {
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
		if r.State != StateActive || r.Bot == "" || r.Paused != "" {
			continue
		}
		if err := s.platform.Present(ctx, r.Organization, r.Slug, "online"); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("tell the organization %q is here", r.Name)))
		}
	}
	return failed
}

// carry moves one registered bot's mail, as the bot.
func (s *service) carry(ctx context.Context, r Registration) error {
	from, err := s.hub.Correspondent(ctx, r.Organization)
	if err != nil {
		return err
	}
	if err := s.receive(ctx, r, from); err != nil {
		return err
	}
	return s.reply(ctx, r, from)
}

// Answer implements Service.
func (s *service) Answer(ctx context.Context, bot string) error {
	r, ok, err := s.Active(ctx, bot)
	if err != nil || !ok || r.Paused != "" {
		return err
	}
	from, err := s.hub.Correspondent(ctx, r.Organization)
	if err != nil {
		return err
	}
	return s.reply(ctx, r, from)
}

// receive keeps each mail waiting for the bot in its inbox once, then
// takes it, so that one the PC could not take is not kept twice.
func (s *service) receive(ctx context.Context, r Registration, from string) error {
	waiting, err := s.platform.Mail(ctx, r.Organization, r.Slug)
	if err != nil {
		return err
	}
	for _, mail := range waiting {
		done, err := s.repository.Delivered(ctx, r.ID, mail.ID)
		if err != nil {
			return err
		}
		if !done {
			m, err := s.hub.Receive(ctx, r.Bot, from, written(mail), mail.Standing)
			if err != nil {
				return err
			}
			if err := s.repository.AddMail(ctx, r.ID, m.ID, mail.ID, true); err != nil {
				return err
			}
		}
		if err := s.platform.Take(ctx, r.Organization, r.Slug, mail.ID); err != nil {
			return err
		}
	}
	return nil
}

// closedMark follows the address of a team that was deleted, where the
// person who answered stands otherwise.
const closedMark = " [closed]"

// written is the body the hub keeps of mail: who wrote it on the first
// line, a team's address before the member who answered for it.
func written(m Mail) string {
	switch {
	case m.Team == "":
		return m.Person + ":\n" + m.Body
	case m.Closed:
		return m.Team + closedMark + ":\n" + m.Body
	case strings.HasSuffix(m.Team, "/"+m.Person):
		return m.Team + ":\n" + m.Body
	}
	return m.Team + " (" + m.Person + "):\n" + m.Body
}

// WriterOf answers who wrote the mail the hub keeps as body: a person's
// or a bot's identifier, or a team's address. It is false of a body the
// carrier did not write.
func WriterOf(body string) (string, bool) {
	line, _, ok := strings.Cut(body, ":\n")
	if strings.HasPrefix(line, "grn:") {
		line, _, _ = strings.Cut(line, " ")
	}
	return line, ok
}

// IsTeam says whether address is a team's, and no person's or bot's.
func IsTeam(address string) bool {
	g, err := grn.Parse(address)
	return err == nil && g.ServiceType == "group"
}

// TeamOf answers the team whose answer the hub keeps as body, and
// whether garam wrote it for one that was deleted. It is false of any
// other mail.
func TeamOf(body string) (team string, closed, ok bool) {
	writer, ok := WriterOf(body)
	if !ok || !IsTeam(writer) {
		return "", false, false
	}
	return writer, strings.HasPrefix(body, writer+closedMark+":\n"), true
}

// Remote implements Service.
func (s *service) Remote(ctx context.Context, bot, message string) (string, error) {
	r, ok, err := s.Active(ctx, bot)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNotRegistered
	}
	remote, ok, err := s.repository.Remote(ctx, r.ID, message)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrUnknown
	}
	return remote, nil
}

// ReplyRefused is garam taking no answer to a mail, for good.
type ReplyRefused struct{ Err error }

func (e *ReplyRefused) Error() string { return e.Err.Error() }

func (e *ReplyRefused) Unwrap() error { return e.Err }

// told is what the hub keeps of e for the bot whose answer to message it
// refused, garam being who wrote it.
func (e *ReplyRefused) told(message string) string {
	return "garam:\nYour answer to " + message + " was not delivered and will not be sent again: " + e.Error()
}

// reply tells the organization of what the bot answered to its mail. A
// mail of the bot that answers none of the organization's crosses
// nowhere: the organization's mail is answered, not started. Each
// answer names the run of the turn that wrote it, and none where that
// run is over: the run the bot is at since knows nothing of what that
// turn read.
func (s *service) reply(ctx context.Context, r Registration, from string) error {
	s.replying.Lock()
	defer s.replying.Unlock()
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
		in, err := s.runs.In(ctx, r.Bot, m.Turn)
		if err != nil {
			return err
		}
		err = s.platform.Reply(in, r.Organization, r.Slug, remote, m.Body)
		if refused, ok := errors.AsType[*ReplyRefused](err); ok {
			// It waits for no other try, which would hold the replies after
			// it. The bot is told, and with it the owner, as of any mail.
			_, err = s.hub.Receive(ctx, r.Bot, from, refused.told(m.RepliedTo), "")
		}
		if err != nil {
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
	if r.State != StateActive {
		return ErrNotRegistered
	}
	return s.platform.Access(ctx, r.Organization, r.Slug, e)
}
