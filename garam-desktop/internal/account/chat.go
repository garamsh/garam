package account

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// ChatBot is a bot an organization placed on a cluster that the
// signed-in person may chat with, and where it runs (ADR-0303).
type ChatBot struct {
	// GRN is `grn:<org>/iam/bot/<declaration id>`, which a chat to it
	// names.
	GRN       string `json:"grn"`
	Org       string `json:"org"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	// Instance is the GRN of the instance it runs on, and InstanceName
	// what the organization calls it.
	Instance     string `json:"instance"`
	InstanceName string `json:"instanceName"`
	// AI is what the bot runs on, nil where garam does not say.
	AI *BotAI `json:"ai,omitempty"`
}

// BotAI is which AI runs a bot, as garam answers it (ADR-0394 decision
// 19).
type BotAI struct {
	Engine string `json:"engine"`
	// Company is empty where it is not known, and Model where the engine
	// chooses.
	Company string `json:"company"`
	Model   string `json:"model"`
}

func botAI(a *platformsdk.BotAI) *BotAI {
	if a == nil {
		return nil
	}
	return &BotAI{Engine: a.Engine, Company: text(a.Company), Model: text(a.Model)}
}

// ChatMessage is one message of an organization's chat.
type ChatMessage struct {
	ID string
	// Sender and Recipient are the GRNs of a member or a bot.
	Sender    string
	Recipient string
	Body      string
	// RepliedTo is the message this one answers, empty for none.
	RepliedTo string
	// Quoted is the message RepliedTo names, nil where the platform gives
	// none.
	Quoted *ChatQuote
	// ContentFrom names the services whose content the message holds.
	ContentFrom []message.ContentSource
	SentAt      time.Time
	// RequestID is the name a message of the person's was sent with,
	// empty where it had none.
	RequestID string
	// Failure is what the task a bot's answer ends failed for, nil where it
	// did not or the platform does not say.
	Failure *ChatFailure
}

// ChatFailure is what a bot's task failed for (ADR-0491).
type ChatFailure struct {
	Reason string
	// Alone says that the bot had said nothing before: the message's body
	// is an English sentence of the reason alone.
	Alone bool
}

// ChatQuote is the message a reply answers: who wrote it, how it
// starts, and whether the reply only says it again.
type ChatQuote struct {
	Sender string
	Body   string
	Again  bool
	// Quoted is what the message said again quotes, nil where it quotes
	// nothing or the platform gives none.
	Quoted *ChatSaid
}

// ChatSaid is who wrote a quoted message and how it starts.
type ChatSaid struct {
	Sender string
	Body   string
}

func chatMessage(m platformsdk.ChatMessage) ChatMessage {
	out := ChatMessage{ID: m.Id, Sender: m.Sender, Recipient: m.Recipient, Body: m.Body, SentAt: m.SentAt}
	out.ContentFrom = contentFrom(m.ContentFrom)
	if m.RepliedTo != nil {
		out.RepliedTo = *m.RepliedTo
	}
	if q := m.Quoted; q != nil {
		out.Quoted = &ChatQuote{Sender: q.Sender, Body: q.Body, Again: q.Again}
		if said := q.Quoted; said != nil {
			out.Quoted.Quoted = &ChatSaid{Sender: said.Sender, Body: said.Body}
		}
	}
	if m.RequestId != nil {
		out.RequestID = *m.RequestId
	}
	if f := m.Failure; f != nil {
		out.Failure = &ChatFailure{Reason: f.Reason, Alone: f.Alone}
	}
	return out
}

func contentFrom(sources *[]platformsdk.ContentSource) []message.ContentSource {
	if sources == nil {
		return nil
	}
	out := make([]message.ContentSource, 0, len(*sources))
	for _, s := range *sources {
		a := s.Attribution
		out = append(out, message.ContentSource{Name: a.Name, URL: a.Url, Mark: a.Mark})
	}
	return out
}

// ChatBots lists the bots org placed on its clusters that the signed-in
// person may chat with, in the order the platform sorts them.
func (c *Client) ChatBots(ctx context.Context, org string) ([]ChatBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListChatBotsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the bots to chat with", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	bots := make([]ChatBot, 0, len(resp.JSON200.Bots))
	for _, b := range resp.JSON200.Bots {
		bots = append(bots, ChatBot{
			GRN: b.Grn, Org: org, Name: b.Name, Namespace: b.Namespace,
			Instance: b.Instance, InstanceName: b.InstanceName, AI: botAI(b.Ai),
		})
	}
	return bots, nil
}

// PostChat says body to the member or bot to in org's chat, as the
// signed-in person, answering the message repliedTo where that is one.
// requestID names this message: said again under it, it is kept once.
func (c *Client) PostChat(ctx context.Context, org, to, body, repliedTo, requestID string) (ChatMessage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return ChatMessage{}, err
	}
	draft := platformsdk.ChatDraft{To: to, Body: body, RequestId: &requestID}
	if repliedTo != "" {
		draft.RepliedTo = &repliedTo
	}
	resp, err := api.PostChatMessageWithResponse(ctx, org, draft)
	if err != nil {
		return ChatMessage{}, errorx.Wrap(err, "send the chat", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return ChatMessage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return chatMessage(*resp.JSON201), nil
}

// ChatMessages answers a page of the signed-in person's chat with the
// member or bot with in org, oldest first: the latest where pageToken is
// empty, and next, which reads the page before it, empty at the start of
// the chat. suggestion is what the person might say next to a bot, which
// the latest page alone has (ADR-0424).
func (c *Client) ChatMessages(ctx context.Context, org, with, pageToken string) (said []ChatMessage, next, suggestion string, err error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, "", "", err
	}
	params := &platformsdk.ListChatMessagesParams{With: with}
	if pageToken != "" {
		params.PageToken = &pageToken
	}
	resp, err := api.ListChatMessagesWithResponse(ctx, org, params)
	if err != nil {
		return nil, "", "", errorx.Wrap(err, "read the chat", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, "", "", refusal(resp.HTTPResponse, resp.Body)
	}
	said = make([]ChatMessage, 0, len(resp.JSON200.Messages))
	for _, m := range resp.JSON200.Messages {
		said = append(said, chatMessage(m))
	}
	if token := resp.JSON200.NextPageToken; token != nil {
		next = *token
	}
	if s := resp.JSON200.Suggestion; s != nil {
		suggestion = *s
	}
	return said, next, suggestion, nil
}
