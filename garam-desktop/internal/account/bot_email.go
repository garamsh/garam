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

// What a send of a bot's does: it goes at once, or waits for a press
// (ADR-0482 decision 14).
const (
	EmailSendAllow = "allow"
	EmailSendAsk   = "ask"
)

// codeEmailUnconfigured is a garam that runs no email.
const codeEmailUnconfigured = "email_unconfigured"

// BotEmail is a bot's email at an organization, as far as the
// signed-in person may see it.
type BotEmail struct {
	// Known is whether the server runs email. One that does not answers
	// nothing else.
	Known bool `json:"known"`
	On    bool `json:"on"`
	// Available is whether a domain is connected to have an address on.
	Available bool `json:"available"`
	// Value is allow or ask, empty where the person may not see it.
	Value string `json:"value"`
	// Addresses are the bot's, without those a company's own address
	// forwards to.
	Addresses []string `json:"addresses"`
	// Responsible answers what waits, nil where nobody is named or the
	// person may not see who.
	Responsible *EmailParty  `json:"responsible"`
	Readers     []EmailParty `json:"readers"`
	// MayConfigure is whether the person may set it, and Version what
	// they then name.
	MayConfigure bool          `json:"mayConfigure"`
	Version      int           `json:"version"`
	Domains      []EmailDomain `json:"domains"`
	// SendingStopped is whether garam stopped the organization from
	// sending.
	SendingStopped bool `json:"sendingStopped"`
}

// EmailParty is a person or a team of the organization. Name is empty
// where garam gives none.
type EmailParty struct {
	GRN  string `json:"grn"`
	Name string `json:"name"`
	// You says it is the signed-in person.
	You bool `json:"you"`
	// Since is when a member listed by EmailReaders joined, which tells
	// two of one name apart. It is nil elsewhere.
	Since *time.Time `json:"since"`
}

// EmailDomain is a connected domain that receives.
type EmailDomain struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BotEmailChange is the whole of a bot's email settings. Name and
// Domain choose an address, and are empty where the bot keeps its own.
type BotEmailChange struct {
	On      bool     `json:"on"`
	Value   string   `json:"value"`
	Version int      `json:"version"`
	Name    string   `json:"name"`
	Domain  string   `json:"domain"`
	Readers []string `json:"readers"`
}

// BotEmail reads the email of org's bot.
func (c *Client) BotEmail(ctx context.Context, org, bot string) (BotEmail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return BotEmail{}, err
	}
	resp, err := api.GetBotEmailWithResponse(ctx, org, bot)
	if err != nil {
		return BotEmail{}, errorx.Wrap(err, "read the bot's email", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		if noEmail(resp.HTTPResponse, resp.Body) {
			return BotEmail{Addresses: []string{}, Readers: []EmailParty{}, Domains: []EmailDomain{}}, nil
		}
		return BotEmail{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.botEmail(ctx, *resp.JSON200)
}

// SetBotEmail sets the email of org's bot, and answers it as it then is.
func (c *Client) SetBotEmail(ctx context.Context, org, bot string, change BotEmailChange) (BotEmail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return BotEmail{}, err
	}
	body := platformsdk.BotEmailSettings{
		On: change.On, Value: platformsdk.EmailSendPolicy(change.Value), Version: change.Version, Readers: &change.Readers,
	}
	if change.Name != "" {
		body.Address = &platformsdk.BotEmailAddressChoice{Name: change.Name, Domain: change.Domain}
	}
	resp, err := api.SetBotEmailWithResponse(ctx, org, bot, body)
	if err != nil {
		return BotEmail{}, errorx.Wrap(err, "set the bot's email", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return BotEmail{}, emailRefusal(resp.HTTPResponse, resp.Body)
	}
	return c.botEmail(ctx, *resp.JSON200)
}

// EmailReaders lists who may be added to read a bot's email of org: its
// active members and its teams, by the names garam knows them by.
func (c *Client) EmailReaders(ctx context.Context, org string) ([]EmailParty, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	me, err := c.Who(ctx)
	if err != nil {
		return nil, err
	}
	members, err := api.ListOrgMembersWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list organization members", errorx.KindUnavailable)
	}
	if members.JSON200 == nil {
		return nil, refusal(members.HTTPResponse, members.Body)
	}
	readers := []EmailParty{}
	for _, m := range *members.JSON200 {
		if m.SuspendedAt == nil {
			readers = append(readers, EmailParty{GRN: m.UserGrn, Name: text(m.Nickname), You: m.UserGrn == me.ID, Since: &m.Since})
		}
	}
	params := &platformsdk.ListGroupsParams{}
	for {
		teams, err := api.ListGroupsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list teams", errorx.KindUnavailable)
		}
		if teams.JSON200 == nil {
			return nil, refusal(teams.HTTPResponse, teams.Body)
		}
		for _, g := range teams.JSON200.Groups {
			readers = append(readers, EmailParty{GRN: g.Grn, Name: g.Name})
		}
		if teams.JSON200.NextPageToken == nil {
			return readers, nil
		}
		params.PageToken = teams.JSON200.NextPageToken
	}
}

