package outside

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
)

// Automations reads what an automation allows its task.
type Automations interface {
	Get(ctx context.Context, id string) (automation.Resource, error)
}
