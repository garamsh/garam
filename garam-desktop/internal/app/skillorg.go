package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/skill"
)

// The states of an organization's skill that cannot be shown.
const (
	// skillGone is one the organization no longer gives.
	skillGone = "gone"
	// skillUnread is one that could not be read just now.
	skillUnread = "unread"
)

// ReferredSkill is an organization's skill turned on for bots of the
// person's own, with its words as they were read just now.
type ReferredSkill struct {
	Org     string `json:"org"`
	Skill   string `json:"skill"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
	// State is "gone", "unread", or empty where the words were read.
	State string `json:"state"`
	skill.Target
	// Newer is the version in use where it is above the accepted one.
	Newer *NewerSkill `json:"newer"`
}

// OrgPreview is an organization's skill as it is shown before it is
// turned on.
type OrgPreview struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
	Version int    `json:"version"`
	// Seen is handed back to turn it on.
	Seen string `json:"seen"`
}

// OrgReferences answers every organization's skill turned on. One that
// cannot be read is answered all the same, with its State.
func (s *SkillService) OrgReferences(ctx context.Context) ([]ReferredSkill, error) {
	refs, err := s.skills.References(ctx)
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return []ReferredSkill{}, nil
	}
	as, err := skill.SignedIn(ctx, s.from.Applied)
	if err != nil {
		slog.WarnContext(ctx, "who is signed in could not be read, so no organization's skill was", "error", err)
		return unreadSkills(refs), nil
	}
	refs = skill.Accepted(refs, as.Account())
	out := make([]ReferredSkill, len(refs))
	var behind []skill.Reference
	var at []int
	for i, r := range skill.Read(ctx, as, refs) {
		one := ReferredSkill{Org: r.Org, Skill: r.Skill, Version: r.Version, Target: r.Target}
		switch {
		case errors.Is(r.Err, skill.ErrGone):
			one.State = skillGone
		case r.Err != nil:
			one.State = skillUnread
		default:
			one.Name, one.Summary, one.Body = r.Applied.Name, r.Applied.Summary, r.Applied.Body
			if r.Applied.Latest > r.Version {
				in := r.Reference
				in.Version = 0
				behind, at = append(behind, in), append(at, i)
			}
		}
		out[i] = one
	}
	for i, r := range skill.Read(ctx, as, behind) {
		// One whose newer text was not read is offered none.
		if r.Err != nil {
			continue
		}
		words := r.Applied
		out[at[i]].Newer = &NewerSkill{
			Version: words.Version, Name: words.Name, Summary: words.Summary, Body: words.Body,
			Seen: skill.Seen(words.Draft, words.Version),
		}
	}
	return out, nil
}

// unreadSkills answers refs as ones that could not be read, so that none
// is drawn as turned off. Which account is signed in is not known, so one
// that several accounts turned on is answered once, for the bots of all.
func unreadSkills(refs []skill.Reference) []ReferredSkill {
	out := []ReferredSkill{}
	at := map[[2]string]int{}
	for _, r := range refs {
		i, met := at[[2]string{r.Org, r.Skill}]
		if !met {
			i = len(out)
			at[[2]string{r.Org, r.Skill}] = i
			out = append(out, ReferredSkill{Org: r.Org, Skill: r.Skill, State: skillUnread})
		}
		out[i].AllBots = out[i].AllBots || r.AllBots
		out[i].Bots = slices.Compact(slices.Sorted(slices.Values(slices.Concat(out[i].Bots, r.Bots))))
	}
	return out
}

// LeftSkills forgets what the signed-in account accepted of an
// organization its list no longer holds. Another account's stays theirs,
// and all of it stays where who is signed in cannot be read.
func LeftSkills(skills skill.Service, from skill.Organizations) func(context.Context, string) error {
	return func(ctx context.Context, org string) error {
		as, err := skill.SignedIn(ctx, from)
		if err != nil {
			slog.WarnContext(ctx, "who is signed in could not be read, so the accepted skills stay", "error", err)
			return nil
		}
		return skills.Left(ctx, as.Account(), org)
	}
}

// inUse reads the version of the organization's skill that is in use,
// and answers the account that read it.
func (s *SkillService) inUse(ctx context.Context, org, id string) (string, skill.Applied, error) {
	as, err := skill.SignedIn(ctx, s.from.Applied)
	if err != nil {
		return "", skill.Applied{}, err
	}
	r := skill.Read(ctx, as, []skill.Reference{{Org: org, Skill: id}})[0]
	return as.Account(), r.Applied, r.Err
}

// shownApplied reads the version in use and holds it to seen, the Seen
// of what the person was shown.
func (s *SkillService) shownApplied(ctx context.Context, org, id, seen string) (string, skill.Applied, error) {
	account, words, err := s.inUse(ctx, org, id)
	if err == nil && skill.Seen(words.Draft, words.Version) != seen {
		err = skill.ErrChanged
	}
	return account, words, err
}

// PreviewOrg answers the organization's skill as it is in use now.
func (s *SkillService) PreviewOrg(ctx context.Context, org, id string) (OrgPreview, error) {
	_, words, err := s.inUse(ctx, org, id)
	if err != nil {
		return OrgPreview{}, err
	}
	return OrgPreview{
		Name: words.Name, Summary: words.Summary, Body: words.Body, Version: words.Version,
		Seen: skill.Seen(words.Draft, words.Version),
	}, nil
}

// AddOrg turns the organization's skill on for the bots of t, at the
// version that was shown.
func (s *SkillService) AddOrg(ctx context.Context, org, id, seen string, t skill.Target) error {
	account, words, err := s.shownApplied(ctx, org, id, seen)
	if err != nil {
		return err
	}
	return s.skills.Refer(ctx, skill.Reference{
		Account: account, Org: org, Skill: id, Version: words.Version, Target: t,
	})
}

// TakeOrgVersion has the bots given the skill read the version in use,
// which the person was shown.
func (s *SkillService) TakeOrgVersion(ctx context.Context, org, id, seen string) error {
	account, words, err := s.shownApplied(ctx, org, id, seen)
	if err != nil {
		return err
	}
	return s.skills.TakeVersion(ctx, account, org, id, words.Version)
}

// GiveOrg changes who the organization's skill reaches.
func (s *SkillService) GiveOrg(ctx context.Context, org, id string, t skill.Target) error {
	as, err := skill.SignedIn(ctx, s.from.Applied)
	if err != nil {
		return err
	}
	return s.skills.Retarget(ctx, as.Account(), org, id, t)
}

// RemoveOrg turns the organization's skill off for all.
func (s *SkillService) RemoveOrg(ctx context.Context, org, id string) error {
	as, err := skill.SignedIn(ctx, s.from.Applied)
	if err != nil {
		return err
	}
	return s.skills.Unrefer(ctx, as.Account(), org, id)
}
