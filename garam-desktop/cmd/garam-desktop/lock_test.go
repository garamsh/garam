//go:build linux

package main

import (
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
)

// saver is a screen saver that says active.
type saver struct{ active bool }

// GetActive says whether the screen is locked.
func (s saver) GetActive() (bool, *dbus.Error) { return s.active, nil }

func TestSaverActive(t *testing.T) {
	for name, test := range map[string]struct {
		name   string
		path   dbus.ObjectPath
		active bool
		want   bool
	}{
		"nothing serves one": {},
		"locked":             {name: "org.freedesktop.ScreenSaver", path: "/org/freedesktop/ScreenSaver", active: true, want: true},
		"unlocked":           {name: "org.freedesktop.ScreenSaver", path: "/org/freedesktop/ScreenSaver"},
		"locked on GNOME":    {name: "org.gnome.ScreenSaver", path: "/org/gnome/ScreenSaver", active: true, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			secretservicetest.Bus(t)
			if test.name != "" {
				server := onBus(t)
				require.NoError(t, server.Export(saver{active: test.active}, test.path, test.name))
				reply, err := server.RequestName(test.name, dbus.NameFlagDoNotQueue)
				require.NoError(t, err)
				require.Equal(t, dbus.RequestNameReplyPrimaryOwner, reply)
			}

			assert.Equal(t, test.want, saverActive(t.Context(), onBus(t)))
		})
	}
}
