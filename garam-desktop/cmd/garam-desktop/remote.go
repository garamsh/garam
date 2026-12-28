package main

import (
	"context"
	"database/sql"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// remoteGiven is what a build that has remote use makes it of.
type remoteGiven struct {
	db       *sql.DB
	hub      app.Hub
	daemon   *place.Client
	signedIn *account.Client
	speech   *app.Speech
	// send raises a notification past the person's settings.
	send func(app.Notification) error
	// farChanged tells the page that what another PC said changed.
	farChanged func()
	// open opens a page in the person's browser.
	open func(url string) error
	// finish waits for the person to come back from a sign-in, and does
	// all that a sign-in to the app does.
	finish func(ctx context.Context, person string) error
}

// remoteUse is this build's part in remote use. A build without the
// switch (remote_off.go) has the zero one, which makes nothing.
type remoteUse struct {
	// runs is what runs for it, nil for none.
	runs beginner
	// screen is what the page is bound to for it, nil where it is not
	// built.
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
