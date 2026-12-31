package outside

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
)

// Owners says what the owner's bot can have done for it now.
type Owners interface {
	// Registered says whether bot is in an organization, in whatever
	// state.
	Registered(ctx context.Context, bot string) (bool, error)
	// Unisolated says whether bot runs with no sandbox.
	Unisolated(ctx context.Context, bot string) (bool, error)
	// Unable answers why bot can have nothing done confined, empty where
	// it can, or errand.ErrGone.
	Unable(ctx context.Context, bot string) (errand.Reason, error)
	// RunsUnattended says whether bot's engine runs on an API key now.
	RunsUnattended(ctx context.Context, bot string) (bool, error)
	// GivenKey says whether the owner gave bot a model key it can come
	// to run on: one its engine takes that allows a model, where bot is
	// not declared to run on a subscription.
	GivenKey(ctx context.Context, bot string) (bool, error)
}
