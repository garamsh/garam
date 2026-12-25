package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

const clusterHelper = "grn:acme/iam/bot/decl-helper"

// platformChat keeps the organization chat as the platform does, for
// the one bot of acme the person may chat with.
type platformChat struct {
	// earlier are the older pages, by the token that reads each.
	earlier map[string][]account.ChatMessage
	said    []account.ChatMessage
	// asked is the organization each list of chats was read for, ""
	// for every one, and read is what was marked read.
	asked []string
	read  []string
	// changed is what was named, archived or deleted.
	changed []string
	// suggestion is what the latest page suggests the person says next.
	suggestion string
	// unsuggested holds the bots the person turned suggestions off for.
	unsuggested map[string]bool
}

func (p *platformChat) Suggestions(_ context.Context, org, with string) (bool, error) {
	return !p.unsuggested[org+" "+with], nil
}

func (p *platformChat) SetSuggestions(_ context.Context, org, with string, on bool) error {
	if p.unsuggested == nil {
		p.unsuggested = map[string]bool{}
	}
	p.unsuggested[org+" "+with] = !on
	return nil
}

func (p *platformChat) SetChat(_ context.Context, org, with string, name *string, _ *bool) error {
	change := org + " " + with
	if name != nil {
		change += " " + *name
	}
	p.changed = append(p.changed, change)
	return nil
}

func (p *platformChat) DeleteChat(_ context.Context, org, with string) error {
	p.changed = append(p.changed, "delete "+org+" "+with)
	return nil
}

func (p *platformChat) MyOrgChats(_ context.Context, only string, _ []string) (account.OrgChats, error) {
	p.asked = append(p.asked, only)
	return account.OrgChats{Chats: []account.OrgChat{{Org: "acme", With: clusterHelper}}}, nil
}

func (p *platformChat) ReadChat(_ context.Context, org, with, upTo string) error {
	p.read = append(p.read, org+" "+with+" "+upTo)
	return nil
}

func (p *platformChat) ChatBots(_ context.Context, org string) ([]account.ChatBot, error) {
	if org != "acme" {
		return nil, nil
	}
	return []account.ChatBot{{GRN: clusterHelper, Org: "acme", Name: "helper", InstanceName: "default"}}, nil
}

func (p *platformChat) PostChat(
	_ context.Context, org, to, body, repliedTo string,
) (account.ChatMessage, error) {
	if org != "acme" || to != clusterHelper {
		return account.ChatMessage{}, errors.New("refused")
	}
	m := account.ChatMessage{
		ID: "m-1", Sender: "grn:root/iam/user/u-1", Recipient: to, Body: body,
		SentAt: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), RepliedTo: repliedTo,
	}
	p.said = append(p.said, m, account.ChatMessage{
		ID: "m-2", Sender: to, Recipient: m.Sender, Body: "on it", SentAt: m.SentAt.Add(time.Minute),
	})
	return m, nil
}

func (p *platformChat) ChatMessages(
	_ context.Context, _, _, pageToken string,
) ([]account.ChatMessage, string, string, error) {
	if pageToken != "" {
		return p.earlier[pageToken], "", "", nil
	}
	next := ""
	if len(p.earlier) > 0 {
		next = "older"
	}
	return p.said, next, p.suggestion, nil
}

// noHub fails a test that reaches the hub's messages.
type noHub struct {
	message.Service
	t *testing.T
}

func (n noHub) Send(context.Context, message.Draft) (message.Message, error) {
	n.t.Fatal("a chat to a bot on a cluster reached the hub")
	return message.Message{}, nil
}

func TestMessageService_ListsTheOrganizationsClusterBotsToChatWith(t *testing.T) {
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), &platformChat{})

	bots, err := s.ChatBots(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, bots, 1)
	assert.Equal(t, clusterHelper, bots[0].GRN)
	assert.Equal(t, "default", bots[0].InstanceName, "each bot names where it runs")
}

func TestMessageService_ChatsWithAClusterBotOnThePlatformAndNotInTheHub(t *testing.T) {
	chat := &platformChat{}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chat)

	sent, err := s.SendMessage(t.Context(), clusterHelper, "summarize the release", "")
	require.NoError(t, err)
	assert.Equal(t, message.Message{
		ID: "m-1", Kind: message.KindChat, Sender: participant.OwnerID, Recipient: clusterHelper,
		Body: "summarize the release", SentAt: chat.said[0].SentAt, State: message.StateSent,
	}, sent)

	got, err := s.Conversation(t.Context(), clusterHelper)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, participant.OwnerID, got[0].Sender)
	assert.Equal(t, clusterHelper, got[1].Sender, "the bot's answer is the bot's")
	assert.Equal(t, participant.OwnerID, got[1].Recipient)

	_, err = s.CheckTasks(t.Context(), clusterHelper, "look at your tasks")
	require.NoError(t, err)
	assert.Equal(t, "look at your tasks", chat.said[2].Body)

	_, err = s.SendMessageWithFiles(t.Context(), clusterHelper, "with a file", "", []message.Upload{{Name: "a.txt"}})
	assert.ErrorIs(t, err, app.ErrClusterBotFiles)
}

