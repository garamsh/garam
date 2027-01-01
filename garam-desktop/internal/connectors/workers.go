package connectors

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// GrantedToWorkers implements Service.
func (s *service) GrantedToWorkers(ctx context.Context, bot string) ([]Connector, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	granted := []Connector{}
	for _, c := range kept {
		bots, err := s.grants.Principals(ctx, permission.ActionToolCall, c.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		off, err := s.repository.KeptFromWorkers(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(off, bot) {
			granted = append(granted, c)
		}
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

// ConnectionsKeptFromWorkers implements Service.
func (s *service) ConnectionsKeptFromWorkers(ctx context.Context, bot string) ([]string, error) {
	return s.repository.ConnectionsKeptFromWorkers(ctx, bot)
}

// SetConnectionForWorkers implements Service.
func (s *service) SetConnectionForWorkers(ctx context.Context, connection, bot string, on bool) error {
	return s.repository.SetConnectionForWorkers(ctx, connection, bot, on)
}
