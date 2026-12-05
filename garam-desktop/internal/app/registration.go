package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registration"
)

// RegistrationService connects this PC to garam. It answers the page
// no token.
type RegistrationService struct {
	connector *registration.Connector
}

// NewRegistrationService returns the service over connector.
func NewRegistrationService(connector *registration.Connector) *RegistrationService {
	return &RegistrationService{connector: connector}
}

// Orgs lists the organizations the person may connect this PC to.
func (s *RegistrationService) Orgs(ctx context.Context) ([]account.Org, error) {
	return s.connector.Orgs(ctx)
}

// Connect creates this PC's place in org and hands its token to the
// daemon. An empty name takes the PC's host name.
func (s *RegistrationService) Connect(ctx context.Context, org, name string) (registration.Connection, error) {
	return s.connector.Connect(ctx, org, name)
}

// Progress reads how far the registration id has come.
func (s *RegistrationService) Progress(ctx context.Context, id string) (place.Registration, error) {
	return s.connector.Progress(ctx, id)
}
