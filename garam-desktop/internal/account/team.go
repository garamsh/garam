package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/document"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Team is one of an organization's teams, which the API calls a group.
type Team struct {
	// ID is the last segment of its GRN, which paths name it by.
	ID   string
	GRN  string
	Name string
	// Parent is the GRN of the team above, empty for none read.
	Parent string
	// About is what the team does, in one line, empty where nobody wrote
	// it.
	About string
	// Contact is the address of who receives the team's mail, empty
	// where it names nobody and where the account may not change it.
	Contact string
}

// TeamBot is a bot a team may hold, by its GRN.
type TeamBot struct {
	ID   string
	Name string
	Look *document.Look
}

// Presence is the status a member or a bot last reported.
type Presence struct {
	Who    string
	Status string
	// Doing is the title of the page a bot is working on, empty where the
	// platform does not tell the account.
	Doing string
	// Judged and Reason are what garam judges of a bot on a cluster
	// (ADR-0197), with what its cluster made of its setup (standings),
	// from which Status is read; empty for anyone else.
	Judged string
	Reason string
}

// Teams lists every team of org the signed-in person may read.
func (c *Client) Teams(ctx context.Context, org string) ([]Team, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	teams := []Team{}
	params := &platformsdk.ListGroupsParams{}
	for {
		resp, err := api.ListGroupsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list teams", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, g := range resp.JSON200.Groups {
			t, err := team(g)
			if err != nil {
				return nil, err
			}
			teams = append(teams, t)
		}
		if resp.JSON200.NextPageToken == nil {
			return teams, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

func team(g platformsdk.Group) (Team, error) {
	id, err := identifier(g.Grn)
	if err != nil {
		return Team{}, err
	}
	out := Team{ID: id, GRN: g.Grn, Name: g.Name, Parent: text(g.Parent), About: text(g.About)}
	if g.Contact != nil {
		out.Contact = g.Contact.Id
	}
	return out, nil
}

// TeamMembers lists the GRNs of the members and bots of one team of
// org.
func (c *Client) TeamMembers(ctx context.Context, org, id string) ([]string, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListGroupMembersWithResponse(ctx, org, id)
	if err != nil {
		return nil, errorx.Wrap(err, "list the team's members", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	members := make([]string, 0, len(*resp.JSON200))
	for _, m := range *resp.JSON200 {
		members = append(members, m.MemberGrn)
	}
	return members, nil
}

// TeamBots lists org's bots, then the personal bots registered with
// it, then the bots placed on its clusters that the account may chat
// with, each once.
func (c *Client) TeamBots(ctx context.Context, org string) ([]TeamBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	bots := []TeamBot{}
	params := &platformsdk.ListBotsParams{}
	for {
		resp, err := api.ListBotsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list the organization's bots", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, b := range resp.JSON200.Bots {
			bots = append(bots, TeamBot{ID: b.Grn, Name: text(b.Name)})
		}
		if resp.JSON200.NextPageToken == nil {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	registered, err := api.ListRegisteredBotsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the registered bots", errorx.KindUnavailable)
	}
	if registered.JSON200 == nil {
		return nil, refusal(registered.HTTPResponse, registered.Body)
	}
	for _, b := range registered.JSON200.Bots {
		bots = append(bots, TeamBot{ID: b.Grn, Name: b.Name, Look: answeredLook(b.Look)})
	}
	placed, err := c.ChatBots(ctx, org)
	// A garam of before has no such route, and one that may not chat is
	// refused it: the others are still listed.
	code, _, _ := errorx.CodeOf(err)
	if err != nil && code != codeUnsupported && errorx.KindOf(err) != errorx.KindPermissionDenied {
		return nil, err
	}
	listed := make(map[string]bool, len(bots))
	for _, b := range bots {
		listed[b.ID] = true
	}
	for _, b := range placed {
		if !listed[b.GRN] {
			bots = append(bots, TeamBot{ID: b.GRN, Name: b.Name})
		}
	}
	return bots, nil
}

// Presence lists what the members and bots of org last reported.
func (c *Client) Presence(ctx context.Context, org string) ([]Presence, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	// With `working`, a garam that knows it tells a bot at work; one
	// before it answers as without it.
	resp, err := api.ListPresenceWithResponse(ctx, org, &platformsdk.ListPresenceParams{
		States: &[]platformsdk.ListPresenceParamsStates{platformsdk.PresenceStateWorking},
	})
	if err != nil {
		return nil, errorx.Wrap(err, "read who is online", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]Presence, 0, len(resp.JSON200.Entries))
	for _, p := range resp.JSON200.Entries {
		one := Presence{Who: p.Who, Status: string(p.Status)}
		if p.Work != nil {
			one.Doing = p.Work.Title
		}
		out = append(out, one)
	}
	return c.withPlaced(ctx, api, org, out), nil
}

// withPlaced adds how each bot on a cluster stands, which reports no
// presence of its own: online where it is on, and still working where
// its presence says so, else offline with why. It is on where garam says
// it can take a message, or where garam has no word of that and its
// cluster says it runs (standings). Where the list of them does not
// read, the presence is answered as it is.
func (c *Client) withPlaced(ctx context.Context, api *platformsdk.ClientWithResponses, org string, out []Presence) []Presence {
	resp, err := api.ListChatBotsWithResponse(ctx, org)
	if err != nil || resp.JSON200 == nil {
		return out
	}
	at := make(map[string]int, len(out))
	for i, p := range out {
		at[p.Who] = i
	}
	stands := newStandings(api, org)
	for _, b := range resp.JSON200.Bots {
		a := b.Availability
		if a == nil {
			continue
		}
		i, reported := at[b.Grn]
		if !reported {
			i = len(out)
			out = append(out, Presence{Who: b.Grn})
		}
		one := &out[i]
		status, reason := stands.of(ctx, b.Instance, lastSegment(b.Grn), Status(a.Status), a.Reason)
		one.Judged, one.Reason = string(status), reason
		switch {
		case status != StatusTrue:
			one.Status, one.Doing = string(platformsdk.Offline), ""
		case one.Status != string(platformsdk.PresenceStateWorking):
			one.Status = string(platformsdk.Online)
		}
	}
	return out
}

// ReportOnline tells org that the signed-in person is here, which holds
// for 90 seconds.
func (c *Client) ReportOnline(ctx context.Context, org string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ReportPresenceWithResponse(ctx, org, platformsdk.PresenceReport{Status: platformsdk.Online})
	if err != nil {
		return errorx.Wrap(err, "report being here", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// CreateTeam makes a team of org, under the team whose GRN parent is
// where it is not empty.
func (c *Client) CreateTeam(ctx context.Context, org, name, parent string) (Team, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Team{}, err
	}
	draft := platformsdk.GroupCreate{Name: name}
	if parent != "" {
		draft.Parent = &parent
	}
	resp, err := api.CreateGroupWithResponse(ctx, org, draft)
	if err != nil {
		return Team{}, errorx.Wrap(err, "make the team", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return Team{}, teamRefusal(resp.HTTPResponse, resp.Body)
	}
	return team(*resp.JSON201)
}

// RenameTeam renames a team of org.
func (c *Client) RenameTeam(ctx context.Context, org, id, name string) error {
	return c.patchTeam(ctx, org, id, platformsdk.GroupPatch{Name: &name})
}

// MoveTeam puts a team of org under the team whose GRN parent is, at
// the top where parent is empty.
func (c *Client) MoveTeam(ctx context.Context, org, id, parent string) error {
	// An absent parent leaves the team where it is, so the top is a
	// null and not an empty string.
	to := json.RawMessage("null")
	if parent != "" {
		var err error
		if to, err = json.Marshal(parent); err != nil {
			return errorx.Wrap(err, "name the team above", errorx.KindInternal)
		}
	}
	return c.patchTeam(ctx, org, id, platformsdk.GroupPatch{Parent: to})
}

func (c *Client) patchTeam(ctx context.Context, org, id string, patch platformsdk.GroupPatch) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.UpdateGroupWithResponse(ctx, org, id, patch)
	if err != nil {
		return errorx.Wrap(err, "change the team", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return teamRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// DeleteTeam deletes a team of org.
func (c *Client) DeleteTeam(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteGroupWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, "delete the team", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return teamRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// AddTeamMember adds the member or bot whose GRN member is to a team of
// org.
func (c *Client) AddTeamMember(ctx context.Context, org, id, member string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.AddGroupMemberWithResponse(ctx, org, id, platformsdk.MemberRef{MemberGrn: member})
	if err != nil {
		return errorx.Wrap(err, "add to the team", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return teamRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// RemoveTeamMember removes a member or a bot from a team of org.
func (c *Client) RemoveTeamMember(ctx context.Context, org, id, member string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RemoveGroupMemberWithResponse(ctx, org, id, member)
	if err != nil {
		return errorx.Wrap(err, "remove from the team", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return teamRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// MailTeam writes body to team of org at its address. Who receives it
// is the platform's answer (ADR-0411).
func (c *Client) MailTeam(ctx context.Context, org, id, body string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SendTeamMailWithResponse(ctx, org, id, platformsdk.TeamMailBody{Body: body})
	if err != nil {
		return errorx.Wrap(err, "write to the team", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusCreated {
		return teamRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// lookupMax is the most addresses one lookup of contacts takes.
const lookupMax = 50

// Abouts answers what each of the addresses, by GRN, says it does, in
// one line, for those of them that say it and the account may see. A
// member's bot is asked for by its own GRN and answered by it. A garam
// of before contacts answers none.
func (c *Client) Abouts(ctx context.Context, org string, ids []string) (map[string]string, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	abouts := map[string]string{}
	for part := range slices.Chunk(ids, lookupMax) {
		resp, err := api.LookupContactsWithResponse(ctx, org, &platformsdk.LookupContactsParams{Id: part})
		if err != nil {
			return nil, errorx.Wrap(err, "look up the contacts", errorx.KindUnavailable)
		}
		if resp.StatusCode() == http.StatusNotFound {
			return abouts, nil
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Entries {
			if one.Contact.About != nil {
				abouts[one.Id] = *one.Contact.About
			}
		}
	}
	return abouts, nil
}

// teamRefusal is refusal, with a team's own reason as the code the page
// words.
func teamRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var r refused
	if errors.As(err, &r) && (strings.HasPrefix(r.code, "group.") || strings.HasPrefix(r.code, "mail.") || r.code == "message.self") {
		return errorx.NewWithCode(errorx.KindOf(err), r.code, r.detail, nil)
	}
	return err
}
