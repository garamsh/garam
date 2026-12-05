// Command garam-desktop is garam's desktop app: a window over the
// system's web view, a Go core that holds every socket and credential,
// and a page that calls the core's bound services (ADR-0202).
package main

import (
	"io/fs"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/frontend"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registration"
)

func main() {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	signedIn, err := account.FromEnvironment(os.Getenv, os.UserHomeDir)
	if err != nil {
		log.Fatal(err)
	}
	daemon := place.New(nil)
	var window *application.WebviewWindow
	var wails *application.App
	botNotes := &botNotifications{list: daemon.Bots, open: func(bot string) {
		window.Show()
		window.UnMinimise()
		window.Focus()
		wails.Event.Emit(openBotEvent, bot)
	}}
	wails = application.New(application.Options{
		Name: "garam",
		Services: []application.Service{
			application.NewService(app.NewPlaceService(daemon)),
			application.NewService(app.NewAccountService(signedIn)),
			application.NewService(app.NewRegistrationService(registration.New(signedIn, daemon))),
			application.NewService(app.NewDaemonService(app.ExecRunner{})),
			application.NewService(botNotes),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(dist),
		},
	})
	window = wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "garam",
		URL:   "/",
	})
	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
}
