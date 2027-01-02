package bottasks

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

const (
	scopeEmailRead = "iam:email.read"
	scopeEmailSend = "iam:email.send"
)

// emailUnreadNote tells a bot that it may miss the tools for its email.
const emailUnreadNote = "Whether you have email with people outside your organization cannot be read now, so no tool " +
	"for it is listed here. Where your work needs one, say so."

// email is whether held has email, and its addresses, in the run of the request ctx is of.
func (s *Service) email(ctx context.Context, bot toolproxy.Bot, held Bot) known[hubtool.EmailBox] {
	run, way := toolproxy.CallRun(ctx)
	return inRun(ctx, s, s.emails, bot, held, "its email", func() (hubtool.EmailBox, error) {
		return s.readEmailBox(ctx, held.GRN, run, way)
	})
}

// readEmailBox is the email of the bot grn names, off where garam has none for it in run.
func (s *Service) readEmailBox(ctx context.Context, grn, run string, way bool) (hubtool.EmailBox, error) {
	ctx, cancel := context.WithTimeout(ctx, listWithin)
	defer cancel()
	as, err := s.as(grn, run, way)
	if err != nil {
		return hubtool.EmailBox{}, err
	}
	var box hubtool.EmailBox
	err = as.send(ctx, call{
		method: http.MethodGet, path: as.botPath("/email"), scope: []string{scopeSend}, by: garamItself,
		told: func(status int) (error, bool) {
			return errNoEmail, status < http.StatusInternalServerError && status != http.StatusTooManyRequests ||
				status == http.StatusNotImplemented
		},
	}, &box)
	switch {
	case errors.Is(err, errNoEmail), errors.Is(err, errTokenRefused), errors.Is(err, hubtool.ErrRunOver),
		errors.Is(err, hubtool.ErrNoRun), errors.Is(err, hubtool.ErrNoWay):
		return hubtool.EmailBox{}, nil
	}
	return box, err
}

// errNoEmail is garam having no email for a bot: a garam of before it, or a kind of run that has none.
var errNoEmail = errors.New("there is no email here")

// emails is the email of one bot (hubtool.Email). garam marks the run as it gives one the words of an email, since
// the token names the run (garam ADR-0481 decision 17), so nothing is marked here.
type emails struct{ as tasks }

var _ hubtool.Email = emails{}

func (e emails) read(ctx context.Context, out any, leftOut *int, query url.Values, route string, ids ...string) error {
	path, err := e.as.path("/bots/"+e.as.slug+"/email"+route, ids...)
	if err != nil {
		return err
	}
	return e.as.send(ctx, call{
		method: http.MethodGet, path: path, query: query, scope: []string{scopeEmailRead}, by: garamItself,
		absent: hubtool.ErrEmailNotAnswered, told: hubtool.EmailReadFailed, leftOut: leftOut,
	}, out)
}

// page is the query of the page after names, of size at most.
func page(size int, after string) url.Values {
	query := url.Values{pageSize: {strconv.Itoa(size)}}
	if after != "" {
		query.Set("pageToken", after)
	}
	return query
}

// Threads implements hubtool.Email.
func (e emails) Threads(ctx context.Context, after string) (hubtool.EmailThreads, error) {
	var out hubtool.EmailThreads
	err := e.read(ctx, &out, &out.LeftOut, page(hubtool.EmailThreadsListed, after), "/threads")
	return out, err
}

// Thread implements hubtool.Email.
func (e emails) Thread(ctx context.Context, id, after string, most int) (hubtool.Emails, error) {
	var out hubtool.Emails
	err := e.read(ctx, &out, &out.LeftOut, page(most, after), "/threads/{}", id)
	return out, err
}

// Attachment implements hubtool.Email.
func (e emails) Attachment(ctx context.Context, email, id string) ([]byte, error) {
	var out content
	err := e.read(ctx, &out, nil, nil, "/messages/{}/attachments/{}", email, id)
	return out, err
}

// Send implements hubtool.Email.
func (e emails) Send(ctx context.Context, r hubtool.EmailRequest) (hubtool.EmailSend, error) {
	var out hubtool.EmailSend
	scope := []string{scopeEmailSend}
	if len(r.Pages) > 0 {
		// garam reads what it attaches as the bot.
		scope = append(scope, scopeRead)
	}
	err := e.as.send(ctx, call{
		method: http.MethodPost, path: e.as.botPath("/email/sends"), scope: scope, body: r.In(e.as.org),
		by: garamItself, absent: hubtool.ErrEmailNotAnswered, told: hubtool.EmailSendFailed, within: hubtool.EmailSendWithin,
	}, &out)
	return out, err
}
