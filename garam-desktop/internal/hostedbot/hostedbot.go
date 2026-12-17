// Package hostedbot is a bot an organization asked a member to create
// and the member hosts on this PC (ADR-0315): the member's acceptance
// is the organization's approval of this PC as the bot's host. The PC
// holds the bot's supervisor credential in the keyring alone, runs a
// local bot seeded with the request's SOUL, tags it with the
// organization, and can stop it here or give it back.
package hostedbot

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// State is where a hosting stands on this PC.
type State string

// The states of a hosting. A stopped bot keeps its supervisor and its
// credential and runs nothing; a returned one holds neither, and its
// local bot is gone.
const (
	StateHosting  State = "hosting"
	StateStopped  State = "stopped"
	StateReturned State = "returned"
)

// Hosting is one bot this PC hosts for an organization.
type Hosting struct {
	ID string `json:"id"`
	// Request is the organization's request to create the bot.
	Request string `json:"request"`
	// Organization is the organization's slug.
	Organization string `json:"organization"`
	Name         string `json:"name"`
	// SOUL is the request's SOUL, which the local bot is seeded with.
	// It is not shown in lists.
	SOUL string `json:"-"`
	// Record is the GRN of the bot record the acceptance created, and
	// Supervisor the GRN of this PC's supervisor of it, both empty
	// before the approval.
	Record     string `json:"record"`
	Supervisor string `json:"supervisor"`
	// Bot is the local bot, empty before it is made.
	Bot   string `json:"bot"`
	State State  `json:"state"`
	// Enrollment is the identifier this PC chose for its approval, which
	// the enrollment presents again; Expires is when the approval stops
	// being spendable. Both are empty once the PC holds its credential.
	Enrollment string    `json:"-"`
	Expires    time.Time `json:"-"`
	// Approved says the platform holds the approval.
	Approved bool `json:"-"`
	// EnrollmentURL is where the PC spends the approval.
	EnrollmentURL string `json:"-"`
	// Credentialed says the supervisor credential is in the keyring.
	Credentialed bool `json:"credentialed"`
	// Isolation is the isolation the organization was last told,
	// isolated or on_this_pc, empty before it was told.
	Isolation string    `json:"isolation"`
	CreatedAt time.Time `json:"createdAt"`
	// Removed says the local bot of a returned hosting is gone.
	Removed bool `json:"removed"`
}

// Request is a request to create a bot, as the platform answers it to
// the person asked.
type Request struct {
	ID           string
	Organization string
	Name         string
	SOUL         string
	// State is asked, accepted, refused, withdrawn or lapsed.
	State string
	// Bot is the GRN of the bot an acceptance created.
	Bot string
}

// RequestAccepted is the state of a request the person accepted.
const RequestAccepted = "accepted"

// Approval is the person's approval of this PC as the bot's host.
type Approval struct {
	Enrollment   string
	HostName     string
	Expires      time.Time
	SecretSHA256 string
}

// Approved is what the platform answers an approval with.
type Approved struct {
	Record        string
	Supervisor    string
	EnrollmentURL string
}

var (
	// ErrUnknown is a hosting this PC holds none of.
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "hostedbot.unknown", "this PC hosts no such bot", nil)
	// ErrNotAccepted is a request that is not accepted, or not the
	// signed-in person's: there is nothing to host.
	ErrNotAccepted = errorx.NewWithCode(errorx.KindFailedPrecondition, "hostedbot.not_accepted",
		"accept the request before this PC hosts its bot", nil)
	// ErrState is a call that the hosting's state does not allow.
	ErrState = errorx.NewWithCode(errorx.KindFailedPrecondition, "hostedbot.state",
		"the hosted bot is not in a state that allows that", nil)
)
