package participant

import "context"

// Repository keeps participants.
type Repository interface {
	// Add keeps p. An ID a participant or a group holds is ErrTaken.
	Add(ctx context.Context, p Participant) error
	// Remove forgets a participant that never came to exist.
	Remove(ctx context.Context, id string) error
	// List answers every participant, ordered by ID.
	List(ctx context.Context) ([]Participant, error)
	// Get answers the participant id. None is ErrUnknown.
	Get(ctx context.Context, id string) (Participant, error)
	// AddGroup keeps g and its members. An ID a participant or a group
	// holds is ErrTaken.
	AddGroup(ctx context.Context, g Group) error
	// Group answers the group id with its members. None is ErrUnknown.
	Group(ctx context.Context, id string) (Group, error)
	// Leads reports whether lead leads a group member is in.
	Leads(ctx context.Context, lead, member string) (bool, error)
}
