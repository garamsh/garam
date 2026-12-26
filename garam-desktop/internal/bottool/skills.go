package bottool

import (
	"context"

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

// skillsAs is Skills as one bot.
type skillsAs struct {
	skills Skills
	bot    string
}

var _ hubtool.Skills = skillsAs{}

// List implements hubtool.Skills.
func (a skillsAs) List(ctx context.Context) ([]hubtool.Skill, error) {
	return a.skills.List(ctx, a.bot)
}

// Read implements hubtool.Skills.
func (a skillsAs) Read(ctx context.Context, id string) (hubtool.SkillText, error) {
	return a.skills.Read(ctx, a.bot, id)
}
