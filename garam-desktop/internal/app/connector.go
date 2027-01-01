package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// ConnectorService is the owner's personal connectors. A token goes in
// with Add and never comes back out.
type ConnectorService struct {
	keyringAsker
	connectors connectors.Service
}

// NewConnectorService returns the service over kept.
func NewConnectorService(kept connectors.Service) *ConnectorService {
	return &ConnectorService{connectors: kept}
}

// ConnectorState says what a step on a connector came to.
type ConnectorState string

// The states of a ConnectorAnswer.
const (
	// ConnectorDone is a step that was taken.
	ConnectorDone ConnectorState = "done"
	// ConnectorNoKeyring is a computer where no Secret Service keyring
	// answers.
	ConnectorNoKeyring ConnectorState = "noKeyring"
	// ConnectorKeyringLocked is a keyring that stayed locked.
	ConnectorKeyringLocked ConnectorState = "keyringLocked"
	// ConnectorKeyringRefused is a keyring that refused to keep, read
	// or delete a token.
	ConnectorKeyringRefused ConnectorState = "keyringRefused"
	// ConnectorSignInAgain is a connector whose server refused its
	// token, or whose token the keyring no longer holds.
	ConnectorSignInAgain ConnectorState = "signInAgain"
	// ConnectorNoAnswer is a server that did not answer the listing as
	// an MCP server.
	ConnectorNoAnswer ConnectorState = "noAnswer"
	// ConnectorRejected is a service that answered a sign-in's start
	// with an error.
	ConnectorRejected ConnectorState = "rejected"
)

// ConnectorAnswer is what a step on a connector came to, where the
// owner acts on why it was not taken.
type ConnectorAnswer struct {
	State ConnectorState `json:"state"`
	// Connector is set where Add is done.
	Connector *connectors.Connector `json:"connector,omitempty"`
	// Tools is set where Tools is done.
	Tools []connectors.Tool `json:"tools,omitempty"`
	// SignIn is set where StartSignIn is done.
	SignIn *connectors.SignIn `json:"signIn,omitempty"`
	// Detail is the core's error, where State is not done. It holds no
	// token.
	Detail string `json:"detail"`
}

// Add keeps a connector, its token in the keyring.
func (s *ConnectorService) Add(ctx context.Context, c connectors.NewConnector) (ConnectorAnswer, error) {
	_ = s.askKeyring(ctx)
	added, err := s.connectors.Add(ctx, c)
	if err != nil {
		return keyringAnswer(err)
	}
	return ConnectorAnswer{State: ConnectorDone, Connector: &added}, nil
}

// Connectors lists the connectors with the bots given each.
func (s *ConnectorService) Connectors(ctx context.Context) ([]connectors.Connector, error) {
	return s.connectors.List(ctx)
}

// Tools lists the tools of a connector's server, which says whether it
// answers. Any failure but a connector the hub does not hold is an
// answer.
func (s *ConnectorService) Tools(ctx context.Context, id string) (ConnectorAnswer, error) {
	tools, err := s.connectors.Tools(ctx, id)
	switch {
	case err == nil:
		return ConnectorAnswer{State: ConnectorDone, Tools: tools}, nil
	case errors.Is(err, connectors.ErrNotFound):
		return ConnectorAnswer{}, err
	case errors.Is(err, connectors.ErrSignInAgain):
		return ConnectorAnswer{State: ConnectorSignInAgain, Detail: err.Error()}, nil
	}
	if answer, err := keyringAnswer(err); err == nil {
		return answer, nil
	}
	return ConnectorAnswer{State: ConnectorNoAnswer, Detail: err.Error()}, nil
}

// Remove forgets a connector, its token and every grant of it.
func (s *ConnectorService) Remove(ctx context.Context, id string) (ConnectorAnswer, error) {
	_ = s.askKeyring(ctx)
	if err := s.connectors.Remove(ctx, id); err != nil {
		return keyringAnswer(err)
	}
	return ConnectorAnswer{State: ConnectorDone}, nil
}

// StartSignIn starts signing the owner in to the provider of that key,
// such as github, and answers the code to enter and where. The page
// opens that address in the system's browser.
func (s *ConnectorService) StartSignIn(ctx context.Context, provider string) (ConnectorAnswer, error) {
	_ = s.askKeyring(ctx)
	started, err := s.connectors.StartSignIn(ctx, provider)
	if errors.Is(err, connectors.ErrSignInFailed) {
		// The page says this in words of its own, so the cause is here
		// alone. The authorizer's errors hold no token or code.
		slog.WarnContext(ctx, "a connector's sign-in could not start", "provider", provider, "error", err)
		if errors.Is(err, connectors.ErrSignInRejected) {
			return ConnectorAnswer{State: ConnectorRejected}, nil
		}
	}
	if err != nil {
		return keyringAnswer(err)
	}
	return ConnectorAnswer{State: ConnectorDone, SignIn: &started}, nil
}

// SignInProgress answers how far a sign-in has come.
func (s *ConnectorService) SignInProgress(ctx context.Context, id string) (connectors.SignInProgress, error) {
	return s.connectors.SignInProgress(ctx, id)
}

// CancelSignIn stops waiting for a sign-in.
func (s *ConnectorService) CancelSignIn(ctx context.Context, id string) error {
	return s.connectors.CancelSignIn(ctx, id)
}

// Give gives a bot a connector.
func (s *ConnectorService) Give(ctx context.Context, id, bot string) error {
	return s.connectors.Give(ctx, id, bot)
}

// TakeBack takes a connector back from a bot.
func (s *ConnectorService) TakeBack(ctx context.Context, id, bot string) error {
	return s.connectors.TakeBack(ctx, id, bot)
}

// SetForWorkers sets the switch "Give to workers too" of a connector for
// a bot given it (ADR-0505 decision 15).
func (s *ConnectorService) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	return s.connectors.SetForWorkers(ctx, id, bot, on)
}

// ConnectionsKeptFromWorkers lists the connections of a bot's
// organization whose switch is off.
func (s *ConnectorService) ConnectionsKeptFromWorkers(ctx context.Context, bot string) ([]string, error) {
	return s.connectors.ConnectionsKeptFromWorkers(ctx, bot)
}

// SetConnectionForWorkers sets that switch for one connection.
func (s *ConnectorService) SetConnectionForWorkers(ctx context.Context, connection, bot string, on bool) error {
	return s.connectors.SetConnectionForWorkers(ctx, connection, bot, on)
}

// SetAsks sets whether a bot given a connector asks before a call of it
// that is no certain read.
func (s *ConnectorService) SetAsks(ctx context.Context, id, bot string, asks bool) error {
	return s.connectors.SetAsks(ctx, id, bot, asks)
}

// keyringAnswer reads a keyring's failure, which the owner acts on, as
// an answer; any other failure is an error.
func keyringAnswer(err error) (ConnectorAnswer, error) {
	answer := ConnectorAnswer{Detail: err.Error()}
	switch {
	case errors.Is(err, connectors.ErrNoKeyring):
		answer.State = ConnectorNoKeyring
	case errors.Is(err, connectors.ErrKeyringLocked):
		answer.State = ConnectorKeyringLocked
	case errors.Is(err, connectors.ErrKeyring):
		answer.State = ConnectorKeyringRefused
	default:
		return ConnectorAnswer{}, err
	}
	return answer, nil
}
