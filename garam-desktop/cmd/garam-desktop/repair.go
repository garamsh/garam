package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// repairWait bounds the repair, during which no bot is created.
const repairWait = time.Minute

// repair declares, once the app runs, the Bots that interrupted
// creations left out. It binds nothing to the page.
type repair struct {
	participants participant.Service
}

// ServiceStartup starts the repair beside the app, which does not wait
// for the daemon to open its window.
func (r *repair) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		ctx, cancel := context.WithTimeout(ctx, repairWait)
		defer cancel()
		if err := r.participants.Repair(ctx); err != nil {
			slog.Error("repair interrupted bot creations", "error", err)
		}
	}()
	return nil
}
