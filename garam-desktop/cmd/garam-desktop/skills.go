package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// skillList reads garam's list of public skills while the app runs. It
// binds nothing to the page.
type skillList struct{ list app.SkillList }

// ServiceStartup reads the list now and then every hour, until ctx ends
// with the app.
func (s *skillList) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.KeepSkillList(ctx, s.list, place.ClockSleep)
	return nil
}
