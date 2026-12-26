package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// FindSkills is the tool a bot looks for skills it could be given with (garam ADR-0432). It is not among
// Tools: a place serves it, by FindSkillsTool, where a person can add one to that bot.
const FindSkills = "find_skills"

// workRunes is the longest the work a bot looks for skills for is told.
const workRunes = 200

// FoundSkill is a skill that could be added to the bot. From is where it comes from: public, github, file or
// own. It has no text: nobody has chosen it yet.
type FoundSkill struct {
	ID      string
	Name    string
	Summary string
	From    string
}

// SkillFinder is the looking one bot does.
type SkillFinder interface {
	// Find answers the skills that suit work and the bot is not given, the closest first.
	Find(ctx context.Context, work string) ([]FoundSkill, error)
}

var (
	errNoFinding = errors.New("the hub finds no skills for you")
	errWork      = errors.New("work says in 1 to 200 characters what you need a skill for")
)

// IsFind says whether name is the tool that looks for skills.
func IsFind(name string) bool { return name == FindSkills }

// FindSkillsTool is FindSkills.
func FindSkillsTool() Tool {
	return Tool{
		Name: FindSkills,
		Description: "Find skills that could be added to you, for a piece of work you have no skill for. It answers " +
			"their ids, names and summaries, not their text. You cannot add one: offer those that fit to the person " +
			"with " + AskInChat + ", kind " + AskSkill + ". Say the work in the language they write in.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"work":{"type":"string","minLength":1,"maxLength":200,"description":"What you need a skill for"}},` +
			`"required":["work"],"additionalProperties":false}`),
	}
}

// foundSkill is a FoundSkill as a bot reads it.
type foundSkill struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary,omitempty"`
	From    string `json:"from"`
}

func callFind(ctx context.Context, finder SkillFinder, arguments json.RawMessage) (Answer, error) {
	var a struct {
		Work string `json:"work"`
	}
	if err := tasktool.Decode(arguments, &a); err != nil {
		return Answer{}, err
	}
	if work := strings.TrimSpace(a.Work); work == "" || utf8.RuneCountInString(work) > workRunes {
		return Answer{}, errWork
	}
	found, err := finder.Find(ctx, a.Work)
	if err != nil {
		return Answer{}, err
	}
	// Words of others that nobody has chosen for this bot are material.
	listed := make([]foundSkill, 0, len(found))
	for _, one := range found {
		listed = append(listed, foundSkill{
			ID: one.ID, Name: quotedLine(one.Name, nameRunes), Summary: quotedLine(one.Summary, aboutRunes),
			From: one.From,
		})
	}
	return structured(struct {
		Skills []foundSkill `json:"skills"`
	}{listed})
}
