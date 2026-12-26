package main

import (
	"context"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// online keeps the signed-in person online in their organizations while
// the app runs. It binds nothing to the page.
type online struct{ garam *account.Client }

// ServiceStartup starts the reports, which ctx ends with the app.
func (o *online) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.KeepOnline(ctx, o.garam, place.ClockSleep, func(err error) { log.Printf("report being here: %v", err) })
	return nil
}
