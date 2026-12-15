package automation

import "context"

// Repository keeps automations.
type Repository interface {
	// Add keeps r.
	Add(ctx context.Context, r Resource) error
	// Get answers the automation id, or ErrUnknown.
	Get(ctx context.Context, id string) (Resource, error)
	// List answers every automation, in the order they were added. One
	// whose file cannot be read is listed with the reason in its
	// status's Error and is off.
	List(ctx context.Context) ([]Resource, error)
	// Update reads the automation id, lets change alter it and keeps the
	// result, in one step no other process comes between. It keeps
	// nothing where change reports false, and answers the automation as
	// change left it. None is ErrUnknown.
	Update(ctx context.Context, id string, change func(*Resource) bool) (Resource, error)
	// Remove forgets the automation id. None is ErrUnknown.
	Remove(ctx context.Context, id string) error
}
