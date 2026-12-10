package participant

import "context"

// Repository keeps participants.
type Repository interface {
	// Add keeps p. An ID already kept is ErrTaken.
	Add(ctx context.Context, p Participant) error
	// Remove forgets a participant that never came to exist.
	Remove(ctx context.Context, id string) error
	// List answers every participant, ordered by ID.
	List(ctx context.Context) ([]Participant, error)
}
