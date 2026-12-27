package bottool

import (
	"context"
	"slices"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// Skills is the skills bots are given, each read as the bot itself. Those
// of a registered bot are its organization's, which garam decides
// (ADR-0429).
type Skills interface {
	List(ctx context.Context, bot string) ([]hubtool.Skill, error)
	Read(ctx context.Context, bot, id string) (hubtool.SkillText, error)
}

// WithSkills gives the registered bots the skills k answers.
func WithSkills(k Skills) Option {
	return func(s *service) { s.skills = k }
}

// WithOwnSkills gives the owner's bots the skills k answers, which k
// decides bot by bot (ADR-0431).
func WithOwnSkills(k Skills) Option {
	return func(s *service) { s.ownSkills = k }
}

// SkillFinder is the looking for skills that could be added to one of
// the owner's bots (ADR-0432).
type SkillFinder interface {
	Find(ctx context.Context, bot, work string) ([]hubtool.FoundSkill, error)
}

// WithSkillFinder lets the owner's bots find skills with f.
func WithSkillFinder(f SkillFinder) Option {
	return func(s *service) { s.finder = f }
}

type findAs struct {
	service *service
	finder  SkillFinder
	call    Call
}

var _ hubtool.SkillFinder = findAs{}

// Find implements hubtool.SkillFinder. What it finds is another's.
func (a findAs) Find(ctx context.Context, work string) ([]hubtool.FoundSkill, error) {
	found, err := a.finder.Find(ctx, a.call.Bot, work)
	if err != nil || len(found) == 0 {
		return found, err
	}
	return found, a.service.took(ctx, a.call, true)
}

// fromOrganization is who gave a skill an organization applies.
const fromOrganization = "organization"

// skillsAs is Skills as one bot. A registered bot's are all
// garam-server's, and of the owner's bot those of an organization.
type skillsAs struct {
	service *service
	skills  Skills
	call    Call
	limited bool
}

var _ hubtool.Skills = skillsAs{}

// List implements hubtool.Skills.
func (a skillsAs) List(ctx context.Context) ([]hubtool.Skill, error) {
	all, err := a.skills.List(ctx, a.call.Bot)
	outside := a.limited && len(all) > 0 || slices.ContainsFunc(all, func(s hubtool.Skill) bool {
		return s.From == fromOrganization
	})
	if outside {
		if marking := a.service.took(ctx, a.call, true); marking != nil {
			return nil, marking
		}
	}
	return all, err
}

// Read implements hubtool.Skills.
func (a skillsAs) Read(ctx context.Context, id string) (hubtool.SkillText, error) {
	text, err := a.skills.Read(ctx, a.call.Bot, id)
	if err != nil {
		return text, err
	}
	outside := a.limited
	if !outside {
		// Its text does not say who gave it, so the list is asked; one
		// it cannot say of is taken for an organization's.
		all, err := a.skills.List(ctx, a.call.Bot)
		i := slices.IndexFunc(all, func(s hubtool.Skill) bool { return s.ID == id })
		outside = i >= 0 && all[i].From == fromOrganization || i < 0 && err != nil
	}
	return text, a.service.took(ctx, a.call, outside)
}
