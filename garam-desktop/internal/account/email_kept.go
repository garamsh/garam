package account

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// EmailThreadLine is a thread of a bot's email in a list.
type EmailThreadLine struct {
	ID      string    `json:"id"`
	Subject string    `json:"subject"`
	With    []Mailbox `json:"with"`
	LastAt  time.Time `json:"lastAt"`
}

// UnownedEmail is the email of a bot that nobody answers for. It tells
// no word of it.
type UnownedEmail struct {
	// Bot is its slug, which a bot that is gone keeps here.
	Bot       string   `json:"bot"`
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	// Threads is how many there are, nil where garam does not say.
	Threads *int `json:"threads"`
}

// EmailSpam lists what is taken for spam in the email of org's bot, the
// newest first, and nothing where the person may not read its email.
func (c *Client) EmailSpam(ctx context.Context, org, bot string) ([]EmailThreadLine, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	spam := true
	out := []EmailThreadLine{}
	params := &platformsdk.ListBotEmailThreadsParams{Spam: &spam}
	for {
		resp, err := api.ListBotEmailThreadsWithResponse(ctx, org, bot, params)
		if err != nil {
			return nil, errorx.Wrap(err, "read the spam folder", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			if resp.StatusCode() == http.StatusNotFound || noEmail(resp.HTTPResponse, resp.Body) {
				return []EmailThreadLine{}, nil
			}
			return nil, emailRefusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Threads {
			out = append(out, EmailThreadLine{ID: one.Id, Subject: text(one.Subject), With: mailboxes(one.With), LastAt: one.LastAt})
		}
		if params.PageToken = resp.JSON200.NextPageToken; params.PageToken == nil {
			return out, nil
		}
	}
}

// EmailIsNoSpam takes an email of org's bot out of its spam folder.
func (c *Client) EmailIsNoSpam(ctx context.Context, org, bot, email string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RestoreBotEmailWithResponse(ctx, org, bot, email)
	if err != nil {
		return emailUnknown(err, "take an email out of the spam folder")
	}
	return emailDone(resp.HTTPResponse, resp.Body, "take an email out of the spam folder")
}

// DeleteEmailThread deletes a thread of the email of org's bot for good.
func (c *Client) DeleteEmailThread(ctx context.Context, org, bot, thread string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteBotEmailThreadWithResponse(ctx, org, bot, thread)
	if err != nil {
		return emailUnknown(err, "delete the emails")
	}
	return emailDone(resp.HTTPResponse, resp.Body, "delete the emails")
}

// WriteToReturned lets org's bots write again to an address that an
// email came back from.
func (c *Client) WriteToReturned(ctx context.Context, org, address string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RemoveEmailReturnWithResponse(ctx, org, platformsdk.EmailReturnRemoval{Address: address})
	if err != nil {
		return emailUnknown(err, "write to an address again")
	}
	return emailDone(resp.HTTPResponse, resp.Body, "write to an address again")
}

// UnownedEmail lists the bots of org whose email nobody answers for.
func (c *Client) UnownedEmail(ctx context.Context, org string) ([]UnownedEmail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	out := []UnownedEmail{}
	params := &platformsdk.ListUnownedEmailParams{}
	for {
		resp, err := api.ListUnownedEmailWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "read whose email is left", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			if noEmail(resp.HTTPResponse, resp.Body) {
				return []UnownedEmail{}, nil
			}
			return nil, emailRefusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Bots {
			left := UnownedEmail{Bot: one.Bot.Grn[strings.LastIndex(one.Bot.Grn, "/")+1:], Name: text(one.Bot.Name), Addresses: []string{}, Threads: one.Threads}
			for _, a := range held(one.Addresses) {
				left.Addresses = append(left.Addresses, a.Address)
			}
			out = append(out, left)
		}
		if params.PageToken = resp.JSON200.NextPageToken; params.PageToken == nil {
			return out, nil
		}
	}
}

// AnswerForEmail names who answers for the email of org's bot that
// nobody does. person is a GRN.
func (c *Client) AnswerForEmail(ctx context.Context, org, bot, person string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.NameBotEmailResponsibleWithResponse(ctx, org, bot, platformsdk.BotEmailResponsible{Responsible: person})
	if err != nil {
		return emailUnknown(err, "name who answers for the email")
	}
	return emailDone(resp.HTTPResponse, resp.Body, "name who answers for the email")
}

// DeleteUnownedEmail deletes for good all the email of org's bot that
// nobody answers for.
func (c *Client) DeleteUnownedEmail(ctx context.Context, org, bot string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteBotEmailWithResponse(ctx, org, bot)
	if err != nil {
		return emailUnknown(err, "delete the emails")
	}
	return emailDone(resp.HTTPResponse, resp.Body, "delete the emails")
}

// emailDone answers why something was not done, and nil where it was.
func emailDone(resp *http.Response, body []byte, doing string) error {
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return emailNotDone(resp, body, doing)
}

// emailNotDone answers why something was not done. A failure that garam
// gives no reason of leaves that unknown.
func emailNotDone(resp *http.Response, body []byte, doing string) error {
	err := emailRefusal(resp, body)
	var r refused
	if resp.StatusCode >= http.StatusInternalServerError && errors.As(err, &r) && r.code == "" {
		return emailUnknown(err, doing)
	}
	return err
}

// codeEmailAnswerUnknown is a thing asked of garam of which the app
// cannot tell whether it was done.
const codeEmailAnswerUnknown = "email.answer_unknown"

// emailUnknown is err of a request that changes something, whose answer
// did not come.
func emailUnknown(err error, doing string) error {
	return errorx.WrapWithCode(err, codeEmailAnswerUnknown, doing, nil, errorx.KindUnavailable)
}
