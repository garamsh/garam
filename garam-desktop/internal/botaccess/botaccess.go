// Package botaccess is the PC's rule for who may open whose bot, and
// the record of every time one bot was opened by another subject. The
// rule is one fixed table of three subjects with no policy language and
// no custom roles; the OS and mvmd enforce, and the table decides what
// the app offers and asks them for (ADR-0257).
package botaccess

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Subject is who acts: one of the three the table knows.
type Subject string

// The subjects of the table, in the service's terms.
const (
	// SubjectOwner is the PC's administrator, the signed-in person.
	SubjectOwner Subject = "owner"
	// SubjectPersonalBot is a bot that acts for the owner.
	SubjectPersonalBot Subject = "personal_bot"
	// SubjectRegisteredBot is a bot registered with an organization: a
	// principal of its own (ADR-0251).
	SubjectRegisteredBot Subject = "registered_bot"
)

// Target is what of a bot is opened.
type Target string

// The targets of the table.
const (
	TargetMailbox   Target = "mailbox"
	TargetChat      Target = "chat"
	TargetWorkspace Target = "workspace"
)

// Action is what a subject does to a target. The first version has one.
type Action string

// ActionOpen is entering a mailbox, chat or workspace, or chatting
// with the bot.
const ActionOpen Action = "open"

// Entry is one line of a bot's record: that subject opened target of
// the bot.
type Entry struct {
	ID string `json:"id"`
	// Bot is the bot that was opened.
	Bot string `json:"bot"`
	// Subject is the owner or the personal bot that opened it.
	Subject Subject `json:"subject"`
	// Actor is the participant that acted: the owner or the personal
	// bot's identifier.
	Actor    string    `json:"actor"`
	Target   Target    `json:"target"`
	OpenedAt time.Time `json:"openedAt"`
	// Sent is when the organization was told, zero while it is not or
	// where the bot is registered with none.
	Sent time.Time `json:"sent"`
}

// Request is one open: actor opens target of bot.
type Request struct {
	// Actor is the participant that acts.
	Actor string
	// Bot is the participant whose mailbox, chat or workspace is opened.
	Bot    string
	Target Target
}

// Opened is what an allowed open tells the app.
type Opened struct {
	// Notice is the organization of a registered bot a personal bot
	// opened that is none of its own: the screen says so. Empty
	// otherwise.
	Notice string `json:"notice"`
}

// ErrDenied is an open the table does not allow.
var ErrDenied = errorx.NewWithCode(errorx.KindPermissionDenied, "botaccess.denied",
	"that bot may not open another's mailbox, chat or workspace", nil)
