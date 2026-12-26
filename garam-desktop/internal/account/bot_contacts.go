package account

import (
	"context"
	"errors"
	"net/http"
	"slices"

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

// codeScopeUnknown is what garam refuses an exchange with whose scope
// names an action it does not know (garam-server ADR-0372). Nothing
// else about the app's exchanges is refused so.
const codeScopeUnknown = "invalid_request"

// as is BotTasks.as for a read of contacts. A garam of before them
// refuses their scope first.
func (b BotContacts) as(ctx context.Context, bot string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	api, a, err := BotTasks(b).as(ctx, bot, contactScope...)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok && refusal.Code == codeScopeUnknown {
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

// lookupAtMost is how many addresses garam takes in one lookup.
const lookupAtMost = 50

// Lookup implements bottool.Contacts.
func (b BotContacts) Lookup(ctx context.Context, bot string, ids []string) (map[string]hubtool.Contact, error) {
	out := map[string]hubtool.Contact{}
	if len(ids) == 0 {
		return out, nil
	}
	api, a, err := b.as(ctx, bot)
	if err != nil {
		return nil, err
	}
	for chunk := range slices.Chunk(ids, lookupAtMost) {
		resp, err := api.LookupContactsWithResponse(ctx, a.Organization,
			&platformsdk.LookupContactsParams{Id: chunk, PresenceStates: &contactStates})
		if err != nil {
			return nil, errorx.Wrap(err, "look up the bot's contacts", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, unanswered(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Entries {
			var c hubtool.Contact
			if err := convert(one.Contact, &c); err != nil {
				return nil, err
			}
			out[one.Id] = c
		}
	}
	return out, nil
}

// teamPages is how many pages of a hundred the mail of the teams a bot
// receives for is read from.
const teamPages = 10

// TeamMail implements bottool.Contacts. A garam of before a team's mail
// lists the bot's own alone.
func (b BotContacts) TeamMail(ctx context.Context, bot string) ([]hubtool.Mail, bool, error) {
	api, a, err := BotTasks(b).as(ctx, bot, actionMessageSend)
	if err != nil {
		return nil, false, err
	}
	var out []hubtool.Mail
	params := platformsdk.ListRegisteredBotMailParams{TeamMail: new(true)}
	for range teamPages {
		resp, err := api.ListRegisteredBotMailWithResponse(ctx, a.Organization, a.Slug, &params)
		if err != nil {
			return nil, false, errorx.Wrap(err, "list the mail of the bot's teams", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, false, garamRefused(resp.HTTPResponse, resp.Body)
		}
		var listed []hubtool.OrgMail
		if err := convert(resp.JSON200.Mail, &listed); err != nil {
			return nil, false, err
		}
		out = append(out, hubtool.Received(listed)...)
		if resp.JSON200.NextPageToken == nil {
			return out, false, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	return out, true, nil
}

// Write implements bottool.Contacts.
func (b BotContacts) Write(ctx context.Context, bot string, to hubtool.Addressee, m hubtool.Message) (hubtool.Sent, error) {
	scope := []string{actionMessageSend}
	if to.Team {
		// garam names who receives to one that may read the team.
		scope = append(scope, "iam:group.read")
	}
	api, a, err := BotTasks(b).as(ctx, bot, scope...)
	if err != nil {
		return hubtool.Sent{}, err
	}
	body := platformsdk.BotMailBody{Body: m.Text}
	var (
		id     string
		note   string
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
	case to.Team:
		resp, sendErr := api.SendTeamMailWithResponse(ctx, a.Organization, to.Slug, platformsdk.TeamMailBody{
			Body: m.Text, InReplyTo: optional(m.ReplyTo),
		})
		if err = sendErr; err == nil {
			if answer, said = resp.HTTPResponse, resp.Body; resp.JSON201 != nil {
				id = resp.JSON201.Id
				var by *hubtool.ContactName
				if r := resp.JSON201.ReceivedBy; r != nil {
					by = &hubtool.ContactName{ID: r.Id}
				}
				note = hubtool.TeamNote(m.To, by)
			}
		}
	case m.ReplyTo != "":
		resp, sendErr := api.ReplyRegisteredBotMailWithResponse(ctx, a.Organization, a.Slug, m.ReplyTo, body)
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
		return hubtool.Sent{ID: id, State: hubtool.StateSent, Note: note}, nil
	case answer.StatusCode >= http.StatusBadRequest && answer.StatusCode < http.StatusInternalServerError:
		return hubtool.Sent{}, garamRefused(answer, said)
	}
	return hubtool.Sent{}, unsure{garamRefused(answer, said)}
}
