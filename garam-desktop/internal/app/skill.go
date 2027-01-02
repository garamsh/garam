package app

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/garamsh/garam/bot/api/hubtool"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
)

// SkillService is the person's own skills (ADR-0431), as the page reads
// and changes them.
type SkillService struct {
	skills skill.Service
	from   SkillSources

	mu sync.Mutex
	// shown holds the texts the person was shown and may still add,
	// the latest last.
	shown []shownSkill
}

// NewSkillService returns the service over kept, which adds skills from
// from.
func NewSkillService(kept skill.Service, from SkillSources) *SkillService {
	return &SkillService{skills: kept, from: from}
}

// Skills answers every skill kept, with who each reaches, and for one of
// the public list the newer version it holds.
func (s *SkillService) Skills(ctx context.Context) ([]OwnSkill, error) {
	kept, err := s.skills.List(ctx)
	if err != nil {
		return nil, err
	}
	listed := s.from.List.Get().Items
	tongue := s.from.Tongue(ctx)
	out := make([]OwnSkill, len(kept))
	for i, one := range kept {
		out[i] = OwnSkill{Skill: one, Seen: skill.Seen(skill.Draft{Name: one.Name, Summary: one.Summary, Body: one.Body}, one.Source.Version)}
		if item, found := entryOf(listed, one); found && item.Version == one.Source.Version {
			out[i].Seen = skill.Seen(inTongue(item, tongue).Draft, item.Version)
		}
		if item, found := newerThan(listed, one); found {
			words := inTongue(item, tongue)
			out[i].Newer = &NewerSkill{
				Version: item.Version, Name: words.Name, Summary: words.Summary, Body: words.Body,
				Seen: skill.Seen(words.Draft, item.Version),
			}
		}
	}
	return out, nil
}

// GaramSkill answers the text of garam's own skill, as hub serves it to
// every bot it gives skills (ADR-0433).
func (s *SkillService) GaramSkill() string {
	return hubtool.Garam().Body
}

// OwnBots answers which of ids are bots of the person's own, which alone
// are given these skills.
func (s *SkillService) OwnBots(ctx context.Context, ids []string) ([]string, error) {
	own := []string{}
	for _, id := range ids {
		is, err := s.skills.Own(ctx, id)
		if err != nil {
			return nil, err
		}
		if is {
			own = append(own, id)
		}
	}
	return own, nil
}

// Create keeps a skill the person wrote.
func (s *SkillService) Create(ctx context.Context, d skill.Draft, t skill.Target) (skill.Skill, error) {
	return s.skills.Create(ctx, d, t)
}

// Edit changes the words of a skill the person wrote.
func (s *SkillService) Edit(ctx context.Context, id string, d skill.Draft) (skill.Skill, error) {
	return s.skills.Edit(ctx, id, d)
}

// Give changes who the skill id reaches.
func (s *SkillService) Give(ctx context.Context, id string, t skill.Target) (skill.Skill, error) {
	return s.skills.Give(ctx, id, t)
}

// AddTo gives the skill id to the bot too, taking none of who it
// reaches away.
func (s *SkillService) AddTo(ctx context.Context, id, bot string) (skill.Skill, error) {
	return s.skills.AddTo(ctx, id, bot)
}

// SwitchAll turns the giving of the skill id to all bots off or on.
func (s *SkillService) SwitchAll(ctx context.Context, id string, on bool) (skill.Skill, error) {
	return s.skills.SwitchAll(ctx, id, on)
}

// Delete forgets the skill id.
func (s *SkillService) Delete(ctx context.Context, id string) error {
	return s.skills.Delete(ctx, id)
}

// participantNames is what ownBots asks of the participants.
type participantNames interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}

// ownBots is the skill.Personal of this hub: a bot that is a
// participant and is registered with no organization. The bot of a task
// and the one that reads a request from outside are no participants.
func ownBots(participants participantNames, registered bottool.Restricted) skill.Personal {
	return func(ctx context.Context, bot string) (bool, error) {
		p, err := participants.Resolve(ctx, bot)
		if errors.Is(err, participant.ErrUnknown) {
			return false, nil
		}
		// Resolve answers a group's lead for the group's ID.
		if err != nil || p.ID != bot || p.Kind != participant.KindBot {
			return false, err
		}
		isRegistered, err := registered(ctx, bot)
		return err == nil && !isRegistered, err
	}
}

