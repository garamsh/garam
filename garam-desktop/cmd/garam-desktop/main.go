// Command garam-desktop is garam's desktop app: a window over the
// system's web view, a Go core that holds every socket and credential,
// and a page that calls the core's bound services (ADR-0202).
package main

import (
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/frontend"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func main() {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	wails := application.New(application.Options{
		Name: "garam",
		Services: []application.Service{
			application.NewService(app.NewPlaceService(place.New(nil))),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(dist),
		},
	})
	wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "garam",
		URL:   "/",
	})
	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
}
