package bottasks

import (
	"context"
	"errors"
	"net/http"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// skills is the skills one bot is given by its organization (hubtool.Skills). garam decides which.
type skills struct{ as tasks }

var _ hubtool.Skills = skills{}

func (s skills) read(ctx context.Context, told func(int) (error, bool), out any, scope []string, route string, ids ...string) error {
	path, err := s.as.path(route, ids...)
	if err != nil {
		return err
	}
	return s.as.send(ctx, call{
		method: http.MethodGet, path: path, scope: scope, by: garamItself,
		absent: hubtool.ErrSkillsNotAnswered, told: told,
	}, out)
}

// List implements hubtool.Skills.
func (s skills) List(ctx context.Context) ([]hubtool.Skill, error) {
	var out struct {
		Items []hubtool.Skill `json:"items"`
	}
	// The second scope is what naming the teams they came from needs.
	err := s.read(ctx, hubtool.SkillsFailed, &out, []string{scopeSkills, scopeGroups}, "/bot-skills")
	// A bot that may not read teams is answered with none named.
	if errors.Is(err, hubtool.ErrSkillsNotAnswered) || errors.Is(err, errTokenRefused) {
		err = s.read(ctx, hubtool.SkillsFailed, &out, []string{scopeSkills}, "/bot-skills")
	}
	return out.Items, err
}

// Read implements hubtool.Skills.
func (s skills) Read(ctx context.Context, id string) (hubtool.SkillText, error) {
	var out hubtool.SkillText
	// A 404 that names what it did not find is of the skill: absent has taken the one of a missing route.
	err := s.read(ctx, func(status int) (error, bool) {
		if status == http.StatusNotFound {
			return hubtool.ErrUnknownSkill, true
		}
		return hubtool.SkillsFailed(status)
	}, &out, []string{scopeSkills}, "/bot-skills/{}", id)
	return out, err
}
