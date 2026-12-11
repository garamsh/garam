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
	// WokenHeld is a wake the permission check holds for the owner, who
	// has not yet approved or refused it.
	WokenHeld Woken = "held"
	// WokenDenied is a wake the permission check denies, or one held
	// that the owner refused.
	WokenDenied Woken = "denied"
	// WokenNobody is a move that woke nobody: a split's own, or one
	// whose actor is the next owner or leads the group that is.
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
	// Acts answers nil where actor may move an item from task: the
	// owner from none, a bot from the task it has in hand. Else it
	// answers why not, and the move is not made.
	Acts(ctx context.Context, actor, task string) error
	Wake(ctx context.Context, w Wake) (Woken, error)
	// Outcome answers what the wake it answered under id has come to
	// since: a held one, once the owner approves or refuses it.
	Outcome(ctx context.Context, id string) (Woken, error)
	// Withdraw refuses the wakes about items that wait for the owner.
	Withdraw(ctx context.Context, items []string) error
}
