package presence

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Daemon reads the bots this PC runs. place.Client is it.
type Daemon interface {
	Bots(ctx context.Context) ([]place.Bot, error)
}
