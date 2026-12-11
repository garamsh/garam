package product

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Participants is who manages a product, owns a process and acts on
// them. participant.Service is it.
type Participants interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}
