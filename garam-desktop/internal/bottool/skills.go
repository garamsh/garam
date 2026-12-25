package bottool

import (
	"context"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// Skills is the skills each registered bot is given by its
// organization, read as the bot itself (ADR-0429). garam decides which.
type Skills interface {
	List(ctx context.Context, bot string) ([]hubtool.Skill, error)
	Read(ctx context.Context, bot, id string) (hubtool.SkillText, error)
}

// WithSkills gives the registered bots the skills k answers.
func WithSkills(k Skills) Option {
	return func(s *service) { s.skills = k }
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
