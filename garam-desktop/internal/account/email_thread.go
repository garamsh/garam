package account

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// EmailThread is one thread of the email of an organization's bot.
type EmailThread struct {
	// Known is whether the server runs email. One that does not answers
	// nothing else.
	Known bool `json:"known"`
	// Gone says that it was deleted, or is not the person's to read.
	Gone    bool   `json:"gone"`
	Subject string `json:"subject"`
	// Emails are what came and went, the oldest first.
	Emails []Email `json:"emails"`
	// Sends are what the bot asked to send in it, the oldest first. One
	// that went is an email too.
	Sends []EmailSend `json:"sends"`
	// SendsUnread says that what the bot asked to send could not be read.
	SendsUnread bool `json:"sendsUnread"`
	// Responsible answers a send that takes a press. It is read only where
	// there is one, and nil where nobody is named.
	Responsible *EmailParty `json:"responsible"`
}

// Mailbox is who an email is from or to. Name is their own claim.
type Mailbox struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// ASCII is the address in its ASCII form, empty where that is the
	// same.
	ASCII string `json:"ascii"`
}

// Email is one that came or went. Its words are others'.
type Email struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Out  bool      `json:"out"`
	From Mailbox   `json:"from"`
	To   []Mailbox `json:"to"`
	Cc   []Mailbox `json:"cc"`
	// ReplyTo is where its writer asks for the answer, nil where they do
	// not say.
	ReplyTo     *Mailbox          `json:"replyTo"`
	Subject     string            `json:"subject"`
	Text        string            `json:"text"`
	Attachments []EmailAttachment `json:"attachments"`
	// SenderKnown is whether a signature of the sender's domain holds.
	SenderKnown bool `json:"senderKnown"`
	// Truncated says it was too large to be kept whole, and Virus that
	// it was not kept.
	Truncated bool `json:"truncated"`
	Virus     bool `json:"virus"`
	// Send is the ID of the send of one that went.
	Send string `json:"send"`
}

// EmailAttachment is a file of an email. Only one that is Kept can be
// read.
type EmailAttachment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Kept bool   `json:"kept"`
}

// EmailSend is an email the bot asked to send, as it goes.
type EmailSend struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
	// State is garam's word, which the app may not know.
	State string `json:"state"`
	// Revision is what an answer names.
	Revision int           `json:"revision"`
	From     Mailbox       `json:"from"`
	To       []EmailSentTo `json:"to"`
	// ReplyTo is the other address the answered email asks to write to,
	// empty where there is none.
	ReplyTo     string            `json:"replyTo"`
	Subject     string            `json:"subject"`
	Text        string            `json:"text"`
	Attachments []EmailAttachment `json:"attachments"`
	// Why is why it waits, in garam's words, which the app may not know.
	Why []string `json:"why"`
	// AskedBy are the names of who asked the bot in that run, empty for
	// one garam gives no name of.
	AskedBy []string `json:"askedBy"`
	// Deleted says that what it said was deleted for its age.
	Deleted bool `json:"deleted"`
	// Again says that it ended as it was sent again.
	Again bool `json:"again"`
}

// EmailSentTo is an address a send goes to. Returned says an email came
// back from it.
type EmailSentTo struct {
	Address  string `json:"address"`
	ASCII    string `json:"ascii"`
	Returned bool   `json:"returned"`
}

// The states of a send that takes a press.
const (
	emailSendWaiting = "waiting"
	emailSendUnclear = "unclear"
)

// codeEmailAnswerUnknown is a press of which the app cannot tell whether
// garam took it.
const codeEmailAnswerUnknown = "email.answer_unknown"

// EmailAnswer is a press on a send: send or refuse one that waits,
// send_again or end one of which it is not known whether it went.
type EmailAnswer struct {
	Answer   string `json:"answer"`
	Revision int    `json:"revision"`
	// ToReplyTo sends it to the send's ReplyTo in place of the From.
	ToReplyTo bool `json:"toReplyTo"`
}

// EmailThread reads a thread of the email of org's bot.
func (c *Client) EmailThread(ctx context.Context, org, bot, thread string) (EmailThread, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return EmailThread{}, err
	}
	out := EmailThread{Emails: []Email{}, Sends: []EmailSend{}}
	params := &platformsdk.GetBotEmailThreadParams{}
	for {
		resp, err := api.GetBotEmailThreadWithResponse(ctx, org, bot, thread, params)
		if err != nil {
			return EmailThread{}, errorx.Wrap(err, "read the emails", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			if noEmail(resp.HTTPResponse, resp.Body) {
				return out, nil
			}
			if resp.StatusCode() == http.StatusNotFound {
				return EmailThread{Known: true, Gone: true, Emails: []Email{}, Sends: []EmailSend{}}, nil
			}
			return EmailThread{}, emailRefusal(resp.HTTPResponse, resp.Body)
		}
		out.Known, out.Subject = true, text(resp.JSON200.Thread.Subject)
		for _, e := range resp.JSON200.Emails {
			out.Emails = append(out.Emails, emailOf(e))
		}
		if params.PageToken = resp.JSON200.NextPageToken; params.PageToken == nil {
			break
		}
	}
	if sends, err := emailSends(ctx, api, org, bot, thread); err != nil {
		out.SendsUnread = true
	} else {
		out.Sends = sends
	}
	if slices.ContainsFunc(out.Sends, func(s EmailSend) bool { return s.State == emailSendWaiting || s.State == emailSendUnclear }) {
		email, err := c.BotEmail(ctx, org, bot)
		if err != nil {
			return EmailThread{}, err
		}
		out.Responsible = email.Responsible
	}
	slices.SortStableFunc(out.Emails, func(a, b Email) int { return a.At.Compare(b.At) })
	slices.SortStableFunc(out.Sends, func(a, b EmailSend) int { return a.At.Compare(b.At) })
	return out, nil
}

