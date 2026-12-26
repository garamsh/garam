package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWindowStopsShrinkingWhereSettingsStillFits(t *testing.T) {
	got := windowOptions()

	if got.MinWidth != 900 || got.MinHeight != 600 {
		t.Errorf("minimum size = %dx%d, want 900x600", got.MinWidth, got.MinHeight)
	}
	if got.Width < got.MinWidth || got.Height < got.MinHeight {
		t.Errorf("opens at %dx%d, under its minimum %dx%d",
			got.Width, got.Height, got.MinWidth, got.MinHeight)
	}
}

func TestPageURL_SaysWhatDrawsTheWindowOnLinux(t *testing.T) {
	for name, tt := range map[string]struct {
		goos string
		env  map[string]string
		want string
	}{
		"an X11 session":            {"linux", map[string]string{"DISPLAY": ":0"}, "/?webkitgtk=x11"},
		"a Wayland session":         {"linux", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, "/?webkitgtk=wayland"},
		"X11 asked for on Wayland":  {"linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "GDK_BACKEND": "x11,wayland"}, "/?webkitgtk=x11"},
		"another one asked for":     {"linux", map[string]string{"DISPLAY": ":0", "GDK_BACKEND": "broadway"}, "/?webkitgtk=broadway"},
		"a system that is no Linux": {"darwin", map[string]string{"DISPLAY": ":0"}, "/"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, pageURL(tt.goos, func(key string) string { return tt.env[key] }))
		})
	}
}

func TestPageKeys_LeavesUndoToThePageOnLinuxAlone(t *testing.T) {
	keys := pageKeys("linux")
	assert.Contains(t, keys, "Ctrl+Z")
	assert.Contains(t, keys, "Ctrl+Shift+Z")
	assert.Empty(t, pageKeys("windows"), "a bound key does not reach the page there")
}
