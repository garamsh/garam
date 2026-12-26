// Package registeredbot is a bot this PC runs for an organization: a
// second local bot, seeded with the SOUL of the one its owner offered
// and nothing else of it, with a workspace and an inbox of its own,
// tagged with the organization (ADR-0258, ADR-0251, ADR-0255). It holds
// no credential of its own: it acts by the delegated token the
// session's key asks garam for (garam-server ADR-0374). Nothing of the owner's bot is copied or shared,
// and ending unlinks the bot, which stays on this PC with its owner,
// without merging what it learned into any other.
package registeredbot

import (
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"

	"github.com/garamsh/garam/lib/errorx"
)

// State is where a registration stands, as garam holds it.
type State string

// The states of a registration (ADR-0251 decision 3).
const (
	StateRequested State = "requested"
	StateActive    State = "active"
	StateEnded     State = "ended"
)

// Offer is all that crosses to an organization: the bot's name and SOUL,
// and where and how it runs.
type Offer struct {
	Name string `json:"name"`
	SOUL string `json:"soul"`
	// Isolation is isolated or on_this_pc, as the PC's workspace reads.
	Isolation string `json:"isolation"`
	// WorkspaceKind is the kind of workspace the owner chose for the bot
	// a registration makes. Empty follows the PC's default.
	WorkspaceKind string `json:"workspaceKind"`
}

// Registration is one of this PC's registered bots.
type Registration struct {
	ID           string `json:"id"`
	Organization string `json:"organization"`
	// Slug is what the organization's paths name the bot by.
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	State       State  `json:"state"`
	SoulVersion int    `json:"soulVersion"`
	// Bot is the local bot made on acceptance, empty before.
	Bot       string    `json:"bot"`
	CreatedAt time.Time `json:"createdAt"`
	EndedAt   time.Time `json:"endedAt"`
	// SOUL is the text the organization holds, which the local bot is
	// seeded with. It is not shown in lists.
	SOUL string `json:"-"`
	// Isolation is the isolation the organization was last told, isolated
	// or on_this_pc, empty before it was told.
	Isolation string `json:"isolation"`
	// AI is the AI the organization was last told the bot runs on, by
	// this PC or, where the bot is not here, by the one that runs it. It
	// is zero before it was told, and AIToldAt is when, by garam's clock.
	AI       AI        `json:"ai"`
	AIToldAt time.Time `json:"aiToldAt"`
	// Look is how the organization was last told the bot is drawn, the
	// zero look before it was told.
	Look participant.Drawn `json:"-"`
	// WorkspaceKind is the kind of workspace the owner chose for the bot,
	// empty where it follows the PC's default.
	WorkspaceKind string `json:"workspaceKind"`
	// Disconnected says an ended registration's bot was cut off from the
	// organization. The bot itself stays on this PC.
	Disconnected bool `json:"disconnected"`
	// Halted says an ended registration's bot was stopped, which is done
	// once: its owner may start it again while the rest of the end is
	// repeated.
	Halted bool `json:"-"`
	// Seat is the seat the bot fills or filled, empty for a registration
	// the organization has not answered as a seat.
	Seat string `json:"seat"`
	// Personal is the owner's bot this one is shown as one with.
	Personal string `json:"personal"`
	// Paused is why this PC does not carry for the bot.
	Paused Paused `json:"paused"`
	// Withheld is what of the owner's was taken from the bot, which they
	// have not been shown to have seen.
	Withheld []Given `json:"withheld"`
	// Gone says the owner deleted the bot.
	Gone bool `json:"-"`
	// Held says the owner took the organization off this PC while the
	// app offered that, so the bot is not connected again until its
	// owner starts it or accepts a seat for it (ADR-0434). Save does not
	// write it.
	Held bool `json:"-"`
	// Aside says a registration with no seat was ended because its
	// organization left the account's list, so it connects again once
	// garam answers it active to the account signed in (ADR-0434).
	Aside bool `json:"-"`
}

// AI is what a bot runs on (ADR-0394 decision 19).
type AI struct {
	// Engine is the engine's catalog ID, empty where the PC does not
	// know the bot's.
	Engine string `json:"engine"`
	// Company is whose models the engine runs, empty where it follows
	// what the owner signs in with.
	Company string `json:"company"`
	// Model is the engine's model, empty where the engine chooses.
	Model string `json:"model"`
}

// Remote is a registration as the organization answers it.
type Remote struct {
	Slug        string
	Name        string
	State       State
	SoulVersion int
	// SOUL is the text of the version the organization holds, answered
	// to the owner on a read of one registration.
	SOUL string
	// Owner is the GRN of the member who owns it.
	Owner string
	// AI is what garam was told the bot runs on, zero where it does not
	// say, and AIToldAt when it was told.
	AI       AI
	AIToldAt time.Time
}

// Mail is one mail of an organization's member to a registered bot.
type Mail struct {
	ID string
	// Person is the identifier of the member or the bot who wrote it.
	Person string
	// Team is the address of the team whose answer it is, empty for mail
	// of a person's or a bot's own.
	Team string
	// Closed says that garam wrote it, since that team was deleted.
	Closed bool
	Body   string
	At     time.Time
	// Standing is where the person stands to the bot's organization, as
	// garam marked the mail (ADR-0321).
	Standing string
}

var (
	// ErrUnknown is a registration this PC holds none of.
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "registeredbot.unknown", "this PC has no such registered bot", nil)
	// ErrState is a call that the registration's state does not allow.
	ErrState = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.state",
		"the registration is not in a state that allows that", nil)
	// ErrUntold is a server that takes no word of a bot's AI yet.
	ErrUntold = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.untold",
		"the organization's server does not take which AI a bot runs on yet", nil)
	// ErrSOUL is an offer with no SOUL or no name.
	ErrSOUL = errorx.NewWithCode(errorx.KindInvalidArgument, "registeredbot.soul", "offer a name and a SOUL", nil)
)

// Acting is what an active registered bot acts as at the platform: the
// organization it acts in and its slug there.
type Acting struct {
	Organization string
	Slug         string
}

// ErrNotRegistered is a bot with no active registration, which has no
// organization to act in.
var ErrNotRegistered = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.not_registered",
	"that bot is not registered with an organization", nil)
