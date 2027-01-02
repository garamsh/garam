package bottool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// crew is the owner, three bots of theirs and one registered with an
// organization, guest, with who stands for that organization.
type crew struct{}

func (crew) List(context.Context) ([]participant.Participant, error) {
	bot := func(id, name, role string) participant.Participant {
		return participant.Participant{ID: id, Kind: participant.KindBot, Name: name, Role: role}
	}
	return []participant.Participant{
		bot("mira", "Mira", "Writes the weekly report"),
		bot("noor", "Noor", "Refunds card payments"),
		bot("n00r", "N0or", "Translates documents"),
		bot("guest", "Guest", "Refunds card payments"),
		{ID: participant.OwnerID, Kind: participant.KindPerson, Name: "Ada"},
		{ID: "org:acme", Kind: participant.KindPerson, Name: "acme"},
	}, nil
}

func onlyGuest(_ context.Context, bot string) (bool, error) { return bot == "guest", nil }

type said struct {
	Own, Found []struct {
		ID, Kind, Name, About, Match string
		SendBy                       []string
		Alike                        bool
		AnswersFor                   *struct{ ID string }
	}
	More, MoreOwn bool
	Note          string
}

func ask(t *testing.T, s bottool.Service, bot, name, arguments string) said {
	t.Helper()
	answer := s.Call(t.Context(), bottool.Call{Bot: bot, Task: "t1", Name: name, Arguments: json.RawMessage(arguments)})
	require.False(t, answer.Failed, answer.Text)
	var out said
	require.NoError(t, json.Unmarshal([]byte(answer.Text), &out))
	return out
}

