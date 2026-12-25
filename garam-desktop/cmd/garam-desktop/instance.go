package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// instanceID names the one app of a login session on its bus.
const instanceID = "sh.garam.desktop"

// singleInstance keeps one app to a session and gives links the command
// line of each later launch, or nil where the session has no bus. Where
// an app already runs, this launch hands its command line to it and
// ends here, before it opens the hub or asks for the keyring.
func singleInstance(links *app.Links) *application.SingleInstanceOptions {
	bus, running := instanceRunning()
	if !bus {
		return nil
	}
	options := &application.SingleInstanceOptions{
		UniqueID: instanceID,
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			links.Launched(data.Args)
		},
	}
	if running {
		// Wails ends this process once the running app has the command
		// line. It returns only where that app ended meanwhile.
		application.New(application.Options{SingleInstance: options})
		os.Exit(0)
	}
	return options
}
