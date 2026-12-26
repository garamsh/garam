// Package skill owns the person's own skills (ADR-0431): the texts they
// wrote or added, which of their bots each reaches, and what a bot is
// answered of them. A text is held to lib/skilltext before it is kept.
package skill

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Kind is where a skill's text came from.
type Kind string

// The kinds of a Skill.
const (
	// KindOwn is a text the person wrote here, the one kind whose text
	// they change.
	KindOwn Kind = "own"
	// KindFile is a file the person chose.
	KindFile Kind = "file"
	// KindGitHub is a file fetched from a GitHub address.
	KindGitHub Kind = "github"
	// KindPublic is a skill of garam's public list.
	KindPublic Kind = "public"
)

// The most skills the person keeps, and the most that reach one bot.
const (
	MaxSkills  = 200
	MaxForABot = 50
)

// Source is where a skill that was not written here is from. It is kept
// with the text, so that a later version of the source can be told from
// what was added.
type Source struct {
	// ID is the public list's ID of a skill taken from it.
	ID      string `json:"id"`
	URL     string `json:"url"`
	Path    string `json:"path"`
	Commit  string `json:"commit"`
	Version int    `json:"version"`
	Author  string `json:"author"`
	// License is the licence's SPDX identifier and LicenseText it in
	// full.
	License     string `json:"license"`
	LicenseText string `json:"licenseText"`
	// Left counts the files of the source that were not taken.
	Left int `json:"left"`
}

// Skill is one skill the person keeps.
type Skill struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
	// SHA256 is that of Body.
	SHA256 string `json:"sha256"`
	Kind   Kind   `json:"kind"`
	Source Source `json:"source"`
	Target
	// AllOff is the giving to all bots turned off, and Off the bots the
	// skill is turned off for. Turning off keeps the text and the target.
	AllOff    bool      `json:"allOff"`
	Off       []string  `json:"off"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
}

// Target is who a skill reaches: all the person's bots, or those of
// Bots, and nobody where it is neither.
type Target struct {
	AllBots bool     `json:"allBots"`
	Bots    []string `json:"bots"`
}

// Draft is the words of a skill.
type Draft struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

// Content is a text to keep and where it is from.
type Content struct {
	Draft
	Kind   Kind
	Source Source
}

var (
	// ErrUnknown is a skill that is not kept.
	ErrUnknown = errorx.New(errorx.KindNotFound, "there is no such skill")
	// ErrNotOwn is a change of the words of a text written elsewhere.
	ErrNotOwn = errorx.New(errorx.KindInvalidArgument, "only a skill written here can be edited")
	// ErrKind is a text of no kind that is added.
	ErrKind = errorx.New(errorx.KindInvalidArgument, "a skill is added from a file, a GitHub address or the public list")
	// ErrChanged is a new version other than the one the person saw.
	ErrChanged = errorx.NewWithCode(errorx.KindFailedPrecondition, "skill.changed",
		"the text is not the one that was shown", nil)
	// ErrTooMany is one skill over MaxSkills.
	ErrTooMany = errorx.NewWithCode(errorx.KindInvalidArgument, "skill.tooMany",
		"you keep as many skills as can be kept", nil)
	// ErrBotFull is a skill one of whose bots is given MaxForABot.
	ErrBotFull = errorx.NewWithCode(errorx.KindInvalidArgument, "skill.botFull",
		"a bot is given as many skills as it can be", nil)
	// ErrBotFullReferred is ErrBotFull of a skill that would fit but for
	// the organizations' skills turned on here, which another account's
	// are among and are not listed to this one.
	ErrBotFullReferred = errorx.NewWithCode(errorx.KindInvalidArgument, "skill.botFullReferred",
		"with the organizations' skills turned on here, by any account, a bot is given as many as it can be", nil)
	// ErrNotABot is a target that is no bot of the person's own.
	ErrNotABot = errorx.New(errorx.KindInvalidArgument, "a skill is given to bots of your own")
)
