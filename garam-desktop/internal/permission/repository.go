package permission

import "context"

// Repository keeps grants and settings.
type Repository interface {
	// AddGrant keeps g. A grant already kept is no error.
	AddGrant(ctx context.Context, g Grant) error
	// Granted reports whether g is kept.
	Granted(ctx context.Context, g Grant) (bool, error)
	// Settings answers the settings, the defaults until changed.
	Settings(ctx context.Context) (Settings, error)
	// SetSettings keeps s.
	SetSettings(ctx context.Context, s Settings) error
}
