package botaccess

import "context"

// Principals says who the participants are to the table.
type Principals interface {
	// Registered answers the organization bot is registered with as a
	// principal of its own, and whether it is registered.
	Registered(ctx context.Context, bot string) (organization string, ok bool, err error)
	// Showing answers the organizations a bot is shown to.
	Showing(ctx context.Context, bot string) ([]string, error)
}
