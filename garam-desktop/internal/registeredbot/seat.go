package registeredbot

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// SeatState is where a seat stands with the signed-in member, as garam
// answers it (ADR-0394).
type SeatState string

// The states of a seat as its member reads it.
const (
	// SeatAsked waits for the member's answer.
	SeatAsked SeatState = "asked"
	// SeatApplied waits for the organization's.
	SeatApplied SeatState = "applied"
	// SeatFilled holds the member's bot.
	SeatFilled SeatState = "filled"
	// SeatRemoved says the member's bot was taken out.
	SeatRemoved SeatState = "removed"
)

// Terms is one version of a seat's terms, which is what a seat's bot is
// told and what it is called.
type Terms struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	// Job is what the seat is for. It gives no right.
	Job string `json:"job"`
	// Instructions is empty where Hidden.
	Instructions string    `json:"instructions"`
	Hidden       bool      `json:"hidden"`
	At           time.Time `json:"at"`
}

// SeatRequest is one request of the organization's or one application
// of the member's. It is good once.
type SeatRequest struct {
	ID string `json:"id"`
	// ByOrganization says the member's answer is waited for.
	ByOrganization bool      `json:"byOrganization"`
	Version        int       `json:"version"`
	At             time.Time `json:"at"`
}

// PC is a PC of the member's, by its own word.
type PC struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Seat is a seat as the signed-in member reads it.
type Seat struct {
	Organization string `json:"organization"`
	// ID is what the organization's paths name the seat by.
	ID    string    `json:"id"`
	State SeatState `json:"state"`
	// Terms is the last version.
	Terms Terms `json:"terms"`
	// Accepted is the version the bot runs with, where that is not Terms.
	Accepted *Terms `json:"accepted"`
	// Declined is the version the member declined for the bot, zero for
	// none.
	Declined int      `json:"declined"`
	Keeper   string   `json:"keeper"`
	Teams    []string `json:"teams"`
	// Request is the live one while asked or applied.
	Request *SeatRequest `json:"request"`
	// Slug names the member's bot that is or was in the seat, empty for
	// none.
	Slug string `json:"slug"`
	// PC is where the bot runs, absent where no PC has said so.
	PC        *PC       `json:"pc"`
	Since     time.Time `json:"since"`
	RemovedAt time.Time `json:"removedAt"`
	// SkillsWaiting is how many of the organization's skills wait for
	// the member to accept them for the seat's bot (ADR-0429), zero
	// where garam says none.
	SkillsWaiting int `json:"skillsWaiting"`
}

// Running is the version the seat's bot runs with.
func (s Seat) Running() Terms {
	if s.Accepted != nil {
		return *s.Accepted
	}
	return s.Terms
}

// SeatView is a seat with what this PC holds of it.
type SeatView struct {
	Seat
	// Bot is the bot of this PC that is or was in the seat, empty for
	// none.
	Bot string `json:"bot"`
	// Personal is the owner's bot shown as one with Bot, empty for none.
	Personal string `json:"personal"`
	// Here says the seat names this PC.
	Here bool `json:"here"`
	// Paused is why this PC does not carry for Bot, empty where it does.
	Paused Paused `json:"paused"`
	// BringAgain says this PC is to make the seat's bot of a choice
	// made for instructions that have changed since, so the owner brings
	// the bot here again.
	BringAgain bool `json:"bringAgain"`
}

// Paused is why this PC keeps a seat's bot and does not carry for it.
type Paused string

// The reasons a bot is paused.
const (
	// PausedElsewhere is a seat that names another PC of the owner's.
	PausedElsewhere Paused = "elsewhere"
	// PausedDeveloperMode is a PC that runs bots with no sandbox.
	PausedDeveloperMode Paused = "developer_mode"
)

// Choice is what the owner fills a seat with on this PC. garam is told
// the engine and the model, and never the account.
type Choice struct {
	// Engine is the engine's catalog ID. Empty is the personal bot's,
	// or the default.
	Engine string `json:"engine"`
	// Model is one of the engine's, empty for the engine's own.
	Model string `json:"model"`
	// Account is the engine account of this PC, empty for the one in use.
	Account string `json:"account"`
	// WorkspaceKind is where the bot works, empty for the PC's default.
	WorkspaceKind string `json:"workspaceKind"`
	// Personal is the owner's bot the seat's bot is shown as one with,
	// empty for a new one.
	Personal string `json:"personal"`
}

// Kept is a Choice this PC keeps until the seat's bot is made.
type Kept struct {
	Choice
	Organization string
	Seat         string
	// Request is the organization's request the choice answers, empty
	// for a bot brought to this PC.
	Request string
	Version int
	// Key names the bot made of the choice before it is made.
	Key string
}

// Acceptance is what garam is told of an accepted request.
type Acceptance struct {
	Version   int
	PC        PC
	Isolation string
	AI        AI
}

// Application is a member's asking for a seat: an open one by its ID
// and the version read, or a new one by its terms.
type Application struct {
	Seat    string `json:"seat"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	Job     string `json:"job"`
	// Instructions is what the new seat's bot would be told.
	Instructions string `json:"instructions"`
}

var (
	// ErrPending is instructions that reach the bot when its current task
	// ends.
	ErrPending = errorx.NewWithCode(errorx.KindUnavailable, "registeredbot.pending",
		"the bot takes the new instructions when its task ends", nil)
	// ErrSeatChanged is a request, or terms, that are no longer what the
	// member read.
	ErrSeatChanged = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.seat_changed",
		"the seat changed since you read it", nil)
	// ErrSeatEngine is an engine that keeps its login with its records,
	// or takes a key a seat's bot is not yet given.
	ErrSeatEngine = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.seat_engine",
		"a seat's bot cannot run on that engine yet", nil)
	// ErrBotGone is a Key whose bot was made and is no more, so that
	// another Key is owed.
	ErrBotGone = errorx.New(errorx.KindAborted, "the bot made for the seat is gone")
	// ErrSeatInstructions is a change of what a seat's bot is told, which
	// comes from its seat (ADR-0394 decision 10).
	ErrSeatInstructions = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.seat_instructions",
		"a seat's bot takes its instructions from the seat", nil)
	// ErrBotBusy is a bot that cannot be asked to require a sandbox now,
	// as a change of it is under way or it is being deleted.
	ErrBotBusy = errorx.New(errorx.KindFailedPrecondition, "a change of the bot is under way")
	// ErrDeveloperMode is a PC that runs bots with no sandbox, or one
	// that cannot say whether it does.
	ErrDeveloperMode = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.developer_mode",
		"a PC that runs bots with no sandbox accepts no seat", nil)
	// ErrDaemonOld is a daemon too old to keep a bot that requires a
	// sandbox out of a workspace with none (release 0.29.0).
	ErrDaemonOld = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.daemon_old",
		"the daemon on this PC is too old for a seat: update it", nil)
	// ErrPersonal is a bot that cannot be connected to a seat.
	ErrPersonal = errorx.NewWithCode(errorx.KindFailedPrecondition, "registeredbot.personal",
		"that bot cannot be connected to the seat", nil)
)
