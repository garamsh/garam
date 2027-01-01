package permission

import "context"

// Repository keeps grants and settings.
type Repository interface {
	// AddGrant keeps g. A grant already kept is no error.
	AddGrant(ctx context.Context, g Grant) error
	// Granted reports whether g is kept.
	Granted(ctx context.Context, g Grant) (bool, error)
	// RemoveGrant forgets g. A grant not kept is no error.
	RemoveGrant(ctx context.Context, g Grant) error
	// RemoveGrantsOn forgets every grant of action on resource.
	RemoveGrantsOn(ctx context.Context, action Action, resource string) error
	// Principals answers who holds a grant of action on resource, in
	// identifier order.
	Principals(ctx context.Context, action Action, resource string) ([]string, error)
	// SetAsks sets whether g's holder asks first. It answers
	// ErrNotGiven where g is not kept.
	SetAsks(ctx context.Context, g Grant, asks bool) error
	// Asking answers who holds a grant of action on resource and asks
	// first, in identifier order.
	Asking(ctx context.Context, action Action, resource string) ([]string, error)
	// Settings answers the settings, the defaults until changed.
	Settings(ctx context.Context) (Settings, error)
	// SetSettings keeps s.
	SetSettings(ctx context.Context, s Settings) error
}
