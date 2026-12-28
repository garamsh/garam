// Package account is the client of garam's public API for the person's
// whole account: the places it holds and the bots declared at them,
// with whether each bot can take a message. It calls as the person,
// with the session lib/session keeps, never as a bot
// (ADR-0202). It imports nothing of garam-bot, and package place
// imports nothing of it.
package account

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// App is how the desktop app names itself to the platform and to the
// person: the native client the deployment registers (ADR-0340).
var App = session.App{SignIn: "sign in from the app", Client: "desktop"}

// credentialsDir is the folder under garam's config folder that holds
// the app's own credentials file, apart from the CLI's.
const credentialsDir = "desktop"

// SessionPath is the app's credentials file under configHome, which
// is $XDG_CONFIG_HOME.
func SessionPath(configHome string) (string, error) {
	return session.Path(configHome, credentialsDir)
}

// Place is an instance of the account, where bots are declared.
type Place struct {
	// GRN names the place.
	GRN string `json:"grn"`
	// Name is what the organization calls it.
	Name string `json:"name"`
	// Org is the identifier of the organization it belongs to.
	Org string `json:"org"`
	// Installation is the identifier of the installation it is a copy
	// of.
	Installation string `json:"installation"`
	// Instance is its own identifier.
	Instance string `json:"instance"`
}

