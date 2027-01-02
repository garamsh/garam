package main

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	remotekeyring "github.com/garamsh/garam/garam-desktop/internal/remote/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/remote/pkexec"
	remotesqlite "github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
)

// remoteGiven is what remote use is made of.
type remoteGiven struct {
	db       *sql.DB
	hub      app.Hub
	daemon   *place.Client
	signedIn *account.Client
	speech   *app.Speech
	// stopWorkers stops the workers of a bot's chat.
	stopWorkers func(ctx context.Context, bot, chat string) error
	// send raises a notification past the person's settings.
	send func(app.Notification) error
	// farChanged tells the page that what another PC said changed.
	farChanged func()
	// requested tells the page of a phone's request and brings the window
	// out where it is put away.
	requested func()
	// open opens a page in the person's browser.
	open func(url string) error
	// finish waits for the person to come back from a sign-in, and does
	// all that a sign-in to the app does.
	finish func(ctx context.Context, person string) error
}

// remoteUse is this PC's part in remote use. The zero one makes nothing.
type remoteUse struct {
	// runs is what runs for it, nil for none.
	runs beginner
	// screen is what the page is bound to for it, nil where there is
	// none.
	screen *application.Service
	// accountChanged has it look at who is signed in.
	accountChanged func()
	// left deletes what is kept for the account the person leaves.
	left func(context.Context) error
}

// changed tells it that who is signed in may have changed.
func (u remoteUse) changed() {
	if u.accountChanged != nil {
		u.accountChanged()
	}
}

// newRemoteUse makes this PC's part in remote use on a system of goos,
// none where it is not Linux: only there can the app ask for the person's
// password (internal/remote/pkexec). Until remote use is turned on, it
// asks garam only whether it offers it, as the page asks to know.
func newRemoteUse(goos string, g remoteGiven) remoteUse {
	if goos != "linux" {
		return remoteUse{}
	}
	service := app.NewRemoteDevices(g.hub, app.RemoteDevicesParts{
		Repository:  remotesqlite.New(g.db),
		Keyring:     remotekeyring.Keyring{},
		Relay:       account.Remote{Client: g.signedIn, Open: g.open, Finish: g.finish},
		Confirmer:   pkexec.New(),
		Daemon:      g.daemon,
		Speech:      g.speech,
		StopWorkers: g.stopWorkers,
		Person:      g.signedIn.Person,
		Changed:     g.farChanged,
		Requested:   g.requested,
		Locked:      screenLocked,
		Log:         slog.Default(),
	})
	return remoteUseOf(service)
}

// remoteUseOf is this PC's part in remote use over service.
func remoteUseOf(service remote.Service) remoteUse {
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