func TestContacts_OfAPersonalBotAreTheOwnerAndTheirOtherBots(t *testing.T) {
	mail := func(from, to string, ago time.Duration) message.Mail {
		return message.Mail{Message: message.Message{Sender: from, Recipient: to, SentAt: time.Now().Add(-ago)}}
	}
	kept := &messages{exchanged: []message.Mail{
		mail("n00r", "mira", 40*24*time.Hour), mail("mira", participant.OwnerID, time.Hour), mail("noor", "mira", time.Minute),
	}}
	s := bottool.NewService(kept, crew{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, onlyGuest)

	list := ask(t, s, "mira", bottool.ListContacts, `{}`)
	require.Len(t, list.Own, 3, "neither itself, nor a registered bot, nor who stands for its organization")
	noor, owner, look := list.Own[0], list.Own[1], list.Own[2]
	assert.Equal(t, participant.OwnerID, owner.ID)
	assert.Equal(t, []string{bottool.SendMail, bottool.SendChat}, owner.SendBy)
	assert.Equal(t, "n00r", look.ID)
	assert.Equal(t, "noor", noor.ID)
	assert.Equal(t, []string{bottool.SendMail}, noor.SendBy, "a chat to a bot is refused")
	assert.Equal(t, "> Refunds card payments", noor.About)
	assert.Equal(t, participant.OwnerID, noor.AnswersFor.ID)

	found := ask(t, s, "mira", bottool.FindContacts, `{"query":["refund a card payment"]}`)
	require.Len(t, found.Found, 1, "a registered bot of the same work is not found")
	assert.Equal(t, "noor", found.Found[0].ID)
	assert.Equal(t, "close", found.Found[0].Match)
	assert.True(t, found.Found[0].Alike, "N0or looks the same")

	assert.Empty(t, ask(t, s, "mira", bottool.FindContacts, `{"query":["Noor"],"kind":"person"}`).Found)
	none := ask(t, s, "mira", bottool.FindContacts, `{"query":["spaceship"]}`)
	assert.Equal(t, hubtool.Nobody, none.Note)
	assert.True(t, s.Call(t.Context(), call(bottool.FindContacts, `{"team":"x"}`)).Failed)
}

// throng is forty bots with a long role each.
type throng struct{}

func (throng) List(context.Context) (all []participant.Participant, _ error) {
	for i := range 40 {
		all = append(all, participant.Participant{
			ID: fmt.Sprintf("b%02d", i), Kind: participant.KindBot, Name: fmt.Sprintf("Bot %02d", i), Role: strings.Repeat("가", 300),
		})
	}
	return all, nil
}

func TestContacts_OfAPersonalBotAreBounded(t *testing.T) {
	s := bottool.NewService(&messages{}, throng{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)
	list := ask(t, s, "b00", bottool.ListContacts, `{}`)
	assert.Len(t, list.Own, 30)
	assert.True(t, list.MoreOwn)
	assert.Equal(t, "> "+strings.Repeat("가", 200), list.Own[0].About)
	found := ask(t, s, "b00", bottool.FindContacts, `{"query":["Bot"]}`)
	assert.LessOrEqual(t, len(found.Found), 5)
}

func TestContacts_OfAPersonalBotNeedToKnowWhoIsRegistered(t *testing.T) {
	s := bottool.NewService(&messages{}, crew{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
		func(_ context.Context, bot string) (bool, error) {
			if bot == "guest" {
				return false, errors.New("the table is locked")
			}
			return false, nil
		})
	assert.True(t, s.Call(t.Context(), call(bottool.ListContacts, `{}`)).Failed)
}

// organization is what the registered bots' contacts were asked for.
type organization struct {
	bottool.Contacts
	written []hubtool.Message
	to      []hubtool.Addressee
}

func (*organization) TeamMail(context.Context, string) ([]hubtool.Mail, bool, error) {
	return nil, false, nil
}

func (*organization) List(context.Context, string) (hubtool.ContactList, error) {
	return hubtool.ContactList{Own: []hubtool.Contact{{ID: "grn:acme/iam/bot/refund", Kind: hubtool.ContactBot}}}, nil
}

func (*organization) Self(context.Context, string) (string, error) {
	return "grn:acme/iam/bot/reg-1f", nil
}

func (o *organization) Write(_ context.Context, _ string, to hubtool.Addressee, m hubtool.Message) (hubtool.Sent, error) {
	o.written, o.to = append(o.written, m), append(o.to, to)
	return hubtool.Sent{ID: "g1", State: hubtool.StateSent}, nil
}

// desk is the messages of a bot whose mail to its organization waits
// for the owner where held, and who is asked by the owner where owners.
type desk struct {
	*messages
	held, owners bool
	reached      []string
	drafts       []message.Draft
	inbox        []message.Mail
}

func (d *desk) Inbox(context.Context, string) ([]message.Mail, error) { return d.inbox, nil }

func (d *desk) OwnersChat(context.Context, string, string) (bool, error) { return d.owners, nil }

func (d *desk) ReachInTask(_ context.Context, _, task, to string) (bool, error) {
	if task == "" {
		return false, message.ErrNoTask
	}
	d.reached = append(d.reached, to)
	return d.held, nil
}

func (d *desk) Send(_ context.Context, m message.Draft) (message.Message, error) {
	d.drafts = append(d.drafts, m)
	return message.Message{ID: "l1", State: message.StateSent}, nil
}

// overDesk is guest's calls over d and the organization they reach.
func overDesk(t *testing.T, d *desk) (*organization, func(name, arguments string) bottool.Answer) {
	d.messages = &messages{}
	o := &organization{}
	s := bottool.NewService(d, crew{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, onlyGuest,
		bottool.WithContacts(o), bottool.WithChannels(func(context.Context, string) (string, error) { return "org:acme", nil }),
		bottool.WithRemotes(func(_ context.Context, bot, message string) (string, error) { return bot + "-" + message, nil }))
	return o, func(name, arguments string) bottool.Answer {
		return s.Call(t.Context(), bottool.Call{Bot: "guest", Task: "t1", Name: name, Arguments: json.RawMessage(arguments)})
	}
}

// brought is mail id as the carrier keeps it, from the writer named by
// the identifier garam's GRN ends in.
func brought(id, writer string) message.Mail {
	return message.Mail{Message: message.Message{
		ID: id, Sender: "org:acme", Recipient: "guest", Body: writer[strings.LastIndex(writer, "/")+1:] + ":\nNow?",
	}}
}

func TestContacts_AnAnswerGoesToWhoWroteTheMail(t *testing.T) {
	hubtooltest.RunAnswers(t, func(t *testing.T, id, writer string) hubtooltest.Mailed {
		d := &desk{inbox: []message.Mail{brought(id, writer)}}
		_, do := overDesk(t, d)
		return hubtooltest.Mailed{
			Call: func(tool, arguments string) (string, error) {
				a := do(tool, arguments)
				if a.Failed {
					return "", errors.New(a.Text)
				}
				return a.Text, nil
			},
			Answers: func() int { return len(d.drafts) },
		}
	})

	// Nothing carries an answer to mail that another brought, whoever it
	// names on its first line.
	for _, sender := range []string{participant.OwnerID, "org:other"} {
		d := &desk{inbox: []message.Mail{{Message: message.Message{ID: "m1", Sender: sender, Body: "kim:\nhi"}}}}
		_, do := overDesk(t, d)
		for _, to := range []string{"grn:root/iam/user/kim", "grn:root/iam/user/owner", "org:acme", "org:other"} {
			a := do(bottool.SendMail, `{"to":"`+to+`","text":"yes","replyTo":"m1"}`)
			assert.True(t, a.Failed, "%s to %s", sender, to)
			assert.Contains(t, a.Text, "did not come from your organization")
		}
		assert.Empty(t, d.drafts)
	}
	d := &desk{inbox: []message.Mail{brought("m1", "grn:root/iam/user/kim")}}
	_, do := overDesk(t, d)
	a := do(bottool.SendMail, `{"to":"org:acme","text":"yes","replyTo":"m1"}`)
	assert.False(t, a.Failed, "whom the inbox says it is from: %s", a.Text)
	assert.Len(t, d.drafts, 1)
}

// TestContacts_AnAnswerToATeamsAnswerGoesToTheTeamByGaram holds that it
// is mail to the team over the id garam knows, whomever of the two the
// bot names, and passes the check of what the bot writes on its own.
func TestContacts_AnAnswerToATeamsAnswerGoesToTheTeamByGaram(t *testing.T) {
	const team = "grn:acme/iam/group/refunds"
	mail := func(line string) []message.Mail {
		return []message.Mail{{Message: message.Message{ID: "m1", Sender: "org:acme", Recipient: "guest", Body: line + ":\nDone"}}}
	}
	for _, line := range []string{team, team + " (kim)"} {
		d := &desk{inbox: mail(line)}
		o, do := overDesk(t, d)
		for _, to := range []string{team, "org:acme"} {
			a := do(bottool.SendMail, `{"to":"`+to+`","text":"Thanks","replyTo":"m1"}`)
			require.False(t, a.Failed, a.Text)
		}
		want := hubtool.Message{Kind: hubtool.KindMail, To: team, Text: "Thanks", ReplyTo: "guest-m1"}
		assert.Equal(t, []hubtool.Message{want, want}, o.written)
		assert.Equal(t, hubtool.Addressee{Slug: "refunds", Team: true}, o.to[0])
		assert.Empty(t, d.drafts, "the carrier takes none of it")
		assert.Len(t, d.reached, 2)

		a := do(bottool.SendMail, `{"to":"grn:root/iam/user/kim","text":"Thanks","replyTo":"m1"}`)
		assert.True(t, a.Failed)
		assert.Contains(t, a.Text, "did not write mail")
	}
}

func TestContacts_ARegisteredBotWritesToOneByGaram(t *testing.T) {
	const seat = `{"to":"grn:acme/iam/seat/2e","text":"hi"}`

	allowed := &desk{inbox: []message.Mail{brought("m1", "grn:root/iam/user/kim")}}
	o, do := overDesk(t, allowed)
	list := do(bottool.ListContacts, `{}`)
	assert.Contains(t, list.Text, "grn:acme/iam/bot/refund")
	assert.NotContains(t, list.Text, "Noor", "none of the owner's bots")
	sent := do(bottool.SendMail, seat)
	require.False(t, sent.Failed, sent.Text)
	assert.JSONEq(t, `{"id":"g1","state":"sent"}`, sent.Text)
	assert.Equal(t, []hubtool.Addressee{{Slug: "2e", Seat: true}}, o.to)
	assert.Equal(t, []string{"org:acme"}, allowed.reached, "it counts as the bot's mail to its organization")
	assert.False(t, do(bottool.SendChat, `{"to":"grn:root/iam/user/kim","text":"hi"}`).Failed)
	assert.Empty(t, allowed.drafts)

	assert.True(t, do(bottool.SendMail, `{"to":"grn:acme/iam/seat/1f","text":"hi"}`).Failed, "its own seat")
	assert.Len(t, allowed.reached, 2, "what garam takes from nobody is not counted")

	answer := do(bottool.SendMail, `{"to":"grn:root/iam/user/kim","text":"hi","replyTo":"m1"}`)
	require.False(t, answer.Failed, answer.Text)
	require.Len(t, allowed.drafts, 1, "an answer goes back the way its mail came")
	assert.Equal(t, "org:acme", allowed.drafts[0].Recipient)
	assert.Equal(t, "m1", allowed.drafts[0].RepliedTo)

	held := &desk{held: true}
	o, do = overDesk(t, held)
	refused := do(bottool.SendMail, seat)
	assert.True(t, refused.Failed)
	assert.Contains(t, refused.Text, "your owner has not allowed you")
	assert.Empty(t, o.written)

	held.owners = true
	assert.False(t, do(bottool.SendMail, seat).Failed, "in the owner's chat the owner asked for it")
	assert.Len(t, o.written, 1)
}

func (*organization) Lookup(_ context.Context, _ string, ids []string) (map[string]hubtool.Contact, error) {
	out := map[string]hubtool.Contact{}
	for _, id := range ids {
		if id != "gone" {
			out[id] = hubtool.Contact{ID: id, Name: "Name of " + id}
		}
	}
	return out, nil
}

// A registered bot's contacts are asked for by ID, not read from a page
// of the list, which is not all of them.
func TestReachable_ARegisteredBotsContactsAreLookedUpByID(t *testing.T) {
	restricted := func(context.Context, string) (bool, error) { return true, nil }

	names, err := bottool.Reachable(t.Context(), nil, restricted, &organization{}, "mira",
		[]string{"past the first page", "gone"})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"past the first page": "Name of past the first page"}, names)
}
