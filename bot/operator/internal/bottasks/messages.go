package bottasks

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// place is what the tools of hubtool reach as the bot, whose posts in a room are signed name.
func (t tasks) place(name string) hubtool.Place {
	return hubtool.Place{Messages: messages{t}, Contacts: contacts{t}, Cowork: cowork{as: t, name: name}, Comments: comments{t}}
}

// path is route below the organization's, with each {} the next of ids as one segment.
func (t tasks) path(route string, ids ...string) (string, error) {
	for _, id := range ids {
		at, err := segment(id)
		if err != nil {
			return "", err
		}
		route = strings.Replace(route, "{}", at, 1)
	}
	return "/v1/orgs/" + t.org + route, nil
}

// messages is the messages of one bot (hubtool.Messages): its mail with the bots of its organization and with
// the members who mail it, and what it says to a member in their chat. garam starts nothing for any of them.
type messages struct{ as tasks }

var _ hubtool.Messages = messages{}

// garamItself is who refuses a message.
const garamItself = "garam"

type mailBody struct {
	Body string `json:"body"`
}

type chatDraft struct {
	To        string `json:"to"`
	Body      string `json:"body"`
	RepliedTo string `json:"repliedTo,omitempty"`
}

// mail is one mail as garam's mail routes answer it: Bot holds it and Person is at its other end.
type mail struct {
	ID        string    `json:"id"`
	Bot       string    `json:"bot"`
	Person    string    `json:"person"`
	Body      string    `json:"body"`
	InReplyTo string    `json:"inReplyTo"`
	CreatedAt time.Time `json:"createdAt"`
	Standing  string    `json:"standing"`
}

// Send implements hubtool.Messages.
func (m messages) Send(ctx context.Context, d hubtool.Message) (hubtool.Sent, error) {
	to, err := hubtool.AddresseeOf(m.as.grn, d)
	if err != nil {
		return hubtool.Sent{}, err
	}
	c := call{method: http.MethodPost, scope: []string{scopeSend}, body: mailBody{d.Text}, by: garamItself}
	switch {
	case d.Kind == hubtool.KindChat:
		c.path, err = m.as.path("/registered-bots/" + m.as.slug + "/chat/messages")
		c.body = chatDraft{To: d.To, Body: d.Text, RepliedTo: d.ReplyTo}
	case d.ReplyTo != "":
		c.path, err = m.as.path("/registered-bots/"+m.as.slug+"/mail/{}/reply", d.ReplyTo)
	case to.Seat:
		c.path, err = m.as.path("/seats/{}/mail", to.Slug)
	default:
		c.path, err = m.as.path("/registered-bots/{}/mail", to.Slug)
	}
	if err != nil {
		return hubtool.Sent{}, err
	}
	if d.Kind == hubtool.KindMail && d.ReplyTo != "" {
		writer, err := m.writer(ctx, d.ReplyTo)
		if err != nil {
			return hubtool.Sent{}, err
		}
		if err := hubtool.CheckAnswer(writer, d); err != nil {
			return hubtool.Sent{}, err
		}
	}
	if err := m.as.service.reach(m.as.grn); err != nil {
		return hubtool.Sent{}, err
	}
	var made mail
	if err := m.as.send(ctx, c, &made); err != nil {
		return hubtool.Sent{}, err
	}
	return hubtool.Sent{ID: made.ID, State: hubtool.StateSent}, nil
}

// writer is who wrote the mail id. garam lists mail until it is taken and tells of it no more, so whose the
// bot was shown is kept.
func (m messages) writer(ctx context.Context, id string) (string, error) {
	if who := m.as.service.writer(m.as.grn, id); who != "" {
		return who, nil
	}
	if _, err := m.Inbox(ctx); err != nil {
		return "", err
	}
	if who := m.as.service.writer(m.as.grn, id); who != "" {
		return who, nil
	}
	return "", hubtool.ErrNoWriter
}

// Inbox implements hubtool.Messages: the mail the bot has not read, which is what garam lists.
func (m messages) Inbox(ctx context.Context) ([]hubtool.Mail, error) {
	path, err := m.as.path("/registered-bots/" + m.as.slug + "/mail")
	if err != nil {
		return nil, err
	}
	var listed struct {
		Mail []mail `json:"mail"`
	}
	if err := m.as.send(ctx, call{method: http.MethodGet, path: path, scope: []string{scopeSend}, by: garamItself}, &listed); err != nil {
		return nil, err
	}
	out := make([]hubtool.Mail, 0, len(listed.Mail))
	m.as.service.wrote(m.as.grn, listed.Mail)
	for _, one := range listed.Mail {
		out = append(out, hubtool.Mail{
			ID: one.ID, From: one.Person, ReplyTo: one.InReplyTo, Standing: one.Standing, SentAt: one.CreatedAt, Body: one.Body,
		})
	}
	return out, nil
}

// MarkRead implements hubtool.Messages. Mail that may have been taken is read as taken: one that was is
// listed no more, so the bot would never see it, and one that was not stays listed.
func (m messages) MarkRead(ctx context.Context, id string) error {
	path, err := m.as.path("/registered-bots/"+m.as.slug+"/mail/{}/taking", id)
	if err != nil {
		return err
	}
	err = m.as.send(ctx, call{method: http.MethodPost, path: path, scope: []string{scopeSend}, by: garamItself}, nil)
	if errors.Is(err, hubtool.ErrUnsure) {
		return nil
	}
	return err
}
