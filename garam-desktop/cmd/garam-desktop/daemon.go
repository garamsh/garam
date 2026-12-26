package main

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// daemonFollows has the daemon follow the app to its version at each
// start. It binds nothing to the page.
type daemonFollows struct{ update *app.DaemonUpdate }

// ServiceStartup starts the step beside the app, which a sign-in in
// progress may hold back.
func (d *daemonFollows) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		if err := d.update.Run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("the daemon does not follow the app to its version", "error", err)
		}
	}()
	return nil
}
