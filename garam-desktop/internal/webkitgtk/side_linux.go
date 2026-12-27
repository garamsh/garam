//go:build cgo && !purego

package webkitgtk

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

extern void webkitgtkSide(int by);

// WebKitGTK tells the page no button but the first three, so the two at
// the side, 8 and 9, are taken before it.
static gboolean side(GtkEventControllerLegacy *self, GdkEvent *event, gpointer data) {
	GdkEventType type = gdk_event_get_event_type(event);
	if (type != GDK_BUTTON_PRESS && type != GDK_BUTTON_RELEASE)
		return GDK_EVENT_PROPAGATE;
	guint button = gdk_button_event_get_button(event);
	if (button != 8 && button != 9)
		return GDK_EVENT_PROPAGATE;
	if (type == GDK_BUTTON_RELEASE)
		webkitgtkSide(button == 8 ? -1 : 1);
	return GDK_EVENT_STOP;
}

static void watch_side(void *window) {
	GtkEventController *before = gtk_event_controller_legacy_new();
	gtk_event_controller_set_propagation_phase(before, GTK_PHASE_CAPTURE);
	g_signal_connect(before, "event", G_CALLBACK(side), NULL);
	gtk_widget_add_controller(GTK_WIDGET(window), before);
}
*/
import "C"

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The app has one window, whose side buttons these are.
var walked func(by int)

// SideButtons calls walk with -1 as the back button at the side of the
// mouse is let go over the window, and with 1 for the forward one.
func SideButtons(window *application.WebviewWindow, walk func(by int)) {
	walked = walk
	var once sync.Once
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeSync(func() {
				if native := window.NativeWindow(); native != nil {
					C.watch_side(native)
				}
			})
		})
	})
}
