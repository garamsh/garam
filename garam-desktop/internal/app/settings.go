package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// SettingsService is the hub's settings: whether bots may message each
// other and the limits on mail and wake chains.
type SettingsService struct {
	permissions permission.Service
}

// NewSettingsService returns the service over permissions.
func NewSettingsService(permissions permission.Service) *SettingsService {
	return &SettingsService{permissions: permissions}
}

// Settings answers the settings.
func (s *SettingsService) Settings(ctx context.Context) (permission.Settings, error) {
	return s.permissions.Settings(ctx)
}

// SetSettings keeps the settings.
func (s *SettingsService) SetSettings(ctx context.Context, settings permission.Settings) error {
	return s.permissions.SetSettings(ctx, settings)
}
