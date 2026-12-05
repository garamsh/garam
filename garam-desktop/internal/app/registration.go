package app

import (
	"context"
	"errors"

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

// OrgsState says whether any organization may hold this PC.
type OrgsState string

// The states of an OrgsAnswer.
const (
	OrgsAllowed    OrgsState = "allowed"
	OrgsNone       OrgsState = "noOrg"
	OrgsNotAllowed OrgsState = "notAllowed"
)

// OrgsAnswer is the organizations the person may connect this PC to,
// or why there is none.
type OrgsAnswer struct {
	State OrgsState `json:"state"`
	// Orgs are set where State is allowed.
	Orgs []account.Org `json:"orgs"`
}

// Orgs lists the organizations the person may connect this PC to.
// Belonging to none, or being allowed in none, is an answer, which
// the page reads; any other failure is an error.
func (s *RegistrationService) Orgs(ctx context.Context) (OrgsAnswer, error) {
	return orgsAnswer(s.connector.Orgs(ctx))
}

func orgsAnswer(orgs []account.Org, err error) (OrgsAnswer, error) {
	answer := OrgsAnswer{State: OrgsAllowed, Orgs: orgs}
	switch {
	case errors.Is(err, account.ErrNoOrg):
		answer.State = OrgsNone
	case errors.Is(err, account.ErrNotAllowed):
		answer.State = OrgsNotAllowed
	case err != nil:
		return OrgsAnswer{}, err
	}
	return answer, nil
}

// DefaultName is the name this PC's place takes unless the person
// writes another.
func (s *RegistrationService) DefaultName() (string, error) {
	return s.connector.DefaultName()
}

// Connect creates this PC's place in org and hands its token to the
// daemon. An empty name takes the PC's host name.
func (s *RegistrationService) Connect(ctx context.Context, org, name string) (registration.Connection, error) {
	return s.connector.Connect(ctx, org, name)
}

// Connected says whether the daemon knows this PC to be connected.
// False does not say it never was.
func (s *RegistrationService) Connected(ctx context.Context) (bool, error) {
	return s.connector.Connected(ctx)
}

// Progress reads how far the registration id has come.
func (s *RegistrationService) Progress(ctx context.Context, id string) (place.Registration, error) {
	return s.connector.Progress(ctx, id)
}
