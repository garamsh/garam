package account

import (
	"context"
	"net/http"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// How many pages of the cards that wait are read at most.
const cardPages = 4

// OrgCard is a card of a chat with a bot on a cluster, with what the
// platform names its organization and bot by, where it lists the cards
// of every organization.
type OrgCard struct {
	cardask.Card
	OrgName string `json:"orgName"`
	BotName string `json:"botName"`
}

// ChatCards answers the latest cards of the person's chat with the bot
// with in org, open or not. A platform that keeps none answers none.
func (c *Client) ChatCards(ctx context.Context, org, with string) ([]cardask.Card, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListChatCardsWithResponse(ctx, org, &platformsdk.ListChatCardsParams{With: with})
	if err != nil {
		return nil, errorx.Wrap(err, "read the chat's cards", errorx.KindUnavailable)
	}
	if resp.StatusCode() == http.StatusNotFound {
		return []cardask.Card{}, nil
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]cardask.Card, 0, len(resp.JSON200.Cards))
	for _, one := range resp.JSON200.Cards {
		out = append(out, chatCard(one))
	}
	return out, nil
}

// MyChatCards answers the cards that wait for the person in every
// organization. A platform that keeps none answers none.
func (c *Client) MyChatCards(ctx context.Context) ([]OrgCard, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	out := []OrgCard{}
	params := &platformsdk.ListMyChatCardsParams{}
	for range cardPages {
		resp, err := api.ListMyChatCardsWithResponse(ctx, params)
		if err != nil {
			return nil, errorx.Wrap(err, "read the cards that wait", errorx.KindUnavailable)
		}
		if resp.StatusCode() == http.StatusNotFound {
			break
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Cards {
			out = append(out, OrgCard{Card: chatCard(one), OrgName: text(one.OrgName), BotName: text(one.BotName)})
		}
		if resp.JSON200.NextPageToken == nil {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	return out, nil
}

// AnswerChatCard answers the card id of org's as the person saw it at
// revision. The platform says it in the chat itself.
func (c *Client) AnswerChatCard(
	ctx context.Context, org, id, revision string, a card.Answer,
) (cardask.Card, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return cardask.Card{}, err
	}
	draft := platformsdk.ChatCardAnswerDraft{
		Action: platformsdk.ChatCardAnswerDraftAction(a.Action), Revision: revision,
	}
	if a.Pick != "" {
		draft.Pick = &a.Pick
	}
	if len(a.Picks) > 0 {
		draft.Picks = &a.Picks
	}
	if a.Words != "" {
		draft.Words = &a.Words
	}
	resp, err := api.AnswerChatCardWithResponse(ctx, org, id, draft)
	if err != nil {
		return cardask.Card{}, errorx.Wrap(err, "answer the card", errorx.KindUnavailable)
	}
	if said := resp.ApplicationproblemJSON409; said != nil {
		switch text(said.Reason) {
		case "chat.answered":
			return cardask.Card{}, card.ErrAnswered
		case "chat.card_withdrawn":
			return cardask.Card{}, card.ErrWithdrawn
		case "chat.card_changed":
			return cardask.Card{}, card.ErrChanged
		}
	}
	if resp.JSON200 == nil {
		return cardask.Card{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return chatCard(resp.JSON200.Card), nil
}

// chatCard is c as the hub's own cards are.
func chatCard(c platformsdk.ChatCard) cardask.Card {
	out := cardask.Card{
		Card: card.Card{
			ID: c.Id, Kind: card.Kind(c.Kind), Message: c.Message, Revision: c.Revision,
			Context: text(c.Context), Multiple: c.Multiple != nil && *c.Multiple,
			State: card.State(c.State), AskedAt: c.AskedAt,
		},
		Bot: c.Bot, Task: c.Turn,
		ContentFrom: contentFrom(c.ContentFrom),
	}
	for _, one := range c.Choices {
		out.Choices = append(out.Choices, card.Choice{
			Const: one.Const, Title: one.Title, Note: text(one.Note),
			Recommended: one.Recommended != nil && *one.Recommended,
		})
	}
	for _, one := range c.Facts {
		out.Facts = append(out.Facts, card.Fact{Name: one.Name, Value: one.Value, Of: text(one.Of)})
	}
	if a := c.Answer; a != nil {
		out.Answer = &card.Answer{
			Action: card.Action(a.Action), Pick: text(a.Pick), Words: text(a.Words), By: a.By, At: a.At,
		}
		if a.Picks != nil {
			out.Answer.Picks = *a.Picks
		}
	}
	if t := c.Task; t != nil {
		out.RefKind, out.Ref = cardask.RefQuestion, t.Id
	}
	return out
}
