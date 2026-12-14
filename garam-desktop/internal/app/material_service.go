package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/material"
)

// MaterialService answers the organization of each mail the bots
// handled, which the page tags a row with (ADR-0270). The Documents
// screen, which tagged documents too, is gone (ADR-0300).
type MaterialService struct {
	material material.Service
}

// NewMaterialService returns the service over the organization of what
// the bots handled.
func NewMaterialService(material material.Service) *MaterialService {
	return &MaterialService{material: material}
}

// MailOrganizations answers the organization of each mail a bot
// handled, one tag for each pair. A mail no bot handled has none.
func (s *MaterialService) MailOrganizations(ctx context.Context) ([]material.Tag, error) {
	return s.material.Tagged(ctx, material.KindMail)
}
