package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotEmails is the email of the registered bots, each as itself in the
// run that ctx names (ADR-0482). garam keeps it and sends it.
type BotEmails struct {
	Client *Client
	Acting Acting
}

var _ bottool.OrganizationEmail = BotEmails{}

// Email is the bottool.OrganizationEmail of the bots that act through
// p's client, each as itself.
func (p RegisteredBots) Email(acting Acting) bottool.OrganizationEmail {
	return BotEmails{Client: p.Client, Acting: acting}
}

const (
	// A bot's token for its mail reads its own email's settings.
	scopeEmailBox  = "iam:message.send"
	scopeEmailRead = "iam:email.read"
	scopeEmailSend = "iam:email.send"
)

// Box implements bottool.OrganizationEmail.
func (b BotEmails) Box(ctx context.Context, bot string) (hubtool.EmailBox, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, scopeEmailBox)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok && hasNoEmail(refusal.Status) {
		return hubtool.EmailBox{}, nil
	}
	if err != nil {
		return hubtool.EmailBox{}, err
	}
	resp, err := api.GetBotEmailWithResponse(ctx, a.Organization, a.Slug)
	if err != nil {
		return hubtool.EmailBox{}, errorx.Wrap(err, "read whether the bot has email", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		if hasNoEmail(resp.StatusCode()) {
			return hubtool.EmailBox{}, nil
		}
		return hubtool.EmailBox{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return emailRead[hubtool.EmailBox](resp.Body)
}

// hasNoEmail says whether garam's refusal of status is that a bot has no
// email: it may have none in the run, or garam is from before email.
func hasNoEmail(status int) bool {
	return status == http.StatusNotImplemented ||
		status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests
}

// emailRead is garam's answer as the tools read it.
func emailRead[T any](body []byte) (T, error) {
	var out T
	if err := json.Unmarshal(body, &out); err != nil {
		return out, errorx.Wrap(err, "read the bot's email")
	}
	return out, nil
}

// As implements bottool.OrganizationEmail.
func (b BotEmails) As(bot string) hubtool.Email { return botEmail{BotEmails: b, bot: bot} }

// botEmail is the email of one bot.
type botEmail struct {
	BotEmails
	bot string
}

func (e botEmail) as(ctx context.Context, scope ...string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	api, a, _, err := BotBoard(e.BotEmails).as(ctx, e.bot, scope...)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok {
		if refusal.Code == codeScopeUnknown && refusal.Reason == "" {
			return nil, a, hubtool.ErrEmailNotAnswered
		}
		err = errorx.New(errorx.KindPermissionDenied, hubtool.Refused("garam", refusal.Status, refusal.Reason, "").Error())
	}
	return api, a, err
}

// emailRefused is what a refusal is told as, by failed where that knows
// its status.
func emailRefused(resp *http.Response, body []byte, failed func(int) (error, bool)) error {
	if code, _, ok := errorx.CodeOf(refusal(resp, body)); ok && code == codeUnsupported {
		return hubtool.ErrEmailNotAnswered
	}
	if said, ok := failed(resp.StatusCode); ok {
		return said
	}
	return refusedAs(resp, body)
}

// Threads implements hubtool.Email.
func (e botEmail) Threads(ctx context.Context, after string) (hubtool.EmailThreads, error) {
	api, a, err := e.as(ctx, scopeEmailRead)
	if err != nil {
		return hubtool.EmailThreads{}, err
	}
	resp, err := api.ListBotEmailThreadsWithResponse(ctx, a.Organization, a.Slug, &platformsdk.ListBotEmailThreadsParams{
		PageSize: new(platformsdk.PageSize(hubtool.EmailThreadsListed)), PageToken: optional(after),
	})
	if err != nil {
		return hubtool.EmailThreads{}, errorx.Wrap(err, "list the bot's email", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return hubtool.EmailThreads{}, emailRefused(resp.HTTPResponse, resp.Body, hubtool.EmailReadFailed)
	}
	page, err := emailRead[hubtool.EmailThreads](resp.Body)
	page.LeftOut = leftOutOf(resp.HTTPResponse)
	return page, err
}

// Thread implements hubtool.Email.
func (e botEmail) Thread(ctx context.Context, id, after string, most int) (hubtool.Emails, error) {
	if err := named(id); err != nil {
		return hubtool.Emails{}, err
	}
	api, a, err := e.as(ctx, scopeEmailRead)
	if err != nil {
		return hubtool.Emails{}, err
	}
	resp, err := api.GetBotEmailThreadWithResponse(ctx, a.Organization, a.Slug, id, &platformsdk.GetBotEmailThreadParams{
		PageSize: new(platformsdk.PageSize(most)), PageToken: optional(after),
	})
	if err != nil {
		return hubtool.Emails{}, errorx.Wrap(err, "read the thread", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return hubtool.Emails{}, emailRefused(resp.HTTPResponse, resp.Body, hubtool.EmailReadFailed)
	}
	page, err := emailRead[hubtool.Emails](resp.Body)
	page.LeftOut = leftOutOf(resp.HTTPResponse)
	return page, err
}

// leftOutOf is how many entries of a page garam left out for the mark
// alone, which it says where there are any.
func leftOutOf(resp *http.Response) int {
	n, err := strconv.Atoi(resp.Header.Get("Garam-Outside-Left-Out"))
	if err != nil {
		return 0
	}
	return n
}

// Attachment implements hubtool.Email.
func (e botEmail) Attachment(ctx context.Context, email, id string) ([]byte, error) {
	if err := errors.Join(named(email), named(id)); err != nil {
		return nil, err
	}
	api, a, err := e.as(ctx, scopeEmailRead)
	if err != nil {
		return nil, err
	}
	resp, err := api.GetBotEmailAttachmentWithResponse(ctx, a.Organization, a.Slug, email, id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the attachment", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, emailRefused(resp.HTTPResponse, resp.Body, hubtool.EmailReadFailed)
	}
	return resp.Body, nil
}

// Send implements hubtool.Email.
func (e botEmail) Send(ctx context.Context, r hubtool.EmailRequest) (hubtool.EmailSend, error) {
	scope := []string{scopeEmailSend}
	if len(r.Pages) > 0 {
		// garam reads what it attaches as the bot.
		scope = append(scope, actionDocumentRead)
	}
	api, a, err := e.as(ctx, scope...)
	if err != nil {
		return hubtool.EmailSend{}, err
	}
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return hubtool.EmailSend{}, errorx.Wrap(err, "name the send")
	}
	r = r.In(a.Organization)
	resp, err := api.SendBotEmailWithResponse(ctx, a.Organization, a.Slug, platformsdk.EmailSendRequest{
		Id: id, From: r.From, To: r.To, Subject: r.Subject, Text: r.Text, Answers: optional(r.Answers), Attachments: attached(r),
	})
	if err != nil {
		return hubtool.EmailSend{}, lost(errorx.Wrap(err, "send the email", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		if resp.StatusCode() == http.StatusNotImplemented {
			return hubtool.EmailSend{}, hubtool.ErrEmailNotAnswered
		}
		return hubtool.EmailSend{}, unsureUnlessRefused(resp.HTTPResponse, emailRefused(resp.HTTPResponse, resp.Body, hubtool.EmailSendFailed))
	}
	sent, err := emailRead[hubtool.EmailSend](resp.Body)
	if err != nil {
		return sent, lost(err)
	}
	return sent, nil
}

func attached(r hubtool.EmailRequest) *[]platformsdk.ResourceLink {
	if len(r.Attachments) == 0 {
		return nil
	}
	return &r.Attachments
}
