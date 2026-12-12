package botaccess

import "context"

// Principals says who the participants are to the table.
type Principals interface {
	// Standing answers the organization bot is registered with, and
	// whether the registration is active, ended or there is none. An
	// error is not an answer: the table refuses on it.
	Standing(ctx context.Context, bot string) (organization string, standing Standing, err error)
	// Showing answers the organizations a bot is shown to.
	Showing(ctx context.Context, bot string) ([]string, error)
}
