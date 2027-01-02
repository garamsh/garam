package app

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// activeRegistrations is registeredbot.Service as far as this reads it.
type activeRegistrations interface {
	Active(ctx context.Context, bot string) (registeredbot.Registration, bool, error)
}

// workerConnectionReader is garam as this reads it. account's
// RegisteredBots is it, and a PC signed out is not.
type workerConnectionReader interface {
	Identity(ctx context.Context) (string, error)
	Get(ctx context.Context, org, slug string) (registeredbot.Remote, error)
	WorkerConnections(ctx context.Context, org string) ([]account.WorkerConnection, error)
}

// WorkerConnection is a connection of a bot's organization that the
// bot's workers can be given.
type WorkerConnection struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
}

// WorkerConnectionService reads the connections whose switch "Give to
// workers too" a bot's owner sets (ADR-0505 decision 15). It changes
// nothing.
type WorkerConnectionService struct {
	registrations activeRegistrations
	platform      registeredbot.Platform
}

// NewWorkerConnectionService returns the service over the PC's
// registrations and garam.
func NewWorkerConnectionService(
	registrations activeRegistrations, platform registeredbot.Platform,
) *WorkerConnectionService {
	return &WorkerConnectionService{registrations: registrations, platform: platform}
}

// Allowed lists the connections the bot's organization allows it now,
// for the person who owns the bot. It is empty for a bot with no active
// registration and for anyone else, and an error where that cannot be
// told or the list cannot be read.
func (s *WorkerConnectionService) Allowed(ctx context.Context, bot string) ([]WorkerConnection, error) {
	r, ok, err := s.registrations.Active(ctx, bot)
	if err != nil || !ok {
		return nil, err
	}
	garam, ok := s.platform.(workerConnectionReader)
	if !ok {
		return nil, errorx.New(errorx.KindUnauthenticated, "nobody is signed in")
	}
	self, err := garam.Identity(ctx)
	if err != nil {
		return nil, err
	}
	registered, err := garam.Get(ctx, r.Organization, r.Slug)
	if err != nil {
		return nil, err
	}
	if self == "" || registered.Owner != self {
		return nil, nil
	}
	all, err := garam.WorkerConnections(ctx, r.Organization)
	if err != nil {
		return nil, err
	}
	name := grn.New(r.Organization, "bot", r.Slug).String()
	var out []WorkerConnection
	for _, c := range all {
		if c.AllBots || slices.Contains(c.Bots, name) {
			out = append(out, WorkerConnection{Name: c.Name, Provider: c.Provider})
		}
	}
	return out, nil
}
