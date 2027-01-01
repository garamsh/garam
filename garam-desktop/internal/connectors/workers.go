package connectors

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// GrantedToWorkers implements Service.
func (s *service) GrantedToWorkers(ctx context.Context, bot string) ([]Connector, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	granted := []Connector{}
	for _, c := range kept {
		// The switch is read before the grant: one taken back in between
		// takes the switch with it, and read last it would say on.
		off, err := s.repository.KeptFromWorkers(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		bots, err := s.grants.Principals(ctx, permission.ActionToolCall, c.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		if slices.Contains(off, bot) {
			continue
		}
		// What the bot's calls are refused, its workers are not given.
		answer, err := s.grants.Check(ctx, bot, permission.ActionToolCall, c.ID, permission.About{})
		if err != nil {
			return nil, err
		}
		if answer == permission.AnswerDeny {
			continue
		}
		granted = append(granted, c)
	}
	return granted, nil
}

// SetForWorkers implements Service.
func (s *service) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	c, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	bots, err := s.grants.Principals(ctx, permission.ActionToolCall, c.ID)
	if err != nil {
		return err
	}
	if !slices.Contains(bots, bot) {
		return permission.ErrNotGiven
	}
	return s.repository.SetForWorkers(ctx, c.ID, bot, on)
}

// Organizations answers what the organization a bot is registered with
// has.
type Organizations interface {
	// Registered reports whether bot is registered with an organization.
	Registered(ctx context.Context, bot string) (bool, error)
	// ConnectionNames are the names of the connections of the
	// organization bot is registered with, an error where they cannot be
	// read now.
	ConnectionNames(ctx context.Context, bot string) ([]string, error)
}

// WithOrganizations has s, which NewService returned, tell a bot's
// organization by o. Without it s knows no bot's connections.
func WithOrganizations(s Service, o Organizations) Service {
	if of, ok := s.(*service); ok {
		of.organizations = o
	}
	return s
}

var (
	// ErrNoOrganization is a connection's switch read or set for a bot
	// the hub knows no organization of.
	ErrNoOrganization = errorx.New(errorx.KindNotFound, "the bot is registered with no organization")
	// ErrNoConnection is a switch set for a name no connection of the
	// bot's organization bears.
	ErrNoConnection = errorx.New(errorx.KindNotFound, "the bot's organization has no connection of that name")
)

// ofOrganization is nil where bot is registered with an organization.
func (s *service) ofOrganization(ctx context.Context, bot string) error {
	if s.organizations == nil {
		return ErrNoOrganization
	}
	registered, err := s.organizations.Registered(ctx, bot)
	if err != nil {
		return err
	}
	if !registered {
		return ErrNoOrganization
	}
	return nil
}

// ConnectionsKeptFromWorkers implements Service. It answers no empty
// list for a bot it does not know, which would read as every switch on.
func (s *service) ConnectionsKeptFromWorkers(ctx context.Context, bot string) ([]string, error) {
	if err := s.ofOrganization(ctx, bot); err != nil {
		return nil, err
	}
	return s.repository.ConnectionsKeptFromWorkers(ctx, bot)
}

// SetConnectionForWorkers implements Service.
func (s *service) SetConnectionForWorkers(ctx context.Context, connection, bot string, on bool) error {
	if err := s.ofOrganization(ctx, bot); err != nil {
		return err
	}
	names, err := s.organizations.ConnectionNames(ctx, bot)
	if err != nil {
		return errorx.Wrap(err, "the organization's connections cannot be read now", errorx.KindUnavailable)
	}
	if !slices.Contains(names, connection) {
		return ErrNoConnection
	}
	return s.repository.SetConnectionForWorkers(ctx, connection, bot, on)
}
