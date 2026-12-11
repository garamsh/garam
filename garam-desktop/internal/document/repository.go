package document

import "context"

// Repository keeps documents.
type Repository interface {
	// Add keeps d.
	Add(ctx context.Context, d Document) error
	// List answers every document without its content, the one changed
	// last first.
	List(ctx context.Context) ([]Summary, error)
	// Get answers the document id. None is ErrUnknown.
	Get(ctx context.Context, id string) (Document, error)
	// Update reads the document id, lets change alter it and keeps the
	// result, in one step no other process comes between, and answers
	// the document as change left it. None is ErrUnknown.
	Update(ctx context.Context, id string, change func(*Document)) (Document, error)
	// Remove forgets the document id. None is ErrUnknown.
	Remove(ctx context.Context, id string) error
}