// fromOwner says, in a list a bot reads, that its owner gave the skill.
const fromOwner = "owner"

// fromOrganization says, in a list a bot reads, that the skill is its
// owner's organization's.
const fromOrganization = "organization"

// ownSkills is the bottool.Skills of the person's own bots. Each call
// reads the store, so a change holds from the bot's next one, and reads
// an organization's words from it then (ADR-0431 decision 4).
type ownSkills struct {
	skills skill.Service
	orgs   skill.Organizations
}

var _ bottool.Skills = ownSkills{}

// List implements bottool.Skills.
func (o ownSkills) List(ctx context.Context, bot string) ([]hubtool.Skill, error) {
	all, err := o.skills.For(ctx, bot)
	if err != nil {
		return nil, err
	}
	out := make([]hubtool.Skill, 0, len(all))
	for _, s := range all {
		out = append(out, hubtool.Skill{
			ID: s.ID, Name: s.Name, Summary: s.Summary, From: fromOwner, Places: placesOf(s.Target),
		})
	}
	refs, err := o.skills.Referred(ctx, bot)
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return out, nil
	}
	as, err := skill.SignedIn(ctx, o.orgs)
	if err != nil {
		return out, hubtool.UnreadSkills{N: skillsAmong(refs)}
	}
	unread := 0
	// One account's reference to a skill is one, so each is listed once.
	for _, r := range skill.Read(ctx, as, skill.Accepted(refs, as.Account())) {
		switch {
		case errors.Is(r.Err, skill.ErrGone):
		case r.Err != nil:
			unread++
		default:
			out = append(out, hubtool.Skill{
				ID: r.Skill, Name: r.Applied.Name, Summary: r.Applied.Summary, From: fromOrganization,
				Places: placesOf(r.Target),
			})
		}
	}
	if unread > 0 {
		return out, hubtool.UnreadSkills{N: unread}
	}
	return out, nil
}

// placesOf says where its owner gave a bot a skill with target t, which
// the bot is in (ADR-0523 decision 5).
func placesOf(t skill.Target) []hubtool.SkillPlace {
	if t.AllBots {
		return []hubtool.SkillPlace{{Kind: hubtool.SkillPlaceAllBots}}
	}
	return []hubtool.SkillPlace{{Kind: hubtool.SkillPlaceBot}}
}

// Read implements bottool.Skills. A skill the bot is not given is
// answered as one that does not exist.
func (o ownSkills) Read(ctx context.Context, bot, id string) (hubtool.SkillText, error) {
	var none hubtool.SkillText
	all, err := o.skills.For(ctx, bot)
	if err != nil {
		return none, err
	}
	for _, s := range all {
		if s.ID == id {
			return hubtool.SkillText{Name: s.Name, Body: s.Body}, nil
		}
	}
	refs, err := o.skills.Referred(ctx, bot)
	if err != nil {
		return none, err
	}
	refs = slices.DeleteFunc(refs, func(r skill.Reference) bool { return r.Skill != id })
	if len(refs) == 0 {
		return none, hubtool.ErrUnknownSkill
	}
	as, err := skill.SignedIn(ctx, o.orgs)
	if err != nil {
		return none, hubtool.ErrSkillsUnread
	}
	if refs = skill.Accepted(refs, as.Account()); len(refs) == 0 {
		return none, hubtool.ErrUnknownSkill
	}
	r := skill.Read(ctx, as, refs[:1])[0]
	switch {
	case errors.Is(r.Err, skill.ErrGone):
		return none, hubtool.ErrUnknownSkill
	case r.Err != nil:
		return none, hubtool.ErrSkillsUnread
	}
	return hubtool.SkillText{Name: r.Applied.Name, Body: r.Applied.Body}, nil
}

// skillsAmong counts the skills refs name, which more than one account
// may have accepted.
func skillsAmong(refs []skill.Reference) int {
	named := map[[2]string]bool{}
	for _, r := range refs {
		named[[2]string{r.Org, r.Skill}] = true
	}
	return len(named)
}