// AskForEmailDomain asks org's administrators to connect a domain, and
// answers false where the server does not know the request.
func (c *Client) AskForEmailDomain(ctx context.Context, org string) (bool, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return false, err
	}
	resp, err := api.AskForEmailDomainWithResponse(ctx, org)
	if err != nil {
		return false, errorx.Wrap(err, "ask for an email domain", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		if noEmail(resp.HTTPResponse, resp.Body) {
			return false, nil
		}
		return false, refusal(resp.HTTPResponse, resp.Body)
	}
	return true, nil
}

// botEmail is what garam answered of a bot's email, with the signed-in
// person told apart in it. A value this app does not know is ask.
func (c *Client) botEmail(ctx context.Context, e platformsdk.BotEmail) (BotEmail, error) {
	me, err := c.Who(ctx)
	if err != nil {
		return BotEmail{}, err
	}
	party := func(p platformsdk.EmailParty) EmailParty {
		return EmailParty{GRN: p.Grn, Name: text(p.Name), You: p.Grn == me.ID}
	}
	out := BotEmail{
		Known: true, On: e.On, Available: held(e.Available), Addresses: []string{}, Readers: []EmailParty{},
		MayConfigure: held(e.MayConfigure), Version: held(e.Version), Domains: []EmailDomain{}, SendingStopped: held(e.SendingStopped),
	}
	if e.Value != nil {
		out.Value = EmailSendAsk
		if *e.Value == platformsdk.EmailSendAllow {
			out.Value = EmailSendAllow
		}
	}
	for _, a := range held(e.Addresses) {
		if held(a.Kind) != platformsdk.EmailAddressForwarding {
			out.Addresses = append(out.Addresses, a.Address)
		}
	}
	if e.Responsible != nil {
		one := party(*e.Responsible)
		out.Responsible = &one
	}
	for _, p := range held(e.Readers) {
		out.Readers = append(out.Readers, party(p))
	}
	for _, d := range held(e.Domains) {
		if d.State == platformsdk.EmailDomainConnected {
			out.Domains = append(out.Domains, EmailDomain{ID: d.Id, Name: d.Name})
		}
	}
	return out, nil
}

// held is what p holds, or the zero value where it holds none.
func held[T any](p *T) T {
	if p == nil {
		var none T
		return none
	}
	return *p
}

// noEmail says whether an answer is of a server that has no email: one
// that does not know the request, or one that runs none.
func noEmail(resp *http.Response, body []byte) bool {
	if resp.StatusCode == http.StatusNotImplemented {
		return true
	}
	err := refusal(resp, body)
	if code, _, ok := errorx.CodeOf(err); ok && code == codeUnsupported {
		return true
	}
	var r refused
	return errors.As(err, &r) && r.code == codeEmailUnconfigured
}

// emailRefusal is refusal, with email's own reason as the code the page
// words.
func emailRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var r refused
	if errors.As(err, &r) && strings.HasPrefix(r.code, "email.") {
		return errorx.NewWithCode(errorx.KindOf(err), r.code, r.detail, nil)
	}
	return err
}
