package screen

import "fmt"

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
