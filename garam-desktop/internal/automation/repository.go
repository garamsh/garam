package automation

import "context"

// Repository keeps automations.
type Repository interface {
	// Add keeps a.
	Add(ctx context.Context, a Automation) error
	// List answers every automation, in the order they were added.
	List(ctx context.Context) ([]Automation, error)
	// Update reads the automation id, lets change alter it and keeps the
	// result, in one step no other process comes between. It keeps
	// nothing where change reports false, and answers the automation as
	// change left it. None is ErrUnknown.
	Update(ctx context.Context, id string, change func(*Automation) bool) (Automation, error)
	// Remove forgets the automation id. None is ErrUnknown.
	Remove(ctx context.Context, id string) error
}
