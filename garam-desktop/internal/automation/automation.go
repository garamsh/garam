// Package automation owns the owner's scheduled automations: a schedule,
// a bot and a text, each firing as chat from the owner while the app runs
// (ADR-0219 decision 17).
package automation

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Automation is one text the owner has the hub chat to a bot on a
// schedule.
type Automation struct {
	ID       string   `json:"id"`
	Bot      string   `json:"bot"`
	Schedule Schedule `json:"schedule"`
	Text     string   `json:"text"`
	On       bool     `json:"on"`
	// LastFiredAt is when it last fired, nil for one that never did.
	LastFiredAt *time.Time `json:"lastFiredAt"`
	// NextAt is when it fires next, nil for one turned off: its first
	// due time after Since, or the time it was read at where that has
	// come. The hub answers it and keeps none.
	NextAt *time.Time `json:"nextAt"`
	// Since is the instant after which a due time is still to be fired:
	// the last due time fired, or when the schedule was set or turned on.
	Since time.Time `json:"-"`
}

// Draft is what the owner says of an automation.
type Draft struct {
	Bot      string   `json:"bot"`
	Schedule Schedule `json:"schedule"`
	Text     string   `json:"text"`
	On       bool     `json:"on"`
}

var (
	// ErrSchedule is a schedule of none of the shapes Schedule has.
	ErrSchedule = errorx.New(errorx.KindInvalidArgument,
		"a schedule is every N minutes or hours, daily at a time, or weekly on days at a time")
	// ErrText is an automation with nothing to say.
	ErrText = errorx.New(errorx.KindInvalidArgument, "an automation needs a text")
	// ErrLong is a text longer than a message to a bot takes, which
	// would fail at every firing.
	ErrLong = errorx.New(errorx.KindInvalidArgument, "the text is longer than a message to a bot takes")
	// ErrBot is an automation for no bot.
	ErrBot = errorx.New(errorx.KindInvalidArgument, "an automation is for a bot")
	// ErrUnknown is an automation the hub does not hold.
	ErrUnknown = errorx.New(errorx.KindNotFound, "no such automation")
)
