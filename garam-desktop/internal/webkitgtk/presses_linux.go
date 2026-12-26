//go:build cgo && !purego

package webkitgtk

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

static const GdkModifierType held = GDK_BUTTON1_MASK | GDK_BUTTON2_MASK | GDK_BUTTON3_MASK | GDK_BUTTON4_MASK | GDK_BUTTON5_MASK;

static void forget_under(GtkWidget *widget) {
	GListModel *all = gtk_widget_observe_controllers(widget);
	for (guint i = 0; i < g_list_model_get_n_items(all); i++) {
		GtkEventController *one = g_list_model_get_item(all, i);
		if (GTK_IS_GESTURE(one) && gtk_gesture_is_active(GTK_GESTURE(one)))
			gtk_event_controller_reset(one);
		g_object_unref(one);
	}
	g_object_unref(all);
	for (GtkWidget *child = gtk_widget_get_first_child(widget); child; child = gtk_widget_get_next_sibling(child))
		forget_under(child);
}

static gboolean comes(GtkEventControllerLegacy *self, GdkEvent *event, gpointer window) {
	if (gdk_event_get_event_type(event) == GDK_BUTTON_PRESS && !(gdk_event_get_modifier_state(event) & held))
		forget_under(GTK_WIDGET(window));
	return GDK_EVENT_PROPAGATE;
}

static void forget_presses(void *window) {
	GtkEventController *before = gtk_event_controller_legacy_new();
	gtk_event_controller_set_propagation_phase(before, GTK_PHASE_CAPTURE);
	g_signal_connect(before, "event", G_CALLBACK(comes), window);
	gtk_widget_add_controller(GTK_WIDGET(window), before);
}
*/
import "C"

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// ForgetPresses has the window take every press of the mouse. After a
// drag on Wayland WebKitGTK's gesture may go on as if the button were
// held (labwc), and the next press is then lost.
func ForgetPresses(window *application.WebviewWindow) {
	var once sync.Once
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeSync(func() {
				if native := window.NativeWindow(); native != nil {
					C.forget_presses(native)
				}
			})
		})
	})
}
