package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
)

// RemoteDevicesParts is what this PC's part in remote use is given from
// outside the hub.
type RemoteDevicesParts struct {
	// Repository keeps the list of the person's devices and what was
	// exchanged with them.
	Repository remote.Repository
	// Keyring keeps this PC's device keys.
	Keyring remote.Keyring
	// Relay is garam as the devices meet through it.
	Relay remote.Relay
	// Confirmer asks the person for the system's password before the
	// approval key is used.
	Confirmer remote.Confirmer
	// Daemon says how the bots' daemon runs the bots.
	Daemon daemonStatus
	// StopWorkers stops the workers of a bot's chat, nil where this PC
	// keeps none.
	StopWorkers func(ctx context.Context, bot, chat string) error
	// Speech picks the language this PC words things in.
	Speech *Speech
	// Person says who is signed in, without reaching garam.
	Person func() (string, error)
	// Now is the clock, nil for the system's.
	Now func() time.Time
	// LookEvery is how often the PC looks which bots its devices may
	// know of, 0 for the service's own.
	LookEvery time.Duration
	// Changed is called as what another PC said changes, nil for none.
	Changed func()
	// Requested is called as a phone's request opens a window, nil for
	// none.
	Requested func()
	// Locked says whether the screen is locked, nil for never.
	Locked func(context.Context) bool
	Log    *slog.Logger
}

// NewRemoteDevices returns the service by which the owner's other
// devices reach hub. It does nothing until it is run, and asks garam
// nothing until the person turns remote use on.
func NewRemoteDevices(hub Hub, p RemoteDevicesParts) remote.Service {
	served := servedHub(hub, p)
	return remote.NewService(remote.Config{
		Repository: p.Repository,
		Keyring:    p.Keyring,
		Relay:      p.Relay,
		Confirmer:  p.Confirmer,
		Hub:        served,
		Person:     p.Person,
		Now:        p.Now,
		LookEvery:  p.LookEvery,
		Changed:    p.Changed,
		Requested:  p.Requested,
		Locked:     p.Locked,
		Log:        p.Log,
	})
}

// servedHub is hub as the owner's other devices reach it.
func servedHub(hub Hub, p RemoteDevicesParts) *RemoteHub {
	return NewRemoteHub(hub.Participants, hub.Registered, p.Daemon, hub.Messages, hub.record).
		WithWaiting(waitsOf(hub, p.Speech)).WithWorkers(p.StopWorkers)
}

// waitsOf is what waits for the owner in hub. A part the hub has none of
// is left nil, never a nil pointer in an interface.
func waitsOf(hub Hub, speech *Speech) Waits {
	inbox := NewMessageService(hub.Messages)
	w := Waits{Speech: speech, Messages: hub.Messages}
	if hub.HeldTasks != nil {
		inbox = WithHeldTasks(inbox, hub.HeldTasks)
		w.Held = hub.HeldTasks
	}
	if hub.Cards != nil {
		inbox = WithCards(inbox, hub.Cards)
		w.Cards = hub.Cards
	}
	if hub.Tasks != nil {
		w.Tasks = hub.Tasks
	}
	if hub.taskRecords != nil {
		w.Records, w.Moved = hub.taskRecords, hub.tasksMoved
	}
	w.Inbox = inbox
	return w
}
