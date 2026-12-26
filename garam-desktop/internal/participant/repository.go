package participant

import "context"

// Repository keeps participants.
type Repository interface {
	// Add keeps p. An ID a participant or a group holds is ErrTaken.
	Add(ctx context.Context, p Participant) error
	// AddBot is Add, keeping with p the Bot that is not yet declared.
	AddBot(ctx context.Context, p Participant, d Declaration) error
	// Redeclare is AddBot, forgetting with it the pending Bot of the
	// participant from, so that one declaration is never pending twice.
	Redeclare(ctx context.Context, from string, p Participant, d Declaration) error
	// Pending answers the Bots kept and not declared, ordered by name.
	Pending(ctx context.Context) ([]Declaration, error)
	// Declared forgets the pending Bot of the participant id.
	Declared(ctx context.Context, id string) error
	// SetHarness keeps harness as the engine of the participant id.
	// None is ErrUnknown.
	SetHarness(ctx context.Context, id, harness string) error
	// SetWorkspaceKind keeps kind as where the bot id works; empty
	// follows the default. None is ErrUnknown.
	SetWorkspaceKind(ctx context.Context, id string, kind WorkspaceKind) error
	// WorkspaceDefault answers the kind a bot that names none works in.
	WorkspaceDefault(ctx context.Context) (WorkspaceKind, error)
	// SetWorkspaceDefault keeps the default kind.
	SetWorkspaceDefault(ctx context.Context, kind WorkspaceKind) error
	// Lock waits until no creation, repair or reading and keeping of an
	// engine or workspace kind, of this process or another, holds the
	// repository, and holds it until unlock. It is not held while the
	// daemon waits for a Bot's task.
	Lock(ctx context.Context) (unlock func() error, err error)
	// Remove forgets a participant that never came to exist.
	Remove(ctx context.Context, id string) error
	// List answers every participant, ordered by ID.
	List(ctx context.Context) ([]Participant, error)
	// Get answers the participant id. None is ErrUnknown.
	Get(ctx context.Context, id string) (Participant, error)
	// SetName replaces the display name of the participant id. None is
	// ErrUnknown.
	SetName(ctx context.Context, id, name string) error
	// SetLook replaces the look of the participant id.
	SetLook(ctx context.Context, id, look string) error
	// AddGroup keeps g and its members. An ID a participant or a group
	// holds is ErrTaken.
	AddGroup(ctx context.Context, g Group) error
	// Group answers the group id with its members. None is ErrUnknown.
	Group(ctx context.Context, id string) (Group, error)
	// Groups answers every group with its members, ordered by ID.
	Groups(ctx context.Context) ([]Group, error)
	// Leads reports whether lead leads a group member is in.
	Leads(ctx context.Context, lead, member string) (bool, error)
}
