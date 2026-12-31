package main

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"golang.org/x/sys/windows/registry"
)

// nameToastActivator writes toastActivator where Wails' notifications
// read the class from, before they start.
func nameToastActivator(app string) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, notifications.ToastRegistryPath+app, registry.SET_VALUE)
	if err != nil {
		slog.Warn("a press on a notification may not open the app", "error", err)
		return
	}
	defer func() { _ = key.Close() }()
	if err := key.SetStringValue(notifications.ToastRegistryGuidKey, toastActivator); err != nil {
		slog.Warn("a press on a notification may not open the app", "error", err)
	}
}