func emailSends(ctx context.Context, api *platformsdk.ClientWithResponses, org, bot, thread string) ([]EmailSend, error) {
	sends := []EmailSend{}
	params := &platformsdk.ListBotEmailSendsParams{Thread: &thread}
	for {
		resp, err := api.ListBotEmailSendsWithResponse(ctx, org, bot, params)
		if err != nil {
			return nil, errorx.Wrap(err, "read what waits to be sent", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, emailRefusal(resp.HTTPResponse, resp.Body)
		}
		for _, s := range resp.JSON200.Sends {
			sends = append(sends, sendOf(s))
		}
		if params.PageToken = resp.JSON200.NextPageToken; params.PageToken == nil {
			return sends, nil
		}
	}
}

// AnswerEmailSend presses on a send of org's bot, by the signed-in
// person's own session.
func (c *Client) AnswerEmailSend(ctx context.Context, org, bot, send string, a EmailAnswer) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.AnswerBotEmailSendWithResponse(ctx, org, bot, send, platformsdk.EmailSendAnswer{
		Answer: platformsdk.EmailSendAnswerAnswer(a.Answer), Revision: a.Revision, ToReplyTo: &a.ToReplyTo,
	})
	if err != nil {
		return errorx.WrapWithCode(err, codeEmailAnswerUnknown, "answer what waits to be sent", nil, errorx.KindUnavailable)
	}
	if resp.JSON200 != nil {
		return nil
	}
	err = emailRefusal(resp.HTTPResponse, resp.Body)
	var r refused
	if resp.StatusCode() >= http.StatusInternalServerError && errors.As(err, &r) && r.code == "" {
		return errorx.WrapWithCode(err, codeEmailAnswerUnknown, "answer what waits to be sent", nil, errorx.KindUnavailable)
	}
	return err
}

// EmailFile names an attachment: of the email, or else of the send.
type EmailFile struct {
	Email      string `json:"email"`
	Send       string `json:"send"`
	Attachment string `json:"attachment"`
	// Name is its writer's, offered as the name to save it by.
	Name string `json:"name"`
}

// EmailAttachment reads an attachment of the email of org's bot, which
// the caller closes.
func (c *Client) EmailAttachment(ctx context.Context, org, bot string, file EmailFile) (io.ReadCloser, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	var resp *http.Response
	if file.Send != "" {
		resp, err = api.GetBotEmailSendAttachment(ctx, org, bot, file.Send, file.Attachment)
	} else {
		resp, err = api.GetBotEmailAttachment(ctx, org, bot, file.Email, file.Attachment)
	}
	if err != nil {
		return nil, errorx.Wrap(err, "read the attachment", errorx.KindUnavailable)
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}
	defer func() { _ = resp.Body.Close() }()
	body := &bytes.Buffer{}
	if _, err := io.CopyN(body, resp.Body, maxProblem); err != nil && err != io.EOF {
		return nil, errorx.Wrap(err, "read the attachment", errorx.KindUnavailable)
	}
	return nil, emailRefusal(resp, body.Bytes())
}

// maxProblem is the most bytes read of an answer that says why not.
const maxProblem = 64 << 10

func mailbox(m platformsdk.EmailMailbox) Mailbox {
	return Mailbox{Name: text(m.Name), Address: m.Address, ASCII: text(m.Ascii)}
}

func mailboxes(all *[]platformsdk.EmailMailbox) []Mailbox {
	out := []Mailbox{}
	for _, m := range held(all) {
		out = append(out, mailbox(m))
	}
	return out
}

func attachments(all *[]platformsdk.EmailAttachment) []EmailAttachment {
	out := []EmailAttachment{}
	for _, a := range held(all) {
		out = append(out, EmailAttachment{ID: a.Id, Name: text(a.Name), Size: held(a.Size), Kept: held(a.Kept)})
	}
	return out
}

func emailOf(e platformsdk.Email) Email {
	out := Email{
		ID: e.Id, At: e.At, Out: held(e.Direction) == platformsdk.EmailOut, From: mailbox(held(e.From)),
		To: mailboxes(e.To), Cc: mailboxes(e.Cc), Subject: text(e.Subject), Text: text(e.Text),
		Attachments: attachments(e.Attachments), SenderKnown: held(e.SenderKnown), Truncated: held(e.Truncated),
		Virus: held(e.Virus), Send: text(e.Send),
	}
	if e.ReplyTo != nil {
		to := mailbox(*e.ReplyTo)
		out.ReplyTo = &to
	}
	return out
}

func sendOf(s platformsdk.EmailSend) EmailSend {
	out := EmailSend{
		ID: s.Id, At: held(s.CreatedAt), State: string(s.State), Revision: held(s.Revision),
		From: Mailbox{Name: text(s.FromName), Address: held(s.From).Address}, To: []EmailSentTo{}, ReplyTo: text(s.ReplyTo),
		Subject: text(s.Subject), Text: text(s.Text), Attachments: attachments(s.Attachments), Why: []string{}, AskedBy: []string{},
		Deleted: s.ContentDeletedAt != nil, Again: s.Again != nil,
	}
	for _, to := range held(s.To) {
		out.To = append(out.To, EmailSentTo{Address: to.Address, ASCII: text(to.Ascii), Returned: held(to.Returned)})
	}
	for _, why := range held(s.Why) {
		out.Why = append(out.Why, string(why))
	}
	for _, who := range held(s.AskedBy) {
		out.AskedBy = append(out.AskedBy, text(who.Name))
	}
	return out
}
