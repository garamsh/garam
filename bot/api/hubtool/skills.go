package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// Skill is one skill the bot is given, in the JSON of garam's bot skill routes. Summary says when to use it,
// and is empty where its page has none (garam ADR-0429).
type Skill struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// From is who gave the skill: bot, owner, organization or garam. It
	// is empty where the answer does not say.
	From string `json:"from,omitempty"`
	// Places is every place the skill was given to that the bot is in, and From says whose text it is
	// wherever it was given (garam ADR-0523). It is empty where the answer does not say.
	Places []SkillPlace `json:"places,omitempty"`
}

// The kinds of a SkillPlace: the bot itself, a team it is a member of, all of its
// owner's bots and the whole of its organization.
const (
	SkillPlaceBot          = "bot"
	SkillPlaceTeam         = "team"
	SkillPlaceAllBots      = "all_bots"
	SkillPlaceOrganization = "organization"
)

// SkillPlace is one place a skill was given to. Name is a team's, and is empty for
// a team the bot may not read, which is said to be another team.
type SkillPlace struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// SkillText is the text of one skill, as an administrator applied it.
type SkillText struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// Skills is the skills one bot is given. The server decides which at each call, each listed once however
// many places give it and none before another, and no implementation keeps a text it asks another for.
type Skills interface {
	List(ctx context.Context) ([]Skill, error)
	// Read answers ErrUnknownSkill for one the bot is not given.
	Read(ctx context.Context, id string) (SkillText, error)
}

var (
	errNoSkills = errors.New("the hub reaches no skills for you")
	errSkill    = errors.New("skill is the id of one that " + ListSkills + " gave")
	// ErrSkillsNotAnswered is a garam that has no skills to answer.
	ErrSkillsNotAnswered = errors.New("there are no skills here: this garam does not answer them yet")
	// ErrSkillsUnread is a garam that cannot open what was applied.
	ErrSkillsUnread = errors.New("your organization's skills cannot be read now, which does not mean that " +
		"there are none: try again shortly")
	// ErrUnknownSkill is a skill the bot is not given, as one that does not exist.
	ErrUnknownSkill = errors.New("you are given no such skill: see " + ListSkills)
)

// UnreadSkills is a list read in part: what is answered with it is
// given, and N more could not be read, which does not mean they are
// gone.
type UnreadSkills struct{ N int }

// Error implements error.
func (u UnreadSkills) Error() string {
	one := "skills"
	if u.N == 1 {
		one = "skill"
	}
	return fmt.Sprintf("%d %s cannot be read now, which does not mean that there is none: try again shortly",
		u.N, one)
}

// SkillsFailed is what a read of the skills that garam answered with status is told as, and false where the
// refusal is told as any other.
func SkillsFailed(status int) (error, bool) {
	if status == http.StatusServiceUnavailable {
		return ErrSkillsUnread, true
	}
	return nil, false
}

// What an administrator applied is there to be followed, so no answer here is quoted as material.
func callSkills(ctx context.Context, skills Skills, name string, arguments json.RawMessage) (Answer, error) {
	if name == ReadSkill {
		return readSkill(ctx, skills, arguments)
	}
	if err := tasktool.Decode(arguments, &struct{}{}); err != nil {
		return Answer{}, err
	}
	listed, err := skills.List(ctx)
	// garam's own is read all the same, so a garam that answers no
	// skills still lists it, and says that the others were not read.
	unread := ""
	part, isPart := errors.AsType[UnreadSkills](err)
	switch {
	case errors.Is(err, ErrSkillsNotAnswered):
		unread = "the skills of your organization were not read: this garam does not answer them yet"
	case errors.Is(err, ErrSkillsUnread):
		unread = err.Error()
	case isPart:
		unread = part.Error()
	case err != nil:
		return Answer{}, err
	}
	return structured(struct {
		Skills []Skill `json:"skills"`
		Unread string  `json:"unread,omitempty"`
	}{withGaram(listed), unread})
}

func readSkill(ctx context.Context, skills Skills, arguments json.RawMessage) (Answer, error) {
	var a struct {
		Skill string `json:"skill"`
	}
	if err := tasktool.Decode(arguments, &a); err != nil {
		return Answer{}, err
	}
	// Neither of the two dots names a skill, and each would name another route.
	id := strings.TrimSpace(a.Skill)
	if id == "" || id == "." || id == ".." {
		return Answer{}, errSkill
	}
	if id == tasktool.GaramSkill {
		return once(Garam())
	}
	text, err := skills.Read(ctx, id)
	if err != nil {
		return Answer{}, err
	}
	return once(text)
}
