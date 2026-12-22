package presence

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

// Entry is one bot's state as garam is told it. It carries no word of
// what the bot does: the daemon's summary can hold a private chat's
// first line.
type Entry struct {
	GRN   string
	State State
}

// Report is what this PC tells garam of its bots.
type Report struct {
	// Revision counts the PC's changes: with Changes or All, the count
	// these make it; without, the one it is at.
	Revision int64
	// All says Changes replaces all that garam has of the PC.
	All     bool
	Changes []Entry
}

// Answer is what garam holds of the PC.
type Answer struct {
	Revision int64
	// Refused are the GRNs the person may not report for.
	Refused []string
}

// ErrUnserved is a garam that does not take a PC's report yet.
var ErrUnserved = errorx.NewWithCode(errorx.KindUnknown, "presence.unserved",
	"the server does not take a PC's report yet", nil)

// Runner tells garam of this PC's bots.
type Runner interface {
	ReportRunner(ctx context.Context, r Report) (Answer, error)
}

// Each reports every registered bot by itself, for a garam that takes
// no PC's report. registeredbot.Service is it.
type Each interface {
	Present(ctx context.Context) error
}
