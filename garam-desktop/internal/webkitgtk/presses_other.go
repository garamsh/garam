//go:build !linux || !cgo || purego

package webkitgtk

import "github.com/wailsapp/wails/v3/pkg/application"

// ForgetPresses does nothing where the window is not WebKitGTK's.
func ForgetPresses(*application.WebviewWindow) {}

// SideButtons does nothing where the page is told the side buttons.
func SideButtons(*application.WebviewWindow, func(by int)) {}
