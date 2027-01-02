package account

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// SkillAdmin is an organization's skills as the signed-in account
// reads, applies and accepts them. A nil client is an account never
// signed in.
type SkillAdmin struct {
	Client *Client
}

var (
	_ organization.SkillDirectory       = SkillAdmin{}
	_ organization.PublicSkillDirectory = SkillAdmin{}
)

func (a SkillAdmin) as(ctx context.Context, account string) (seatCall, error) {
	return SeatAdmin(a).as(ctx, account)
}

// skillRefusal is the platform's refusal of a step over a skill. One
// whose reason the page has words for is that error.
func skillRefusal(resp *http.Response, body []byte) error {
	var e platformsdk.Error
	if json.Unmarshal(body, &e) == nil {
		switch text(e.Reason) {
		case "skill.changed":
			return organization.ErrSkillChanged
		case "skill.exists":
			return organization.ErrSkillExists
		case "skill.too_many":
			return organization.ErrSkillsFull
		case "skill.page_exists":
			return organization.ErrSkillPageKept
		case "skill.text":
			if e.Line != nil {
				return organization.SkillLineError(*e.Line)
			}
			return organization.ErrSkillText
		}
	}
	return refusal(resp, body)
}

// Skills implements organization.SkillDirectory.
func (a SkillAdmin) Skills(ctx context.Context, account, org string) (organization.SkillList, error) {
	none := organization.SkillList{}
	call, err := a.as(ctx, account)
	if err != nil {
		return none, err
	}
	defer call.done()
	list := organization.SkillList{Items: []organization.Skill{}}
	params := &platformsdk.ListOrgSkillsParams{}
	for range seatPages {
		resp, err := call.api.ListOrgSkillsWithResponse(call.ctx, org, params)
		if err != nil {
			return none, errorx.Wrap(err, "list the skills", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return none, skillRefusal(resp.HTTPResponse, resp.Body)
		}
		list.MayApply = resp.JSON200.MayApply
		for _, s := range resp.JSON200.Items {
			list.Items = append(list.Items, organizationSkill(s))
		}
		next := resp.JSON200.NextPageToken
		if next == nil || *next == "" {
			return list, nil
		}
		params.PageToken = next
	}
	return none, errorx.New(errorx.KindUnavailable, "the list of skills does not end")
}

func organizationSkill(s platformsdk.OrgSkill) organization.Skill {
	skill := organization.Skill{
		ID: s.Id, Name: s.Name, Summary: s.Summary, Page: string(s.Page), On: s.On,
		Changed: s.Changed != nil && *s.Changed, ChangedBy: text(s.ChangedBy),
	}
	if s.ChangedAt != nil {
		skill.ChangedAt = moment(*s.ChangedAt)
	}
	if s.Version != nil {
		skill.Version = *s.Version
	}
	if t := s.Target; t != nil {
		skill.Target = &organization.SkillTarget{
			All: t.All != nil && *t.All, Others: t.Others != nil && *t.Others,
		}
		if t.Teams != nil {
			skill.Target.Teams = *t.Teams
		}
		if t.Bots != nil {
			skill.Target.Bots = *t.Bots
		}
	}
	return skill
}

func moment(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

// Skill implements organization.SkillDirectory.
func (a SkillAdmin) Skill(ctx context.Context, account, org, id string) (organization.SkillDetail, error) {
	none := organization.SkillDetail{}
	call, err := a.as(ctx, account)
	if err != nil {
		return none, err
	}
	defer call.done()
	resp, err := call.api.GetOrgSkillWithResponse(call.ctx, org, id)
	if err != nil {
		return none, errorx.Wrap(err, "read the skill", errorx.KindUnavailable)
	}
	s := resp.JSON200
	if s == nil {
		return none, skillRefusal(resp.HTTPResponse, resp.Body)
	}
	detail := organization.SkillDetail{Skill: organizationSkill(*s)}
	if d := s.Draft; d != nil {
		detail.Draft = &organization.SkillDraft{
			Name: d.Name, Summary: d.Summary, Body: d.Body, PageVersion: d.PageVersion, Left: d.Left,
		}
	}
	if s.Versions != nil {
		detail.Versions = []organization.SkillApplied{}
		for _, v := range *s.Versions {
			detail.Versions = append(detail.Versions, organization.SkillApplied{
				Version: v.Version, AppliedBy: v.AppliedBy, AppliedAt: moment(v.AppliedAt),
			})
		}
	}
	return detail, nil
}

var _ skill.Organizations = SkillAdmin{}

// SignedIn implements skill.Organizations.
func (a SkillAdmin) SignedIn(ctx context.Context) (skill.Reader, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	ctx, cancel := a.Client.bounded(ctx)
	defer cancel()
	api, err := a.Client.session.SignedIn(ctx)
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
	return skillReader{client: a.Client, api: api, account: me.JSON200.Grn}, nil
}

// skillReader reads with the bearer that account was read with.
type skillReader struct {
	client  *Client
	api     *platformsdk.ClientWithResponses
	account string
}

// Account implements skill.Reader.
func (r skillReader) Account() string { return r.account }

// Current implements skill.Reader. The platform requires a person for it
// (ADR-0431 decision 4).
func (r skillReader) Current(ctx context.Context, org, id string, accepted int) (skill.Applied, error) {
	var none skill.Applied
	ctx, cancel := r.client.bounded(ctx)
	defer cancel()
	params := &platformsdk.GetCurrentOrgSkillParams{}
	if accepted > 0 {
		params.Accepted = &accepted
	}
	resp, err := r.api.GetCurrentOrgSkillWithResponse(ctx, org, id, params)
	if err != nil {
		return none, errorx.Wrap(err, "read the skill in use", errorx.KindUnavailable)
	}
	v := resp.JSON200
	if v == nil {
		why := skillRefusal(resp.HTTPResponse, resp.Body)
		// A server without the route says nothing of the skill.
		code, _, _ := errorx.CodeOf(why)
		if resp.StatusCode() == http.StatusNotFound && code != codeUnsupported {
			return none, skill.ErrGone
		}
		return none, why
	}
	// Words the person has not accepted reach no bot, whatever a server
	// answers.
	if accepted > 0 && v.Version != accepted {
		return none, errorx.New(errorx.KindUnavailable, "another version than the accepted one was answered")
	}
	return skill.Applied{
		Draft:   skill.Draft{Name: v.Name, Summary: v.Summary, Body: v.Body},
		Version: v.Version, Latest: v.Latest,
	}, nil
}

// SkillVersion implements organization.SkillDirectory.
func (a SkillAdmin) SkillVersion(ctx context.Context, account, org, id string, version int) (organization.SkillText, error) {
	none := organization.SkillText{}
	call, err := a.as(ctx, account)
	if err != nil {
		return none, err
	}
	defer call.done()
	resp, err := call.api.GetOrgSkillVersionWithResponse(call.ctx, org, id, version)
	if err != nil {
		return none, errorx.Wrap(err, "read the skill's version", errorx.KindUnavailable)
	}
	v := resp.JSON200
	if v == nil {
		return none, skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return organization.SkillText{Name: v.Name, Summary: v.Summary, Body: v.Body}, nil
}

// CreateSkill implements organization.SkillDirectory.
func (a SkillAdmin) CreateSkill(ctx context.Context, account, org, title string) (string, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return "", err
	}
	defer call.done()
	resp, err := call.api.CreateOrgSkillWithResponse(call.ctx, org, platformsdk.OrgSkillCreate{Title: title})
	if err != nil {
		return "", unsent(errorx.Wrap(err, "make the skill", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		if resp.StatusCode() >= http.StatusInternalServerError || resp.StatusCode() < http.StatusBadRequest {
			return "", unconfirmed(resp.HTTPResponse, resp.Body)
		}
		return "", skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON201.Id, nil
}

func skillTarget(t *organization.SkillTarget) *platformsdk.OrgSkillTarget {
	if t == nil {
		return nil
	}
	if t.All {
		all := true
		return &platformsdk.OrgSkillTarget{All: &all}
	}
	teams := append([]string{}, t.Teams...)
	sent := &platformsdk.OrgSkillTarget{Teams: &teams}
	// A change that leaves a list out names none of it.
	if len(t.Bots) > 0 {
		bots := slices.Clone(t.Bots)
		sent.Bots = &bots
	}
	return sent
}

// ApplySkill implements organization.SkillDirectory.
func (a SkillAdmin) ApplySkill(ctx context.Context, account, org, id string, of organization.SkillApplication) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	resp, err := call.api.ApplyOrgSkillWithResponse(call.ctx, org, id, platformsdk.OrgSkillApplication{
		PageVersion: of.PageVersion, Seen: of.Seen, Target: skillTarget(of.Target),
	})
	if err != nil {
		return errorx.Wrap(err, "apply the skill", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// ChangeSkill implements organization.SkillDirectory.
func (a SkillAdmin) ChangeSkill(ctx context.Context, account, org, id string, change organization.SkillChange) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	resp, err := call.api.ChangeOrgSkillWithResponse(call.ctx, org, id, platformsdk.OrgSkillChange{
		Seen: change.Seen, On: change.On, Target: skillTarget(change.Target), Version: change.Version,
	})
	if err != nil {
		return errorx.Wrap(err, "change the skill", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// RemoveSkill implements organization.SkillDirectory.
func (a SkillAdmin) RemoveSkill(ctx context.Context, account, org, id string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	resp, err := call.api.DeleteOrgSkillWithResponse(call.ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, "delete the skill", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// SeatSkills implements organization.SkillDirectory.
func (a SkillAdmin) SeatSkills(ctx context.Context, account, org, seat string) ([]organization.WaitingSkill, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return nil, err
	}
	defer call.done()
	resp, err := call.api.ListSeatSkillsWithResponse(call.ctx, org, seat)
	if err != nil {
		return nil, errorx.Wrap(err, "list the skills that wait", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, skillRefusal(resp.HTTPResponse, resp.Body)
	}
	waiting := []organization.WaitingSkill{}
	for _, s := range resp.JSON200.Items {
		one := organization.WaitingSkill{
			Skill: s.Skill, Version: s.Version, Name: s.Name, Body: s.Body,
			AppliedBy: s.AppliedBy, AppliedAt: moment(s.AppliedAt),
		}
		if was := s.Accepted; was != nil {
			one.Accepted = &organization.AcceptedSkill{Version: was.Version, Name: was.Name, Body: was.Body}
		}
		waiting = append(waiting, one)
	}
	return waiting, nil
}

// AcceptSeatSkill implements organization.SkillDirectory.
func (a SkillAdmin) AcceptSeatSkill(ctx context.Context, account, org, seat, skill string, version int) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	resp, err := call.api.AcceptSeatSkillsWithResponse(call.ctx, org, seat, platformsdk.SeatSkillAcceptance{
		Items: []platformsdk.SeatSkillChoice{{Skill: skill, Version: version}},
	})
	if err != nil {
		return errorx.Wrap(err, "accept the skill", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// TakesPublic implements organization.PublicSkillDirectory. A server
// with the list's routes answers 503 until it has read the list.
func (a SkillAdmin) TakesPublic(ctx context.Context, account string) (bool, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return false, err
	}
	defer call.done()
	resp, err := call.api.ListPublicSkillsWithResponse(call.ctx)
	if err != nil {
		return false, errorx.Wrap(err, "ask for the public skills", errorx.KindUnavailable)
	}
	switch resp.StatusCode() {
	case http.StatusOK, http.StatusServiceUnavailable:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, refusal(resp.HTTPResponse, resp.Body)
}

// AddPublic implements organization.PublicSkillDirectory.
func (a SkillAdmin) AddPublic(ctx context.Context, account, org string, of organization.PublicAddition) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	resp, err := call.api.AddPublicSkillWithResponse(call.ctx, org, platformsdk.PublicSkillAddition{
		Skill: of.Skill, Version: of.Version, Sha256: of.SHA256,
		Language: platformsdk.PublicSkillAdditionLanguage(of.Language), Target: *skillTarget(&of.Target),
	})
	if err != nil {
		return errorx.Wrap(err, "add the skill", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return skillRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
