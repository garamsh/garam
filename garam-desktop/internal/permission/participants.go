package permission

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Participants is what the check asks about who takes part.
// participant.Service implements it.
type Participants interface {
	// Resolve answers the participant id names, which is a group's
	// lead.
	Resolve(ctx context.Context, id string) (participant.Participant, error)
	// Leads reports whether lead leads a group member is in.
	Leads(ctx context.Context, lead, member string) (bool, error)
}
