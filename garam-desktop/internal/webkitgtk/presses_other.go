//go:build !linux || !cgo || purego

package webkitgtk

import "github.com/wailsapp/wails/v3/pkg/application"

// ForgetPresses does nothing where the window is not WebKitGTK's.
func ForgetPresses(*application.WebviewWindow) {}
