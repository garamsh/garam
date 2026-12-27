package siteaddress

import "context"

// Repository keeps the names.
type Repository interface {
	// Get answers the name host, with nothing known of it where it is not
	// kept.
	Get(ctx context.Context, host string) (Name, error)
	// List answers every name kept, in the order of their hosts.
	List(ctx context.Context) ([]Name, error)
	// Keep keeps names in place of what was kept of their hosts, and
	// forgets one that nothing is known of.
	Keep(ctx context.Context, names ...Name) error
	// Begun says whether Begin was called.
	Begun(ctx context.Context) (bool, error)
	// Begin is Keep of the names there were at the first start.
	Begin(ctx context.Context, names ...Name) error
}
