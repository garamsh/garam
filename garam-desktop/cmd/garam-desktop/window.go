package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// keepWindow has the app's window close as the system's apps do. On
// macOS the red button puts it away and the app runs on: the Dock brings
// it back, and Cmd+Q quits. Elsewhere closing it ends the app, once the
// page has written what it holds.
func keepWindow(goos string, wails *application.App, window *application.WebviewWindow, links *app.Links, closing *app.ClosingService) {
	if goos != "darwin" {
		window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			if closing.Hold() {
				e.Cancel()
			}
		})
		return
	}
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		window.Hide()
	})
	wails.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		window.Show()
		window.Focus()
	})
	// macOS tells the running app an address rather than starting it
	// with one.
	wails.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		links.Launched([]string{"garam-desktop", e.Context().URL()})
	})
	wails.Menu.SetApplicationMenu(macMenu(wails))
}

// macMenu is the menu bar's. The Edit menu is what gives a page Cmd+C
// and its like.
func macMenu(wails *application.App) *application.Menu {
	menu := wails.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.ViewMenu)
	window := menu.AddSubmenu("Window")
	window.AddRole(application.Minimise)
	window.AddRole(application.Zoom)
	window.AddRole(application.CloseWindow)
	window.AddSeparator()
	window.AddRole(application.Front)
	return menu
}

// closingOptions are how the system's quit is answered. On macOS a quit
// held up is answered as refused, which stops a logout, so one with
// nothing unwritten is let through (the window's close there puts it
// away and asks nothing).
func closingOptions(goos string) []app.ClosingOption {
	if goos != "darwin" {
		return nil
	}
	return []app.ClosingOption{app.WithCleanQuit()}
}

// mayQuit says whether a quit goes on. One the page holds up shows the
// window, which may be put away on macOS, for the page asks in it.
func mayQuit(hold func() bool, show func()) bool {
	if !hold() {
		return true
	}
	show()
	return false
}

// bringOut shows the window where it is put away, so that a phone's request
// is seen. One that is on the screen is left as it is: what the person is
// typing into keeps the keyboard.
func bringOut(window *application.WebviewWindow) {
	if window == nil {
		return
	}
	if !window.IsVisible() {
		window.Show()
	}
	if window.IsMinimised() {
		window.UnMinimise()
	}
}
