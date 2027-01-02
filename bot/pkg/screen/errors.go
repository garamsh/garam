package screen

import (
	"errors"
	"fmt"
)

// The error names of the screen tools (docs/architecture/screen-targets.md). A tool answers one as
// its error's first word, so the engine reads which it is without parsing the rest.
const (
	// CodeTargetRequired is a call that names no target, or a target the bot has none of. An omitted
	// target never means this desktop.
	CodeTargetRequired = "target-required"
	// CodeStaleRef is a ref of a screen_read answer that a later read replaced.
	CodeStaleRef = "stale-ref"
	// CodeSiteRefused is an address the target does not open: a scheme other than http and https, or
	// a host the target does not list, at open, at navigation or at a redirect.
	CodeSiteRefused = "site-refused"
	// CodeTakenOver is a call while the person holds the target, from a take over until a hand back.
	CodeTakenOver = "taken-over"
	// CodeInUse is a call while a turn of another of the Bots that share the target holds it.
	CodeInUse = "in-use"
	// CodeStopped is a target the owner or an organization has stopped.
	CodeStopped = "stopped"
	// CodeNotConfirmed is a task of the Bot that the owner has not confirmed for the screen: a task
	// the person gave at the PC is its own confirmation, and any other is asked about once.
	CodeNotConfirmed = "not-confirmed"
	// CodeInvalidArgument is a call that lacks what it needs, or whose arguments contradict each other.
	CodeInvalidArgument = "invalid-argument"
)

// Error is a refusal a tool answers, named by one of the codes.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func refuse(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// What the person's own calls of a Manager are refused with.
var (
	// ErrNoTarget is a target the Bot does not declare on.
	ErrNoTarget = errors.New("the Bot has no such target on")
	// ErrHeld is a take over of a target the person holds already.
	ErrHeld = errors.New("the target is held")
	// ErrNotHeld is a hand back, or an input, of a target the person does not hold.
	ErrNotHeld = errors.New("the target is not held")
	// ErrNotRunning is a stream or an input of a target that has no browser running.
	ErrNotRunning = errors.New("the target is not running")
	// ErrStopped is a call of the person at a target the organization's decision refuses: it is as stopped
	// for the person as for the Bot.
	ErrStopped = errors.New("the target is stopped")
	// ErrFrameTooLarge is a frame past MaxScreenshot.
	ErrFrameTooLarge = errors.New("the frame is larger than the screen sends")
	// ErrNoClear is a Clear of a target whose source cannot empty its profile.
	ErrNoClear = errors.New("the target's profile cannot be cleared")
)
