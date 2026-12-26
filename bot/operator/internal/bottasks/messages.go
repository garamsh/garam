package bottasks

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// place is what the tools of hubtool reach as the bot, whose posts in a room are signed name.
func (t tasks) place(name string) hubtool.Place {
	return hubtool.Place{Messages: messages{t}, Contacts: contacts{t}, Skills: skills{t}, Cowork: cowork{as: t, name: name}, Comments: comments{t}, Asks: asks{t}}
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

// mailBody is mail to anyone. InReplyTo is of mail to a team alone, the answer of its that this writes back to.
type mailBody struct {
	Body      string `json:"body"`
	InReplyTo string `json:"inReplyTo,omitempty"`
}

type chatDraft struct {
	To        string `json:"to"`
	Body      string `json:"body"`
	RepliedTo string `json:"repliedTo,omitempty"`
}

// sentMail is what garam answers of a message it took. ReceivedBy is of mail to a team alone.
type sentMail struct {
	ID         string               `json:"id"`
	ReceivedBy *hubtool.ContactName `json:"receivedBy"`
}

// teamPages is how many pages of a hundred the mail of the teams a bot receives for is read from.
const teamPages = 10

// Send implements hubtool.Messages.
func (m messages) Send(ctx context.Context, d hubtool.Message) (hubtool.Sent, error) {
	to, err := hubtool.AddresseeOf(m.as.grn, d)
	if err != nil {
		return hubtool.Sent{}, err
	}
	c := call{method: http.MethodPost, scope: []string{scopeSend}, body: mailBody{Body: d.Text}, by: garamItself}
	switch {
	case d.Kind == hubtool.KindChat:
		c.path, err = m.as.path("/registered-bots/" + m.as.slug + "/chat/messages")
		c.body = chatDraft{To: d.To, Body: d.Text, RepliedTo: d.ReplyTo}
	case to.Team:
		// garam names who receives to one that may read the team.
		c.path, err = m.as.path("/groups/{}/mail", to.Slug)
		c.scope, c.body = []string{scopeSend, scopeGroups}, mailBody{Body: d.Text, InReplyTo: d.ReplyTo}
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
	var made sentMail
	if err := m.as.send(ctx, c, &made); err != nil {
		return hubtool.Sent{}, err
	}
	out := hubtool.Sent{ID: made.ID, State: hubtool.StateSent}
	if to.Team {
		out.Note = hubtool.TeamNote(d.To, made.ReceivedBy)
	}
	return out, nil
}

// writer is who wrote the mail id. garam lists the bot's own mail until it is taken and tells of it no more, so
// whose the bot was shown is kept. A team's is listed until it is answered.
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
	received, _, err := m.TeamMail(ctx)
	if err != nil {
		return "", err
	}
	for _, one := range received {
		if one.ID == id {
			return one.Writer(), nil
		}
	}
	return "", hubtool.ErrNoWriter
}

// Inbox implements hubtool.Messages: the mail the bot has not read, which is what garam lists.
func (m messages) Inbox(ctx context.Context) ([]hubtool.Mail, error) {
	listed, err := m.list(ctx, nil)
	if err != nil {
		return nil, err
	}
	out := make([]hubtool.Mail, 0, len(listed.Mail))
	for _, one := range listed.Mail {
		out = append(out, one.Mail())
	}
	m.as.service.wrote(m.as.grn, out)
	return out, nil
}

// TeamMail implements hubtool.Messages. A garam of before a team's mail lists the bot's own alone.
func (m messages) TeamMail(ctx context.Context) ([]hubtool.Mail, bool, error) {
	var out []hubtool.Mail
	query := url.Values{"teamMail": {"true"}}
	for range teamPages {
		listed, err := m.list(ctx, query)
		if err != nil {
			return nil, false, err
		}
		out = append(out, hubtool.Received(listed.Mail)...)
		if listed.Next == "" {
			return out, false, nil
		}
		query.Set("pageToken", listed.Next)
	}
	return out, true, nil
}

type mailPage struct {
	Mail []hubtool.OrgMail `json:"mail"`
	Next string            `json:"nextPageToken"`
}

// list answers a page of the mail that waits for the bot.
func (m messages) list(ctx context.Context, query url.Values) (mailPage, error) {
	var page mailPage
	path, err := m.as.path("/registered-bots/" + m.as.slug + "/mail")
	if err != nil {
		return page, err
	}
	err = m.as.send(ctx, call{method: http.MethodGet, path: path, query: query, scope: []string{scopeSend}, by: garamItself}, &page)
	return page, err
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