// Bot is a Bot declared at a place.
type Bot struct {
	// ID is the declaration's identifier, which names the bot to the
	// availability route.
	ID        string `json:"id"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	// Place is the place it is declared at.
	Place Place `json:"place"`
}

// Client calls garam's public API as the person.
type Client struct {
	session *session.Session
	flow    Flow
	// limit is how long one call about a page's sharing or comments, or
	// one organization's chats, may take; zero is each one's own.
	limit time.Duration
	// uploadLimit is how long one file's way up may take; zero is
	// uploadLimit.
	uploadLimit time.Duration
	// signOutLimit is how long a sign-out waits for garam; zero is
	// signOutLimit.
	signOutLimit time.Duration
	// unplaced holds the documents of orders that were not placed.
	unplaced unplaced
	// readsNoPC is what RegisteredBots.ReadsNoPC answers.
	readsNoPC atomic.Bool
}

// callLimit bounds a call that other work waits for: about a page's
// sharing or comments, about what a bot may use, and sending what a
// person wrote about an order.
const callLimit = 30 * time.Second

// bounded is ctx for one such call. A server that does not answer in
// time is one that was not reached.
func (c *Client) bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, cmp.Or(c.limit, callLimit))
}

// uploadLimit bounds one file's way up, which a slow line takes minutes
// over at the sizes the platform keeps.
const uploadLimit = 5 * time.Minute

// uploading is ctx for one file's way up.
func (c *Client) uploading(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, cmp.Or(c.uploadLimit, uploadLimit))
}

// New is a client calling with s.
func New(s *session.Session) *Client { return &Client{session: s} }

// Close ends the client's refreshes of its session before the app exits,
// waiting for one under way (session.Session.Close).
func (c *Client) Close() { c.session.Close() }

// Settle renews the session where it would be renewed soon, and waits
// for a renewal under way, so that a Close that follows waits for none.
func (c *Client) Settle(ctx context.Context) error {
	_, err := c.session.Bearer(ctx)
	return err
}

// Person is who is signed in.
type Person struct {
	// ID is the account's GRN, which stays as the nickname changes.
	ID string `json:"id"`
	// Name is the person's nickname.
	Name string `json:"name"`
	// Orgs are the organizations they belong to.
	Orgs []Org `json:"orgs"`
}

// Who reads who is signed in, without their organizations.
func (c *Client) Who(ctx context.Context) (Person, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Person{}, err
	}
	resp, err := api.MeWithResponse(ctx)
	if err != nil {
		return Person{}, errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return Person{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return Person{ID: resp.JSON200.Grn, Name: resp.JSON200.Nickname}, nil
}

// Me reads who is signed in and the organizations they belong to.
func (c *Client) Me(ctx context.Context) (Person, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Person{}, err
	}
	resp, err := api.MeWithResponse(ctx)
	if err != nil {
		return Person{}, errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return Person{}, refusal(resp.HTTPResponse, resp.Body)
	}
	orgs, err := listOrgs(ctx, api)
	if err != nil {
		return Person{}, err
	}
	// A sign-in that did not keep who it was of, as one of an earlier
	// build, has it from here on. Who is signed in is answered either way.
	if err := c.session.KnownAs(resp.JSON200.Grn); err != nil {
		slog.WarnContext(ctx, "who is signed in was not kept", "err", err)
	}
	return Person{ID: resp.JSON200.Grn, Name: resp.JSON200.Nickname, Orgs: orgs}, nil
}

// Rename changes the signed-in person's nickname and answers the one
// the platform kept, which is trimmed. The platform names the person by
// the session, so it is only their own that changes.
func (c *Client) Rename(ctx context.Context, name string) (string, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.UpdateMeWithResponse(ctx, platformsdk.UserPatch{Nickname: name})
	if err != nil {
		return "", errorx.Wrap(err, "change the name", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Nickname, nil
}

// Notifications says which desktop notifications the person wants
// raised. It is kept with the account, so it follows them to any
// computer.
type Notifications struct {
	// Chats is a bot writing to them or replying.
	Chats bool `json:"chats"`
	// Faults is a bot that stopped responding or failed to start.
	Faults bool `json:"faults"`
}

// Notifications reads which notifications the signed-in person wants.
func (c *Client) Notifications(ctx context.Context) (Notifications, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Notifications{}, err
	}
	resp, err := api.GetMyPreferencesWithResponse(ctx)
	if err != nil {
		return Notifications{}, errorx.Wrap(err, "read the notification settings", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return Notifications{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return notificationsOf(resp.JSON200.Notifications), nil
}

// NotificationKind names one of the notifications.
type NotificationKind string

// The kinds of notification.
const (
	KindChats  NotificationKind = "chats"
	KindFaults NotificationKind = "faults"
)

// SetNotification turns one kind of notification on or off for the
// signed-in person and answers both as the platform kept them. It
// sends that kind alone, so a change made at the same time to another
// kind, here or on another computer, is not undone.
func (c *Client) SetNotification(ctx context.Context, kind NotificationKind, on bool) (Notifications, error) {
	patch := platformsdk.NotificationsPatch{}
	switch kind {
	case KindChats:
		patch.Chats = &on
	case KindFaults:
		patch.Faults = &on
	default:
		return Notifications{}, errorx.New(errorx.KindInvalidArgument, "no such notification: "+string(kind))
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Notifications{}, err
	}
	resp, err := api.UpdateMyPreferencesWithResponse(ctx, platformsdk.PreferencesPatch{Notifications: &patch})
	if err != nil {
		return Notifications{}, errorx.Wrap(err, "change the notification settings", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return Notifications{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return notificationsOf(resp.JSON200.Notifications), nil
}

func notificationsOf(n platformsdk.Notifications) Notifications {
	return Notifications{Chats: n.Chats, Faults: n.Faults}
}

// Language is the language of the app's words the person chose: "en",
// "ko", or "system" for the one the computer uses. It is kept with the
// account, so it follows them to any computer.
type Language string

// Language reads the language the signed-in person chose.
func (c *Client) Language(ctx context.Context) (Language, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.GetMyPreferencesWithResponse(ctx)
	if err != nil {
		return "", errorx.Wrap(err, "read the language", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return Language(resp.JSON200.Language), nil
}

// SetLanguage keeps the signed-in person's language with their account
// and answers what the platform kept.
func (c *Client) SetLanguage(ctx context.Context, l Language) (Language, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	language := platformsdk.Language(l)
	resp, err := api.UpdateMyPreferencesWithResponse(ctx, platformsdk.PreferencesPatch{Language: &language})
	if err != nil {
		return "", errorx.Wrap(err, "change the language", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return Language(resp.JSON200.Language), nil
}

// Orgs lists the organizations the signed-in person belongs to.
func (c *Client) Orgs(ctx context.Context) ([]Org, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	return listOrgs(ctx, api)
}

// Role is the role the signed-in person holds in org (owner, admin or
// member), empty while the organization does not list them.
func (c *Client) Role(ctx context.Context, org string) (string, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	me, err := api.MeWithResponse(ctx)
	if err != nil {
		return "", errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if me.JSON200 == nil {
		return "", refusal(me.HTTPResponse, me.Body)
	}
	resp, err := api.ListOrgMembersWithResponse(ctx, org)
	if err != nil {
		return "", errorx.Wrap(err, "list organization members", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	for _, m := range *resp.JSON200 {
		if m.UserGrn == me.JSON200.Grn {
			return string(m.Role), nil
		}
	}
	return "", nil
}

// Member is one person of an organization, as it lists them.
type Member struct {
	// ID is the member's GRN, which the API's paths name them by.
	ID string
	// Name is the member's nickname, empty where their user row is
	// gone.
	Name string
	// Role is owner, admin or member.
	Role  string
	Since time.Time
	// You says the member is the signed-in person.
	You bool
}

// Members lists org's people with their roles, the signed-in person
// marked. The route needs the member role; a refusal is the error.
func (c *Client) Members(ctx context.Context, org string) ([]Member, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	me, err := api.MeWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if me.JSON200 == nil {
		return nil, refusal(me.HTTPResponse, me.Body)
	}
	resp, err := api.ListOrgMembersWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list organization members", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	members := make([]Member, 0, len(*resp.JSON200))
	for _, m := range *resp.JSON200 {
		member := Member{ID: m.UserGrn, Role: string(m.Role), Since: m.Since, You: m.UserGrn == me.JSON200.Grn}
		if m.Nickname != nil {
			member.Name = *m.Nickname
		}
		members = append(members, member)
	}
	return members, nil
}

// SetMemberRole changes a member's role in org (ADR-0241). The
// platform refuses what the caller's role does not allow and
// demoting the last owner.
func (c *Client) SetMemberRole(ctx context.Context, org, member, role string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.UpdateOrgMemberWithResponse(ctx, org, member, platformsdk.MemberUpdate{Role: platformsdk.Role(role)})
	if err != nil {
		return errorx.Wrap(err, "change the member's role", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// RemoveMember removes a member from org with their team and project
// memberships in it (ADR-0241).
func (c *Client) RemoveMember(ctx context.Context, org, member string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RemoveOrgMemberWithResponse(ctx, org, member)
	if err != nil {
		return errorx.Wrap(err, "remove the member", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// TransferOwnership hands the signed-in person's ownership of org to
// member, who becomes an owner while the person takes the role member
// held (ADR-0241).
func (c *Client) TransferOwnership(ctx context.Context, org, member string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.TransferOrgOwnershipWithResponse(ctx, org, platformsdk.OwnershipTransfer{To: member})
	if err != nil {
		return errorx.Wrap(err, "hand the ownership over", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// LeaveOrg makes the signed-in person leave org: their membership, team
// and project memberships there end. The last owner is refused until
// the ownership is handed over (ADR-0241).
func (c *Client) LeaveOrg(ctx context.Context, org string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.LeaveOrgWithResponse(ctx, org)
	if err != nil {
		return errorx.Wrap(err, "leave the organization", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgProfile is what garam says of an organization itself.
type OrgProfile struct {
	Name string
	// Errands is absent from a garam that gives no errands.
	Errands *bool
}

// Org reads org.
func (c *Client) Org(ctx context.Context, org string) (OrgProfile, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrgProfile{}, err
	}
	resp, err := api.GetOrgWithResponse(ctx, org)
	if err != nil {
		return OrgProfile{}, errorx.Wrap(err, "read the organization", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return OrgProfile{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return OrgProfile{Name: resp.JSON200.Name, Errands: resp.JSON200.Errands}, nil
}

// RenameOrg gives org another name.
func (c *Client) RenameOrg(ctx context.Context, org, name string) error {
	return c.updateOrg(ctx, org, platformsdk.OrganizationPatch{Name: &name})
}

// SetOrgErrands turns on or off whether org's members may give their
// own bots its tasks.
func (c *Client) SetOrgErrands(ctx context.Context, org string, on bool) error {
	return c.updateOrg(ctx, org, platformsdk.OrganizationPatch{Errands: &on})
}

func (c *Client) updateOrg(ctx context.Context, org string, patch platformsdk.OrganizationPatch) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.UpdateOrgWithResponse(ctx, org, patch)
	if err != nil {
		return errorx.Wrap(err, "change the organization", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Notice is one stop of a bot's workspace an organization was told of.
type Notice struct {
	// Kind is egress-limit or disk-full.
	Kind string
	At   time.Time
	// Bot is the identifier of the bot the notice names.
	Bot string
}

// BotUsage is an organization's month of the default bot cluster
// (ADR-0237).
type BotUsage struct {
	// Period is the first day of the month, UTC, as 2006-01-02.
	Period  string
	Notices []Notice
}

// BotUsage reads the stops of org's bots this month. The route needs
// the member role; a refusal is the error.
func (c *Client) BotUsage(ctx context.Context, org string) (BotUsage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return BotUsage{}, err
	}
	resp, err := api.GetBotUsageWithResponse(ctx, org)
	if err != nil {
		return BotUsage{}, errorx.Wrap(err, "read bot usage", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return BotUsage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	usage := BotUsage{Period: resp.JSON200.Period.Format("2006-01-02")}
	for _, n := range resp.JSON200.Notices {
		notice := Notice{Kind: string(n.Kind), At: n.At}
		if g, err := grn.Parse(n.Bot); err == nil {
			notice.Bot = g.Identifier
		}
		usage.Notices = append(usage.Notices, notice)
	}
	return usage, nil
}

// Identity answers who is signed in as the GRN the platform names the
// person by, which stays the same for the person across sign-ins.
func (c *Client) Identity(ctx context.Context) (string, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.MeWithResponse(ctx)
	if err != nil {
		return "", errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Grn, nil
}

// BotCheck is one question of CheckBot: an action (tool-call,
// site-reach or secret-use) and the tool, host or secret it is taken on.
type BotCheck struct {
	Action string
	Target string
}

// BotDecision is the organization's answer to one BotCheck.
type BotDecision struct {
	BotCheck
	Allow bool
}

// CheckBot asks org's policy whether its bot may take each of checks on
// its PC, as the signed-in person who may read the organization's bots
// (ADR-0248). The answers come in the order asked. A bot org holds no
// declaration of is errorx.KindNotFound.
func (c *Client) CheckBot(ctx context.Context, org, bot string, checks []BotCheck) ([]BotDecision, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	asked := make([]platformsdk.BotPermissionCheck, len(checks))
	for i, k := range checks {
		asked[i] = platformsdk.BotPermissionCheck{Action: platformsdk.BotPermissionAction(k.Action), Target: k.Target}
	}
	resp, err := api.CheckBotPermissionsWithResponse(ctx, org, bot, platformsdk.BotPermissionCheckRequest{Checks: asked})
	if err != nil {
		return nil, errorx.Wrap(err, "check the bot's permissions", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	if len(resp.JSON200.Results) != len(checks) {
		return nil, errorx.New(errorx.KindUnavailable, "the API did not answer every bot permission check")
	}
	answers := make([]BotDecision, len(checks))
	for i, r := range resp.JSON200.Results {
		answers[i] = BotDecision{
			BotCheck: BotCheck{Action: string(r.Action), Target: r.Target},
			Allow:    r.Decision == platformsdk.BotPermissionCheckResultDecisionAllow,
		}
	}
	return answers, nil
}

// Web is the address of garam in a browser.
func (c *Client) Web() string { return c.session.Endpoint }

// Places lists the places of every organization the person belongs to,
// sorted by organization, installation and name.
func (c *Client) Places(ctx context.Context) ([]Place, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	orgs, err := listOrgs(ctx, api)
	if err != nil {
		return nil, err
	}
	var places []Place
	for _, org := range orgs {
		found, err := orgPlaces(ctx, api, org.ID)
		if err != nil {
			return nil, err
		}
		places = append(places, found...)
	}
	sort.SliceStable(places, func(i, j int) bool {
		a, b := places[i], places[j]
		if a.Org != b.Org {
			return a.Org < b.Org
		}
		if a.Installation != b.Installation {
			return a.Installation < b.Installation
		}
		return a.Name < b.Name
	})
	return places, nil
}

// Org is an organization the person belongs to.
type Org struct {
	// ID is what the API's paths name it by.
	ID   string `json:"id"`
	Name string `json:"name"`
}

func listOrgs(ctx context.Context, api *platformsdk.ClientWithResponses) ([]Org, error) {
	var orgs []Org
	params := &platformsdk.ListOrgsParams{}
	for {
		resp, err := api.ListOrgsWithResponse(ctx, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list organizations", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, o := range resp.JSON200.Organizations {
			id, err := identifier(o.Grn)
			if err != nil {
				return nil, err
			}
			orgs = append(orgs, Org{ID: id, Name: o.Name})
		}
		if resp.JSON200.NextPageToken == nil {
			return orgs, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

func orgPlaces(ctx context.Context, api *platformsdk.ClientWithResponses, org string) ([]Place, error) {
	installs, err := api.ListInstallationsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list installations", errorx.KindUnavailable)
	}
	if installs.JSON200 == nil {
		return nil, refusal(installs.HTTPResponse, installs.Body)
	}
	var places []Place
	for _, in := range *installs.JSON200 {
		slug, err := identifier(in.Grn)
		if err != nil {
			return nil, err
		}
		resp, err := api.ListInstancesWithResponse(ctx, org, slug)
		if err != nil {
			return nil, errorx.Wrap(err, "list instances", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, in := range *resp.JSON200 {
			id, err := identifier(in.Grn)
			if err != nil {
				return nil, err
			}
			places = append(places, Place{GRN: in.Grn, Name: in.Name, Org: org, Installation: slug, Instance: id})
		}
	}
	return places, nil
}

// Bots lists the Bots declared at p, sorted by namespace and name.
func (c *Client) Bots(ctx context.Context, p Place) ([]Bot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListInstanceDeclarationsWithResponse(ctx, p.Org, p.Installation, p.Instance)
	if err != nil {
		return nil, errorx.Wrap(err, "list declarations", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	var bots []Bot
	for _, d := range resp.JSON200.Declarations {
		var obj struct {
			Kind     string `json:"kind"`
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
		}
		if json.Unmarshal(d.Object, &obj) != nil || obj.Kind != "Bot" {
			continue
		}
		bots = append(bots, Bot{ID: d.Id, Name: obj.Metadata.Name, Namespace: obj.Metadata.Namespace, Place: p})
	}
	sort.SliceStable(bots, func(i, j int) bool {
		a, b := bots[i], bots[j]
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		return a.Name < b.Name
	})
	return bots, nil
}

// identifier is the last segment of a GRN, which the API's paths name
// an entity by.
func identifier(raw string) (string, error) {
	g, err := grn.Parse(raw)
	if err != nil {
		return "", errorx.Wrap(err, "the API answered a malformed GRN", errorx.KindUnavailable)
	}
	return g.Identifier, nil
}

// lastSegment is the identifier at the end of the GRN g, what follows
// its last slash.
func lastSegment(g string) string { return g[strings.LastIndex(g, "/")+1:] }

// refused is a refusal the API answered: the error of its kind that
// says its detail, with the code and the detail as the API sent them.
// status is the HTTP status.
type refused struct {
	err    errorx.Error
	status int
	code   string
	detail string
}

// Error, Kind and Unwrap implement errorx.Error.
func (r refused) Error() string     { return r.err.Error() }
func (r refused) Kind() errorx.Kind { return r.err.Kind() }
func (r refused) Unwrap() error     { return r.err }

const (
	// codeUnsupported is the code of a route the server does not have.
	codeUnsupported = "server.unsupported"
	// codeUnseen is the API's reason for refusing a name, of whatever,
	// that holds a character nobody sees.
	codeUnseen = "name.unseen"
)

// refusal reads a refusal the API answered, an RFC 9457 problem, into
// an error carrying its kind and its detail.
func refusal(resp *http.Response, body []byte) error {
	var e platformsdk.Error
	if json.Unmarshal(body, &e) != nil || e.Detail == nil || *e.Detail == "" {
		// A server without the route answers 404 with no problem to
		// read: it was reached, so it is not the outage the others are.
		if resp.StatusCode == http.StatusNotFound {
			return refused{
				err: errorx.NewWithCode(errorx.KindUnknown, codeUnsupported,
					"the server does not have this yet", nil),
				status: resp.StatusCode,
			}
		}
		return refused{
			err:    errorx.New(errorx.KindUnavailable, fmt.Sprintf("the API answered %s", resp.Status)),
			status: resp.StatusCode, code: text(e.Reason),
		}
	}
	kind := errorx.KindUnknown
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		kind = errorx.KindUnauthenticated
	case http.StatusForbidden:
		kind = errorx.KindPermissionDenied
	case http.StatusNotFound:
		kind = errorx.KindNotFound
	case http.StatusConflict:
		kind = errorx.KindFailedPrecondition
	case http.StatusBadRequest:
		kind = errorx.KindInvalidArgument
	case http.StatusTooManyRequests:
		kind = errorx.KindResourceExhausted
	case http.StatusServiceUnavailable:
		kind = errorx.KindUnavailable
	}
	said := errorx.New(kind, *e.Detail)
	if text(e.Reason) == codeUnseen {
		said = errorx.NewWithCode(kind, codeUnseen, *e.Detail, nil)
	}
	return refused{err: said, status: resp.StatusCode, code: text(e.Reason), detail: *e.Detail}
}

// The environment the app reads, as the CLI reads it.
const (
	envEndpoint = "GARAM_ENDPOINT"
	envConfig   = "XDG_CONFIG_HOME"
)

// lockPath is the file two instances of the app lock around a refresh
// of the session they share in the keyring: under $XDG_RUNTIME_DIR,
// which is the person's and cleared at logout, or in the
// credentials folder where that is unset or relative.
func lockPath(getenv func(string) string, credentials string) string {
	if runtime := getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(runtime) {
		return filepath.Join(runtime, "garam-desktop-session.lock")
	}
	return filepath.Join(filepath.Dir(credentials), "session.lock")
}

// FromEnvironment is the app's client of the garam GARAM_ENDPOINT
// names (session.DefaultEndpoint where unset), keeping its session in
// the vault NewVault makes of ring: the keyring, or memory where none
// answers. The credentials file an earlier release kept it in,
// $XDG_CONFIG_HOME/garam/desktop/credentials, is deleted.
func FromEnvironment(getenv func(string) string, userHome func() (string, error), ring secret.Keyring) (*Client, error) {
	raw := getenv(envEndpoint)
	if raw == "" {
		raw = session.DefaultEndpoint
	}
	endpoint, err := session.ParseEndpoint(raw)
	if err != nil {
		return nil, err
	}
	config := getenv(envConfig)
	if config == "" {
		home, err := userHome()
		if err != nil {
			return nil, errorx.Wrap(err, "find the home folder")
		}
		config = filepath.Join(home, ".config")
	}
	path, err := SessionPath(config)
	if err != nil {
		return nil, err
	}
	// A file left behind is never read, so failing to remove it stops
	// nothing.
	if err := removeLegacyCredentials(path); err != nil {
		slog.Warn("could not remove the credentials file of an earlier release", "path", path, "error", err)
	}
	s := session.New(App, endpoint, path, nil)
	s.Store.Vault = NewVault(context.Background(), ring)
	s.Store.LockPath = lockPath(getenv, path)
	return New(s), nil
}
