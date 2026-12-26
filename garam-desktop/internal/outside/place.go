package outside

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// Place makes and runs the confined Bots.
type Place interface {
	// Declare writes the Bot name that does a request for the owner's
	// bot, on an API key alone, with tools as all it may call.
	Declare(ctx context.Context, name, bot string, tools []bottool.Tool) error
	// RunsUnattended says whether the Bot name runs on an API key now.
	RunsUnattended(ctx context.Context, name string) (bool, error)
	Start(ctx context.Context, name string) error
	// Remove stops and deletes the Bot name. One that is gone is
	// removed.
	Remove(ctx context.Context, name string) error
}
