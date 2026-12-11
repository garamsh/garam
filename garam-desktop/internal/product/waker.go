package product

import "context"

// Woken is what came of waking the owner a move reached.
type Woken string

// The outcomes of a wake.
const (
	// WokenTask is a bot given the wake as a task.
	WokenTask Woken = "woken"
	// WokenNotified is a person notified.
	WokenNotified Woken = "notified"
	// WokenHeld is a wake the permission check holds for the owner.
	WokenHeld Woken = "held"
	// WokenDenied is a wake the permission check denies.
	WokenDenied Woken = "denied"
	// WokenNobody is a move that woke nobody.
	WokenNobody Woken = "not-woken"
)

// Wake is the wake a move asks of the owner of the process it reached.
type Wake struct {
	// ID is the move's. Asked again under the same ID, a waker answers
	// the first outcome and wakes nobody twice.
	ID string
	// Actor is who moved the item, the permission check's principal.
	Actor string
	// Task is the actor's task in hand, empty for the owner.
	Task string
	// From and To are the owners, as the processes keep them, of the
	// process the item left and the one it reached: a participant or a
	// group, for permission.HandOff. From is empty for a creation.
	From, To string
	Item     string
	// Text is what the woken reads: the product's, the process's and the
	// item's names and identifiers, and the tools to act with.
	Text string
}

// Waker wakes the owner a move reached: a bot as a task, a person by a
// notification, a group through its lead.
type Waker interface {
	Wake(ctx context.Context, w Wake) (Woken, error)
}
