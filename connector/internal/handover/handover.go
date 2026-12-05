// Package handover takes the one-time tokens the daemon holds for the
// `garam` controller binding, registers each at garam and reports the
// result back (interface 12 REG-1 to REG-6, CLI-6, CLI-7).
package handover

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Controller is the name registrations and the controller binding carry
// for garam (ADR-0196).
const Controller = "garam"

// Registration is one handover as the daemon lists it.
type Registration struct {
	ID         string
	Controller string
	State      State
}

// State is a registration's state. A state this package does not name
// is left alone.
type State string

// The states this package acts on (REG-1).
const (
	Pending State = "Pending"
	Claimed State = "Claimed"
)

// Outcome is what a claimed registration is reported as (REG-5): one
// of Registered and Failed.
type Outcome struct {
	registered bool
	message    string
}

// Registered reports a registration that bound a record.
func Registered(message string) Outcome {
	return Outcome{registered: true, message: message}
}

// Failed reports a registration that bound none.
func Failed(message string) Outcome { return Outcome{message: message} }

// IsRegistered tells the two outcomes apart.
func (o Outcome) IsRegistered() bool { return o.registered }

// Message is display text.
func (o Outcome) Message() string { return o.message }

var (
	// ErrSettled is a claim or report the registration no longer takes:
	// it was claimed or settled before, or is gone.
	ErrSettled = errorx.New(errorx.KindFailedPrecondition,
		"handover: the registration no longer takes this")
	// ErrUnsupported is a daemon of no release this connector speaks
	// (VER-3).
	ErrUnsupported = errorx.New(errorx.KindUnimplemented,
		"handover: the daemon serves no release this connector speaks")
)

// RetryAfterError is a daemon that asked for a wait (T-9).
type RetryAfterError struct{ After time.Duration }

func (e *RetryAfterError) Error() string {
	return "handover: the daemon asked for a wait of " + e.After.String()
}

// RetryAfter is the wait the daemon asked for.
func (e *RetryAfterError) RetryAfter() time.Duration { return e.After }

// Kind classifies the error for errorx.
func (*RetryAfterError) Kind() errorx.Kind { return errorx.KindUnavailable }
