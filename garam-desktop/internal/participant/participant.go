// Package participant owns who takes part in the hub: the owner and the
// bots, which are one type (ADR-0219 decision 3), and creating a bot.
package participant

import (
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Kind says whether a participant is a person or a bot, which only
// administration screens show.
type Kind string

// The kinds of a Participant.
const (
	KindPerson Kind = "person"
	KindBot    Kind = "bot"
)

// OwnerID is the identifier of the one person, the local
// operating-system user.
const OwnerID = "owner"

// organization is the organization the hub's identifiers compose into.
const organization = "local"

// MemoryNote follows a bot's SOUL in its declared instructions
// (ADR-0219 decision 6).
const MemoryNote = "Keep your memory in /workspace/MEMORY.md and in files under /workspace/memory/, " +
	"and read it before you work."

// Participant is a person or a bot. Its ID never changes and is never
// another's.
type Participant struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	Role string `json:"role"`
	// SOUL says who a bot is. The owner has none.
	SOUL string `json:"soul"`
}

// GRN is the participant's resource name. The store holds the ID alone,
// so joining an organization rewrites no row (ADR-0219 decision 4).
func (p Participant) GRN() grn.GRN {
	resource := "user"
	if p.Kind == KindBot {
		resource = "bot"
	}
	return grn.NewIn(organization, "iam", resource, p.ID)
}

// NewBot is what a person gives to create a bot.
type NewBot struct {
	// Name is the display name, which the identifier is made from.
	Name    string `json:"name"`
	Role    string `json:"role"`
	SOUL    string `json:"soul"`
	Harness string `json:"harness"`
	// Internet is the hosts the bot may reach.
	Internet []string `json:"internet"`
	// Size is the work environment's size. Empty is the standard one.
	Size string `json:"size"`
	// SessionFiles drops the bot's files with each task.
	SessionFiles bool `json:"sessionFiles"`
}

var (
	// ErrNoName is a bot without a display name.
	ErrNoName = errorx.New(errorx.KindInvalidArgument, "a bot needs a name")
	// ErrTaken is an identifier that is already held.
	ErrTaken = errorx.New(errorx.KindAlreadyExists, "the identifier is taken")
)
