// Package registeredbot is a bot this PC runs for an organization: a
// second local bot, seeded with the SOUL of the one its owner offered
// and nothing else of it, with a workspace and an inbox of its own and a
// credential of its own, tagged with the organization (ADR-0258,
// ADR-0251, ADR-0255). Nothing of the owner's bot is copied or shared,
// and ending unlinks the bot without merging what it learned into any
// other.
package registeredbot

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// State is where a registration stands, as garam holds it.
type State string

// The states of a registration (ADR-0251 decision 3).
const (
	StateRequested State = "requested"
	StateInvited   State = "invited"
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
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	State State  `json:"state"`
	// StartedBy is owner or organization.
	StartedBy   string `json:"startedBy"`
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
	// WorkspaceKind is the kind of workspace the owner chose for the bot,
	// empty where it follows the PC's default.
	WorkspaceKind string `json:"workspaceKind"`
	// Removed says the bot was deleted from this PC after the
	// registration ended.
	Removed bool `json:"removed"`
	// Credentialed says the bot's own credential is in the keyring.
	Credentialed bool `json:"credentialed"`
}

// Remote is a registration as the organization answers it.
type Remote struct {
	Slug        string
	Name        string
	State       State
	StartedBy   string
	SoulVersion int
	// SOUL is the text of the version the organization holds, answered
	// to the owner on a read of one registration.
	SOUL string
	// Owner is the GRN of the member who owns it.
	Owner string
}

// Mail is one mail of an organization's member to a registered bot.
type Mail struct {
	ID string
	// Person is the member's GRN.
	Person string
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
	// ErrSOUL is an offer with no SOUL or no name.
	ErrSOUL = errorx.NewWithCode(errorx.KindInvalidArgument, "registeredbot.soul", "offer a name and a SOUL", nil)
)

// Acting is what an active registered bot presents to the platform: the
// organization it acts in and its own credential.
type Acting struct {
	Organization string
	Slug         string
	Token        string
}

// ErrNotRegistered is a bot with no active registration, which has no
// organization to act in.
var ErrNotRegistered = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.not_registered",
	"that bot is not registered with an organization", nil)

// ErrNoCredential is a registered bot whose credential this PC does not
// hold: it was never collected, or the keyring lost it.
var ErrNoCredential = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.no_credential",
	"this PC holds no credential for that registered bot", nil)
