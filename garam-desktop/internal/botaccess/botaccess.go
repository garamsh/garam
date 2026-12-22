// Package botaccess is the PC's rule for who may open whose bot's mailbox or chat, and
// the record of every time one bot was opened by another subject. The
// rule is one fixed table of three subjects with no policy language and
// no custom roles; the OS and mvmd enforce, and the table decides what
// the app offers and asks them for (ADR-0258).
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
	// SubjectEndedBot is a bot whose registration ended. It is in no row
	// of the table, so it opens nothing, its own included: it stays on
	// the PC with what it learned at the organization.
	SubjectEndedBot Subject = "ended_bot"
)

// Standing is how a bot stands with the organization it is registered
// with.
type Standing string

// The standings.
const (
	// NotRegistered is a bot of the owner's, registered with none.
	NotRegistered Standing = ""
	// Registered is a bot whose registration is active.
	Registered Standing = "active"
	// Ended is a bot whose registration ended.
	Ended Standing = "ended"
)

// Target is what of a bot is opened.
type Target string

// The targets of the table.
const (
	TargetMailbox Target = "mailbox"
	TargetChat    Target = "chat"
	// TargetDocument is a document the bot made.
	TargetDocument Target = "document"
)

// Action is what a subject does to a target. The first version has one.
type Action string

// ActionOpen is entering a mailbox or chatting with the bot.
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
	// Delivery says where the entry stands with the organization.
	Delivery Delivery `json:"delivery"`
	// Sent is when the entry left waiting, zero while it waits.
	Sent time.Time `json:"sent"`
	// Opens is how many opens the entry stands for: one, or more where a
	// full queue folded a repeated open into it.
	Opens int `json:"opens"`
}

// Delivery is where an entry stands with the organization of a
// registered bot.
type Delivery string

// The deliveries.
const (
	// Waiting is an entry the organization was not told of yet.
	Waiting Delivery = "waiting"
	// Told is an entry the organization was told of.
	Told Delivery = "told"
	// Merged is an entry of an open that went on within Window of a told
	// one, which tells it.
	Merged Delivery = "merged"
	// Local is an entry of a bot of no organization: it is kept here.
	Local Delivery = "local"
	// Left is an entry whose registration ended before it was told, so
	// no credential is left to tell it with. It stays in the record.
	Left Delivery = "ended"
)

// Queue is where telling one registered bot's organization has got to.
type Queue struct {
	// Waiting is how many entries wait.
	Waiting int `json:"waiting"`
	// Failures is the sends that failed in a row, zero when the last one
	// went through.
	Failures int `json:"failures"`
	// Since is when the sends began to fail, and Next when the next try
	// is due. Both are zero with no failure.
	Since time.Time `json:"since"`
	Next  time.Time `json:"next"`
	// Error is why the last send failed.
	Error string `json:"error"`
	// Full is whether Waiting reached MaxWaiting: a repeated open is then
	// folded into the waiting entry of the same actor and target within
	// Window, and one that cannot be folded is still written. Nothing is
	// dropped.
	Full bool `json:"full"`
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

// ErrEnded is what a Tracer answers when the registration of the bot
// ended, so nothing of it can be told any more.
var ErrEnded = errorx.NewWithCode(errorx.KindNotFound, "botaccess.ended",
	"the bot's registration ended", nil)

// ErrDenied is an open the table does not allow.
var ErrDenied = errorx.NewWithCode(errorx.KindPermissionDenied, "botaccess.denied",
	"that bot may not open another's mailbox or chat", nil)
