package hubtool

import (
	_ "embed"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// maxGaramSkill bounds garam's own skill, in bytes (garam ADR-0433).
const maxGaramSkill = 4 << 10

//go:embed garam.md
var garamText string

// Garam answers garam's own skill, the one every bot the hub serves skills to is given. It is a text of
// this package, so reading it asks nobody.
func Garam() SkillText {
	return SkillText{Name: tasktool.GaramSkill, Body: strings.TrimSpace(garamText)}
}

// withGaram answers listed with garam's own skill at its end, where the one to be followed last is. A skill
// a source listed under garam's ID is left out: that ID reads garam's alone.
func withGaram(listed []Skill) []Skill {
	others := slices.DeleteFunc(slices.Clone(listed), func(s Skill) bool { return s.ID == tasktool.GaramSkill })
	return append(others, Skill{
		ID: tasktool.GaramSkill, Name: tasktool.GaramSkill, From: tasktool.GaramSkill,
		Summary: "When to use the chat, a mail, a task or Cowork, and when to ask first.",
	})
}
