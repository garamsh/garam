//go:build garam_remote

package main

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	remotekeyring "github.com/garamsh/garam/garam-desktop/internal/remote/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/remote/pkexec"
	remotesqlite "github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
)

// remoteMarker is in every build that has remote use, and in no release:
// `make package-build` looks for it in what it built.
const remoteMarker = "garam-remote-switched-on"

// newRemoteUse makes this PC's part in remote use. It asks garam nothing
// until the person turns remote use on.
func newRemoteUse(g remoteGiven) remoteUse {
	slog.Info("remote use is built into this app", "switch", remoteMarker)
	service := app.NewRemoteDevices(g.hub, app.RemoteDevicesParts{
		Repository: remotesqlite.New(g.db),
		Keyring:    remotekeyring.Keyring{},
		Relay:      account.Remote{Client: g.signedIn, Open: g.open, Finish: g.finish},
		Confirmer:  pkexec.New(),
		Daemon:     g.daemon,
		Send:       g.send,
		Speech:     g.speech,
		Person:     g.signedIn.Person,
		Changed:    g.farChanged,
		Log:        slog.Default(),
	})
	screen := app.Bound(app.NewRemoteScreenService(service))
	return remoteUse{
		screen:         &screen,
		runs:           &remoteRuns{service: service},
		accountChanged: service.AccountChanged,
		left:           service.Discard,
	}
}

// remoteRuns keeps the service running while the app does. It binds
// nothing to the page.
type remoteRuns struct {
	service remote.Service
	// ended is closed once the service ended.
	ended chan struct{}
}

// ServiceStartup runs the service, which ctx ends with the app.
func (r *remoteRuns) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	r.ended = make(chan struct{})
	go func() {
		defer close(r.ended)
		r.service.Run(ctx)
	}()
	return nil
}

// ServiceShutdown waits for the service, which writes to the database
// until it ends.
func (r *remoteRuns) ServiceShutdown() error {
	<-r.ended
	return nil
}
