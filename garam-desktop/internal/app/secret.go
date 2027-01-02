package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
)

// SecretService is the owner's secrets. A value goes in with Add or
// Change and never comes back out.
type SecretService struct {
	keyringAsker
	secrets   secret.Service
	addresses siteaddress.Service
}

// NewSecretService returns the service over kept, whose sites' addresses
// are addresses.
func NewSecretService(kept secret.Service, addresses siteaddress.Service) *SecretService {
	return &SecretService{secrets: kept, addresses: addresses}
}

// SecretState says what a step on a secret came to.
type SecretState string

// The states of a SecretAnswer.
const (
	// SecretDone is a step that was taken.
	SecretDone SecretState = "done"
	// SecretNoKeyring is a computer where no Secret Service keyring
	// answers.
	SecretNoKeyring SecretState = "noKeyring"
	// SecretKeyringLocked is a keyring that stayed locked.
	SecretKeyringLocked SecretState = "keyringLocked"
	// SecretKeyringRefused is a keyring that refused to keep or delete
	// a value.
	SecretKeyringRefused SecretState = "keyringRefused"
	// SecretGatewayRefused is a step the keyring took and mvmd's egress
	// gateway did not: the hub tries the gateway again at its next
	// start.
	SecretGatewayRefused SecretState = "gatewayRefused"
)

// SecretAnswer is what a step on a secret came to, where the owner acts
// on why it was not taken.
type SecretAnswer struct {
	State SecretState `json:"state"`
	// Secret is set where Add or Change is done, or done in the keyring
	// alone (SecretGatewayRefused).
	Secret *secret.Secret `json:"secret,omitempty"`
	// Detail is the core's error, where State is not done. It holds no
	// value.
	Detail string `json:"detail"`
}

// Add keeps a secret, its value in the keyring.
func (s *SecretService) Add(ctx context.Context, n secret.NewSecret) (SecretAnswer, error) {
	_ = s.askKeyring(ctx)
	added, err := s.secrets.Add(ctx, n)
	if err != nil {
		return secretAnswer(added, err)
	}
	return SecretAnswer{State: SecretDone, Secret: &added}, nil
}

// Secrets lists the secrets with their sites and the bots given each,
// and no value.
func (s *SecretService) Secrets(ctx context.Context) ([]secret.Secret, error) {
	return s.secrets.List(ctx)
}

// Change renames a secret and sets its sites, and its value where one
// is given.
func (s *SecretService) Change(ctx context.Context, id string, c secret.Change) (SecretAnswer, error) {
	_ = s.askKeyring(ctx)
	changed, err := s.secrets.Change(ctx, id, c)
	if err != nil {
		return secretAnswer(changed, err)
	}
	return SecretAnswer{State: SecretDone, Secret: &changed}, nil
}

// Remove forgets a secret, its value and every grant of it.
func (s *SecretService) Remove(ctx context.Context, id string) (SecretAnswer, error) {
	_ = s.askKeyring(ctx)
	if err := s.secrets.Remove(ctx, id); err != nil {
		return secretAnswer(secret.Secret{}, err)
	}
	return SecretAnswer{State: SecretDone}, nil
}

// Give gives a bot a secret, which it holds a stand-in of and never the
// value (ADR-0324).
func (s *SecretService) Give(ctx context.Context, id, bot string) error {
	_ = s.askKeyring(ctx)
	return s.secrets.GiveWhole(ctx, id, bot)
}

// TakeBack takes a secret back from a bot. It needs no keyring, so it
// asks for none to be unlocked.
func (s *SecretService) TakeBack(ctx context.Context, id, bot string) error {
	return s.secrets.TakeBack(ctx, id, bot)
}

// SetForWorkers sets the switch "Give to workers too" of a secret for a
// bot given it (ADR-0505 decision 15). It needs no keyring.
func (s *SecretService) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	return s.secrets.SetForWorkers(ctx, id, bot, on)
}

// secretAnswer reads a keyring's failure, which the owner acts on, and
// the gateway's, after which the hub holds kept where it is set, as an
// answer; any other failure is an error.
func secretAnswer(kept secret.Secret, err error) (SecretAnswer, error) {
	answer := SecretAnswer{Detail: err.Error()}
	switch {
	case errors.Is(err, secret.ErrGateway):
		answer.State = SecretGatewayRefused
		if kept.ID != "" {
			answer.Secret = &kept
		}
	case errors.Is(err, secret.ErrNoKeyring):
		answer.State = SecretNoKeyring
	case errors.Is(err, secret.ErrKeyringLocked):
		answer.State = SecretKeyringLocked
	case errors.Is(err, secret.ErrKeyring):
		answer.State = SecretKeyringRefused
	default:
		return SecretAnswer{}, err
	}
	return answer, nil
}
