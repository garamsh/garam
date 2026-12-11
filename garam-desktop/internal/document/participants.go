package document

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Participants is who may write a document. participant.Service is it.
type Participants interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}
