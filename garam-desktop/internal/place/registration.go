package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
)

// ErrNoRegistration is a registration the daemon does not hold: it was
// removed, or the daemon restarted and dropped it (REG-6).
var ErrNoRegistration = errors.New("the daemon holds no such registration")

// RegistrationState is how far a registration has come (REG-1).
type RegistrationState string

// The states of a registration, and unknown for one a later daemon
// adds (VER-5).
const (
	RegistrationPending    RegistrationState = v1alpha1.RegistrationPending
	RegistrationClaimed    RegistrationState = v1alpha1.RegistrationClaimed
	RegistrationRegistered RegistrationState = v1alpha1.RegistrationRegistered
	RegistrationFailed     RegistrationState = v1alpha1.RegistrationFailed
	RegistrationExpired    RegistrationState = v1alpha1.RegistrationExpired
	RegistrationUnknown    RegistrationState = unknown
)

// Registration is a token's handover as the daemon holds it. It never
// carries the token.
type Registration struct {
	ID    string            `json:"id"`
	State RegistrationState `json:"state"`
	// Message is what the connector reported, for a person to read.
	Message string `json:"message"`
}

// Register hands token to the daemon for the controller's connector to
// claim (REG-1). The token is sent once, whatever the answer, and
// neither kept nor named in an error (CLI-7).
func (c *Client) Register(ctx context.Context, controller, token string) (Registration, error) {
	if err := c.Check(ctx); err != nil {
		return Registration{}, err
	}
	body, err := json.Marshal(v1alpha1.NewRegistration{Controller: controller, Token: token})
	if err != nil {
		return Registration{}, errors.New("encode the registration")
	}
	path := v1alpha1.Prefix + "/registrations"
	a, err := sendBody(ctx, http.MethodPost, path, nil, nil, body)
	if err != nil {
		return Registration{}, err
	}
	if a.status != http.StatusCreated {
		return Registration{}, a.failure(http.MethodPost, path)
	}
	return registrationOf(a)
}

// Registration reads the registration id.
func (c *Client) Registration(ctx context.Context, id string) (Registration, error) {
	if err := c.Check(ctx); err != nil {
		return Registration{}, err
	}
	path := v1alpha1.Prefix + "/registrations/" + url.PathEscape(id)
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return Registration{}, err
	}
	switch a.status {
	case http.StatusOK:
		return registrationOf(a)
	case http.StatusNotFound:
		return Registration{}, ErrNoRegistration
	}
	return Registration{}, a.failure(http.MethodGet, path)
}

// Registered says whether the daemon holds a registration for
// controller that reached Registered. The daemon keeps registrations in
// memory, so false does not say the PC was never connected (REG-6).
func (c *Client) Registered(ctx context.Context, controller string) (bool, error) {
	if err := c.Check(ctx); err != nil {
		return false, err
	}
	path := v1alpha1.Prefix + "/registrations"
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return false, err
	}
	if a.status != http.StatusOK {
		return false, a.failure(http.MethodGet, path)
	}
	var held v1alpha1.List[v1alpha1.Registration]
	if err := json.Unmarshal(a.body, &held); err != nil {
		return false, fmt.Errorf("read the registrations: %w", err)
	}
	for _, r := range held.Items {
		if r.Controller == controller && r.State == v1alpha1.RegistrationRegistered {
			return true, nil
		}
	}
	return false, nil
}

func registrationOf(a answer) (Registration, error) {
	var r v1alpha1.Registration
	if err := json.Unmarshal(a.body, &r); err != nil {
		return Registration{}, fmt.Errorf("read the registration: %w", err)
	}
	state := RegistrationState(r.State)
	switch state {
	case RegistrationPending, RegistrationClaimed, RegistrationRegistered, RegistrationFailed, RegistrationExpired:
	default:
		state = RegistrationUnknown
	}
	return Registration{ID: r.ID, State: state, Message: r.Message}, nil
}