func TestMessageService_ChatsWithNoClusterBotWhileSignedOut(t *testing.T) {
	s := app.NewMessageService(noHub{t: t})

	_, err := s.ChatBots(t.Context(), "acme")
	assert.ErrorIs(t, err, organization.ErrSignedOut)
	_, err = s.SendMessage(t.Context(), clusterHelper, "hi", "")
	assert.ErrorIs(t, err, organization.ErrSignedOut)
}

func TestMessageService_SendsAClusterBotsMessageAgainAsAReplyToIt(t *testing.T) {
	chats := &platformChat{}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chats)
	first, err := s.SendMessage(t.Context(), clusterHelper, "report", "")
	require.NoError(t, err)

	again, err := s.SendAgain(t.Context(), clusterHelper, first.ID)

	require.NoError(t, err)
	assert.Equal(t, "report", again.Body)
	assert.Equal(t, first.ID, again.RepliedTo)
}

func TestMessageService_QuotesAMessageOfAClusterBotsChat(t *testing.T) {
	chats := &platformChat{said: []account.ChatMessage{{
		ID: "m-9", Sender: "grn:root/iam/user/u-1", Recipient: clusterHelper, Body: "why?", RepliedTo: "m-8",
		Quoted: &account.ChatQuote{Sender: clusterHelper, Body: "sales rose"},
	}}}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chats)

	got, err := s.Conversation(t.Context(), clusterHelper)

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, &message.Quoted{Sender: clusterHelper, Body: "sales rose"}, got[0].Quoted)
}

func TestOrgChats_ReadsEveryOrganizationOrOne(t *testing.T) {
	chat := &platformChat{}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chat)

	_, err := s.OrgChats(t.Context(), []string{"acme"})
	require.NoError(t, err)
	_, err = s.ChatsOfOrg(t.Context(), "acme")
	require.NoError(t, err)

	assert.Equal(t, []string{"", "acme"}, chat.asked)
}

func TestReadOrgChat_MarksAClusterBotsChatInItsOrganization(t *testing.T) {
	chat := &platformChat{}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chat)

	require.NoError(t, s.ReadOrgChat(t.Context(), clusterHelper, "m1"))
	assert.Error(t, s.ReadOrgChat(t.Context(), "helper", "m1"))

	assert.Equal(t, []string{"acme " + clusterHelper + " m1"}, chat.read)
}

func TestMessageService_AClusterBotsChatIsNamedAndDeletedOnThePlatform(t *testing.T) {
	chat := &platformChat{}
	messages := app.WithClusterChat(app.NewMessageService(nil), chat)
	name := "Plans"

	require.NoError(t, messages.SetChat(t.Context(), clusterHelper, message.ChatChange{Name: &name}))
	_, err := messages.DeleteChat(t.Context(), clusterHelper)

	require.NoError(t, err)
	assert.Equal(t, []string{"acme " + clusterHelper + " Plans", "delete acme " + clusterHelper}, chat.changed)
}

func TestMessageService_ReadsAClusterBotsChatBackPastItsLatestPage(t *testing.T) {
	chats := &platformChat{earlier: map[string][]account.ChatMessage{
		"older": {{ID: "m-0", Sender: clusterHelper, Recipient: "grn:root/iam/user/u-1", Body: "before"}},
	}}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chats)

	latest, err := s.EarlierChat(t.Context(), clusterHelper, "")
	require.NoError(t, err)
	before, err := s.EarlierChat(t.Context(), clusterHelper, latest.Next)
	require.NoError(t, err)

	require.Len(t, before.Messages, 1)
	assert.Equal(t, "before", before.Messages[0].Body)
	assert.Equal(t, clusterHelper, before.Messages[0].Sender)
	assert.Empty(t, before.Next)
}

func TestMessageService_AClusterBotsLatestAnswerCarriesTheSuggestion(t *testing.T) {
	chats := &platformChat{suggestion: "run the tests", said: []account.ChatMessage{
		{ID: "m-1", Sender: "grn:root/iam/user/u-1", Recipient: clusterHelper, Body: "report"},
		{ID: "m-2", Sender: clusterHelper, Recipient: "grn:root/iam/user/u-1", Body: "done"},
	}}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chats)

	got, err := s.Conversation(t.Context(), clusterHelper)

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Empty(t, got[0].Suggestion)
	assert.Equal(t, "run the tests", got[1].Suggestion)
}

func TestMessageService_KeepsAClusterBotsSuggestionSettingOnThePlatform(t *testing.T) {
	chats := &platformChat{}
	s := app.WithClusterChat(app.NewMessageService(noHub{t: t}), chats)

	require.NoError(t, s.SetSuggestions(t.Context(), clusterHelper, false))
	on, err := s.Suggestions(t.Context(), clusterHelper)

	require.NoError(t, err)
	assert.False(t, on)
	assert.Equal(t, map[string]bool{"acme " + clusterHelper: true}, chats.unsuggested)
}
