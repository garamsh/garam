// Package organization owns the organizations this PC joined and what
// each of them sees of it: one representative bot, whose inbox takes
// the organization's mail, and the bots the owner registered with it. It also
// keeps which organization the app works in now, or none (ADR-0225,
// #2465).
//
// Joining is this PC's own record. The person belongs to the
// organization on garam.sh first, and leaving forgets the record alone,
// so this PC's bots and documents stay.
package organization

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Organization is one of the signed-in account's organizations, as
// garam answers it.
type Organization struct {
	// ID is what garam's paths name it by.
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Joined is an organization this PC joined.
type Joined struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// JoinedAt is when this PC joined it.
	JoinedAt time.Time `json:"joinedAt"`
	// Representative is the bot this PC is to the organization, whose
	// inbox takes the organization's mail: the one the owner chose, or
	// else the first assistant, or else the first bot. It is empty
	// while this PC has no bot.
	Representative string `json:"representative"`
	// Chosen says whether the owner chose the representative, rather
	// than it being the default.
	Chosen bool `json:"chosen"`
	// Registered are the other bots this PC's owner registered with the
	// organization, as a person joins it: it sees them as members,
	// ordered by identifier. The representative is never among them.
	Registered []string `json:"registered"`
}

// Overview is what the app shows of organizations: where it works now,
// the organizations this PC joined, and those it could join.
type Overview struct {
	// Current is the organization the app works in, empty for this PC
	// only.
	Current string `json:"current"`
	// Joined are the organizations this PC joined, in the order it
	// joined them.
	Joined []Joined `json:"joined"`
	// Joinable are the signed-in account's organizations this PC has
	// not joined, ordered by name. It is empty while nobody is signed
	// in.
	Joinable []Organization `json:"joinable"`
	// SignedIn says whether an account is signed in, which joining
	// needs.
	SignedIn bool `json:"signedIn"`
	// Owner is the signed-in person, whose every bot on this PC is: the
	// one an organization's screens show beside a registered bot. It is
	// empty while nobody is signed in or garam does not answer.
	Owner string `json:"owner"`
}

// BotUsage is an organization's month of the default bot cluster
// (ADR-0237): the bot-hours used against the limit.
type BotUsage struct {
	// Period is the first day of the month, UTC, as 2006-01-02.
	Period string `json:"period"`
	Hours  int    `json:"hours"`
	Limit  int    `json:"limit"`
	// State is ok, warning or limit.
	State string `json:"state"`
	// Notices is what the organization was told this month, once each.
	Notices []UsageNotice `json:"notices"`
}

// UsageNotice is one thing the organization was told about its usage.
type UsageNotice struct {
	// Kind is warning, limit or stopped.
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}

// Member is one person of an organization, as it lists them
// (ADR-0241).
type Member struct {
	// ID is what the organization's paths name the member by.
	ID string `json:"id"`
	// Name is the member's nickname, empty where garam holds none.
	Name string `json:"name"`
	// Role is owner, admin or member.
	Role  string    `json:"role"`
	Since time.Time `json:"since"`
	// You says the member is the signed-in account.
	You bool `json:"you"`
}

// Record is what the store holds of a joined organization.
type Record struct {
	ID       string
	Name     string
	JoinedAt time.Time
	// Representative is the bot the owner chose, empty for the default.
	Representative string
	Registered     []string
}

var (
	// ErrSignedOut is a join with no account signed in.
	ErrSignedOut = errorx.NewWithCode(errorx.KindFailedPrecondition, "organization.join_signed_out", "sign in to garam.sh to join an organization", nil)
	// ErrNotMember is a join of an organization the signed-in account
	// does not belong to.
	ErrNotMember = errorx.NewWithCode(errorx.KindNotFound, "organization.not_member",
		"the signed-in account does not belong to that organization; join it on garam.sh first", nil)
	// ErrUnknown is an organization this PC has not joined.
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "organization.unknown", "this PC has not joined that organization", nil)
	// ErrBot is a representative or a registered bot that is not one of
	// this PC's bots.
	ErrBot = errorx.NewWithCode(errorx.KindInvalidArgument, "organization.bot", "only this PC's bots can be registered with an organization", nil)
)
