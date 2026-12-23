package account

import (
	"context"
	"errors"
	"net/http"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotContacts is the bottool.Contacts of an organization over the
// platform: each call presents the registered bot's delegated token, so
// the platform decides whom the bot is shown and may write to
// (ADR-0396, garam-server ADR-0394).
type BotContacts struct {
	Client *Client
	Acting Acting
}

var _ bottool.Contacts = BotContacts{}

// Contacts is the bottool.Contacts of the bots that act through p's
// client, each as itself.
func (p RegisteredBots) Contacts(acting Acting) bottool.Contacts {
	return BotContacts{Client: p.Client, Acting: acting}
}

// contactScope is what reading contacts needs: each kind of entry, its
// teams, whether it may be written to and whether it is there.
var contactScope = []string{
	"iam:org.member-list", "iam:bot.read", "iam:group.read", "iam:group.member-list", "iam:presence.read", actionMessageSend,
}

// contactStates asks for a bot at work as that, and not as online.
var contactStates = platformsdk.PresenceStates{"working"}

// garamRefused is why garam refused resp's call, as a bot is told it.
func garamRefused(resp *http.Response, body []byte) error {
	err, ok := refusal(resp, body).(refused)
	if !ok {
		return hubtool.Refused("garam", resp.StatusCode, "", "")
	}
	return hubtool.Refused("garam", err.status, err.code, err.detail)
}

// unanswered is garamRefused of a read, but for a garam that has no
// such route: only one it serves says what it could not find.
func unanswered(resp *http.Response, body []byte) error {
	if code, _, ok := errorx.CodeOf(refusal(resp, body)); ok && code == codeUnsupported {
		return hubtool.ErrNotAnswered
	}
	return garamRefused(resp, body)
}

// as is BotTasks.as for a read of contacts. A garam of before them
// refuses their scope first.
func (b BotContacts) as(ctx context.Context, bot string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	api, a, err := BotTasks(b).as(ctx, bot, contactScope...)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok && refusal.Code == "invalid_scope" {
		return nil, a, hubtool.ErrNotAnswered
	}
	return api, a, err
}

// Self implements bottool.Contacts.
func (b BotContacts) Self(ctx context.Context, bot string) (string, error) {
	return BotCowork(b).Self(ctx, bot)
}

// List implements bottool.Contacts.
func (b BotContacts) List(ctx context.Context, bot string) (hubtool.ContactList, error) {
	var out hubtool.ContactList
	api, a, err := b.as(ctx, bot)
	if err != nil {
		return out, err
	}
	resp, err := api.ListContactsWithResponse(ctx, a.Organization, &platformsdk.ListContactsParams{PresenceStates: &contactStates})
	if err != nil {
		return out, errorx.Wrap(err, "list the bot's contacts", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return out, unanswered(resp.HTTPResponse, resp.Body)
	}
	err = convert(*resp.JSON200, &out)
	return out, err
}

// Find implements bottool.Contacts.
func (b BotContacts) Find(ctx context.Context, bot string, s hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	var out hubtool.ContactsFound
	api, a, err := b.as(ctx, bot)
	if err != nil {
		return out, err
	}
	params := &platformsdk.SearchContactsParams{PresenceStates: &contactStates, Team: optional(s.Team)}
	if len(s.Wordings) > 0 {
		params.Q = &s.Wordings
	}
	if s.Kind != "" {
		kind := platformsdk.ContactKind(s.Kind)
		params.Kind = &kind
	}
	resp, err := api.SearchContactsWithResponse(ctx, a.Organization, params)
	if err != nil {
		return out, errorx.Wrap(err, "search the bot's contacts", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return out, unanswered(resp.HTTPResponse, resp.Body)
	}
	err = convert(*resp.JSON200, &out)
	return out, err
}

// Write implements bottool.Contacts.
func (b BotContacts) Write(ctx context.Context, bot string, to hubtool.Addressee, m hubtool.Message) (hubtool.Sent, error) {
	api, a, err := BotTasks(b).as(ctx, bot, actionMessageSend)
	if err != nil {
		return hubtool.Sent{}, err
	}
	body := platformsdk.BotMailBody{Body: m.Text}
	var (
		id     string
		answer *http.Response
		said   []byte
	)
	switch {
	case m.Kind == hubtool.KindChat:
		resp, sendErr := api.PostBotChatMessageWithResponse(ctx, a.Organization, a.Slug, platformsdk.ChatDraft{
			To: m.To, Body: m.Text, RepliedTo: optional(m.ReplyTo),
		})
		if err = sendErr; err == nil {
			if answer, said = resp.HTTPResponse, resp.Body; resp.JSON201 != nil {
				id = resp.JSON201.Id
			}
		}
	case to.Seat:
		resp, sendErr := api.SendSeatMailWithResponse(ctx, a.Organization, to.Slug, body)
		if err = sendErr; err == nil {
			if answer, said = resp.HTTPResponse, resp.Body; resp.JSON201 != nil {
				id = resp.JSON201.Id
			}
		}
	default:
		resp, sendErr := api.SendRegisteredBotMailWithResponse(ctx, a.Organization, to.Slug, body)
		if err = sendErr; err == nil {
			if answer, said = resp.HTTPResponse, resp.Body; resp.JSON201 != nil {
				id = resp.JSON201.Id
			}
		}
	}
	switch {
	case err != nil:
		return hubtool.Sent{}, lost(errorx.Wrap(err, "send the message", errorx.KindUnavailable))
	case id != "":
		return hubtool.Sent{ID: id, State: hubtool.StateSent}, nil
	case answer.StatusCode >= http.StatusBadRequest && answer.StatusCode < http.StatusInternalServerError:
		return hubtool.Sent{}, garamRefused(answer, said)
	}
	return hubtool.Sent{}, unsure{garamRefused(answer, said)}
}
