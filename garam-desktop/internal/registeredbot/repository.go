package registeredbot

import "context"

// Repository keeps the registrations and the mail that crossed.
type Repository interface {
	// Add keeps r. An organization and slug already kept is ErrState.
	Add(ctx context.Context, r Registration) error
	// Get answers the registration id, or ErrUnknown.
	Get(ctx context.Context, id string) (Registration, error)
	// List answers every registration, oldest first.
	List(ctx context.Context) ([]Registration, error)
	// ByBot answers the registration whose local bot is bot.
	ByBot(ctx context.Context, bot string) (Registration, bool, error)
	// Save replaces what is kept of r.ID except its SOUL and Held.
	Save(ctx context.Context, r Registration) error
	// Unhold clears Held of the registration id.
	Unhold(ctx context.Context, id string) error
	// Delivered says whether the organization's mail remote reached
	// the registration's bot.
	Delivered(ctx context.Context, registration, remote string) (bool, error)
	// AddMail keeps that the hub's message is the organization's mail
	// remote, in for the organization's and out for a reply.
	AddMail(ctx context.Context, registration, message, remote string, in bool) error
	// Remote answers the organization's id of the message the
	// registration kept, and whether it was kept.
	Remote(ctx context.Context, registration, message string) (string, bool, error)
	// ReplyTold says whether the organization's mail remote was answered
	// already: it is answered once, so a second reply stays local.
	ReplyTold(ctx context.Context, registration, remote string) (bool, error)
	// Choose keeps k, in place of an earlier choice for its seat.
	Choose(ctx context.Context, k Kept) error
	// Choice answers the choice kept for org's seat.
	Choice(ctx context.Context, org, seat string) (Kept, bool, error)
	// Forget drops the choice kept for org's seat, if any.
	Forget(ctx context.Context, org, seat string) error
	// MovedMemory answers the version each page of the registration's
	// memory was written at on this PC.
	MovedMemory(ctx context.Context, registration string) (map[string]int, error)
	// KeepMoved keeps that m was written.
	KeepMoved(ctx context.Context, registration string, m MovedPage) error
	// Drop removes the registration id with all that is kept under it.
	Drop(ctx context.Context, id string) error
	// DropChoices removes what was chosen for every seat, so that no bot
	// is made of it.
	DropChoices(ctx context.Context) error
}
