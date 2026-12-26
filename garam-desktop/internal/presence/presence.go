// Package presence decides what each bot of this PC is doing and tells
// garam (ADR-0398 decisions 5 and 6).
package presence

import (
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// State is what a participant is told a bot is.
type State string

// The states.
const (
	Offline State = "offline"
	Online  State = "online"
	Working State = "working"
)

// Silence is how long a daemon goes unanswered before its bots are
// offline.
const Silence = 15 * time.Second

// Facts is what a bot's state is read from besides what the daemon
// says of the bot.
type Facts struct {
	// Silent says the daemon has not answered for Silence.
	Silent bool
	// Off says the bot is switched off at garam.
	Off bool
	// Waiting says the task in hand waits for a person's answer or
	// permission.
	Waiting bool
	// Elsewhere says the task in hand is none of the workspace's whose
	// state is asked: its owner's, told to nobody else.
	Elsewhere bool
}

// StateOf decides the state of bot, the first that holds. A bot that
// cannot take a task, whatever the reason, is offline; one that waits
// for its owner is online.
func StateOf(bot place.Bot, f Facts) State {
	switch {
	case f.Silent || bot.Fault == place.Unresponsive:
		return Offline
	case bot.Stopped || f.Off || bot.Available == nil || bot.Available.Status != "True":
		return Offline
	case bot.Activity.Current != nil && !f.Waiting && !f.Elsewhere:
		return Working
	}
	return Online
}
