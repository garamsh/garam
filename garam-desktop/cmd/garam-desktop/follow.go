package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/handover"
	"github.com/garamsh/garam/garam-desktop/internal/launched"
)

const (
	// partsWait is how long the parts of the app may take to end before
	// another app follows. An errand's bot has five seconds to stop.
	partsWait = 8 * time.Second
	// viewWait is how long the window waits for the view of the app
	// before, which gives it at once.
	viewWait = 5 * time.Second
	// quitLimit is how long the app may take to end once another shows
	// itself, which begins nothing until it did.
	quitLimit = 3 * time.Second
)

// follows is the run of an app that may take another's place. The
// version is ready only once the app before let go of the place: until
// then that one may still end it, and the data has to go back.
type follows struct {
	*launched.Run
	before *handover.Before
}

// Shown says that the page is on the screen. It answers at once.
func (f follows) Shown() {
	if f.before == nil {
		f.Run.Shown()
		return
	}
	go func() {
		if err := f.before.Shown(); err != nil {
			slog.Info("the app before is gone already", "error", err)
		}
		<-f.before.Gone()
		f.Run.Shown()
	}()
}

// begins is closed as the app may do what it does by itself: once its
// version is ready, and the app before is gone.
func (f follows) begins() <-chan struct{} {
	if f.before == nil {
		return f.Ready()
	}
	begins := make(chan struct{})
	go func() {
		defer close(begins)
		<-f.before.Gone()
		<-f.Ready()
	}()
	return begins
}

// handed is what the app before gave, nil where there was none.
func (f follows) handed() *app.HandedView {
	if f.before == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), viewWait)
	defer cancel()
	view := &app.HandedView{}
	view.Read(f.before.View(ctx))
	return view
}

// placed is the app's window where the window before was.
func placed(options application.WebviewWindowOptions, handed *app.HandedView) application.WebviewWindowOptions {
	if handed == nil || handed.Window.Width < options.MinWidth || handed.Window.Height < options.MinHeight {
		return options
	}
	if handed.Window.Maximised {
		// Its size is the screen's: made small again, it has its own.
		options.StartState = application.WindowStateMaximised
		return options
	}
	options.Width, options.Height = handed.Window.Width, handed.Window.Height
	return options
}

// moveTo has the window come up where the one before was. A Wayland
// desktop places it by itself.
func moveTo(window *application.WebviewWindow, handed *app.HandedView) {
	if handed == nil || handed.Window.Width == 0 || handed.Window.Maximised {
		return
	}
	var off func()
	off = window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		window.SetPosition(handed.Window.X, handed.Window.Y)
		off()
	})
}

// viewOf answers where window is.
func viewOf(window *application.WebviewWindow) app.WindowView {
	v := app.WindowView{Maximised: window.IsMaximised()}
	v.X, v.Y = window.Position()
	v.Width, v.Height = window.Size()
	return v
}
