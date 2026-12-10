package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// ConnectorService is the owner's personal connectors. A token goes in
// with Add and never comes back out.
type ConnectorService struct {
	connectors connectors.Service
}

// NewConnectorService returns the service over kept.
func NewConnectorService(kept connectors.Service) *ConnectorService {
	return &ConnectorService{connectors: kept}
}

// Add keeps a connector, its token in the keyring.
func (s *ConnectorService) Add(ctx context.Context, c connectors.NewConnector) (connectors.Connector, error) {
	return s.connectors.Add(ctx, c)
}

// Connectors lists the connectors with the bots given each.
func (s *ConnectorService) Connectors(ctx context.Context) ([]connectors.Connector, error) {
	return s.connectors.List(ctx)
}

// Remove forgets a connector, its token and every grant of it.
func (s *ConnectorService) Remove(ctx context.Context, id string) error {
	return s.connectors.Remove(ctx, id)
}

// Give gives a bot a connector.
func (s *ConnectorService) Give(ctx context.Context, id, bot string) error {
	return s.connectors.Give(ctx, id, bot)
}

// TakeBack takes a connector back from a bot.
func (s *ConnectorService) TakeBack(ctx context.Context, id, bot string) error {
	return s.connectors.TakeBack(ctx, id, bot)
}
