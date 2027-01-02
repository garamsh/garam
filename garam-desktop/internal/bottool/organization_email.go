package bottool

import (
	"context"
	"fmt"
	"slices"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
)

// OrganizationEmail is the email of the registered bots with addresses
// outside garam, which garam keeps, receives and sends (ADR-0482), each
// request of the run that ctx names.
type OrganizationEmail interface {
	// Box answers whether bot has email in the run, off where garam gives
	// it none or knows of no email.
	Box(ctx context.Context, bot string) (hubtool.EmailBox, error)
	// As is the email of bot.
	As(bot string) hubtool.Email
}

// WithOrganizationEmail has the registered bots read and send their email.
func WithOrganizationEmail(e OrganizationEmail) Option {
	return func(s *service) { s.email = e }
}

// emailInRun is whether bot has email in the run that ctx names, off in
// none.
func (s *service) emailInRun(ctx context.Context, bot string) (hubtool.EmailBox, error) {
	if botrun.Of(ctx) == "" {
		return hubtool.EmailBox{}, nil
	}
	box, err := s.email.Box(ctx, bot)
	if err != nil {
		return hubtool.EmailBox{}, fmt.Errorf("tell whether the bot has email: %w", err)
	}
	return box, nil
}

// askEmail keeps whether bot has email in the run that ctx names. Where
// garam does not say, what it had stays.
func (s *service) askEmail(ctx context.Context, bot string) error {
	box, err := s.emailInRun(ctx, bot)
	if err == nil {
		s.emailBoxes.keep(bot, box)
	}
	return err
}

// callEmail calls a tool for the bot's email. One it was not listed is
// asked about, since the app may have begun in the middle of the run.
func (s *service) callEmail(ctx context.Context, c Call) Answer {
	ctx, cancel := context.WithTimeout(ctx, connectionWithin)
	defer cancel()
	if !s.hasEmailTool(c) {
		if err := s.askEmail(ctx, c.Bot); err != nil {
			return failed(hubtool.ErrEmailUnread.Error())
		}
		if !s.hasEmailTool(c) {
			return failed(fmt.Sprintf("the hub serves you no tool %q: your email is off, or no address of yours may do that", c.Name))
		}
	}
	a, err := hubtool.Call(ctx, hubtool.Place{Email: emailAs{Email: s.email.As(c.Bot), service: s, call: c}}, c.Name, c.Arguments)
	if err != nil {
		return failed(err.Error())
	}
	return Answer{Text: a.Text, Structured: a.Structured}
}

func (s *service) hasEmailTool(c Call) bool {
	return slices.ContainsFunc(hubtool.EmailTools(s.emailBoxes.of(c.Bot)), func(t hubtool.Tool) bool { return t.Name == c.Name })
}

// emailAs is the email of the bot of one call. What others wrote in it is
// outside words, and the turn is marked before it is given any.
type emailAs struct {
	hubtool.Email
	service *service
	call    Call
}

// Threads implements hubtool.Email.
func (e emailAs) Threads(ctx context.Context, after string) (hubtool.EmailThreads, error) {
	page, err := e.Email.Threads(ctx, after)
	if err != nil || len(page.Threads) == 0 {
		return page, err
	}
	return marked(ctx, e, page)
}

// Thread implements hubtool.Email.
func (e emailAs) Thread(ctx context.Context, id, after string, most int) (hubtool.Emails, error) {
	page, err := e.Email.Thread(ctx, id, after, most)
	if err != nil {
		return page, err
	}
	return marked(ctx, e, page)
}

// Attachment implements hubtool.Email.
func (e emailAs) Attachment(ctx context.Context, email, id string) ([]byte, error) {
	content, err := e.Email.Attachment(ctx, email, id)
	if err != nil {
		return nil, err
	}
	return marked(ctx, e, content)
}

// Send implements hubtool.Email. One try of it ends in time for the next.
func (e emailAs) Send(ctx context.Context, r hubtool.EmailRequest) (hubtool.EmailSend, error) {
	ctx, cancel := context.WithTimeout(ctx, hubtool.EmailSendWithin)
	defer cancel()
	return e.Email.Send(ctx, r)
}

// marked is words once e's turn is marked as given them, and none where
// it cannot be or may not be given any.
func marked[T any](ctx context.Context, e emailAs, words T) (T, error) {
	if err := e.service.took(ctx, e.call, true); err != nil {
		var none T
		return none, fmt.Errorf("what it says is not given to you: %w", err)
	}
	return words, nil
}
