package main

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// lockWait is how long the desktop has to say whether its screen is locked.
const lockWait = 2 * time.Second

// screenLocked says whether the desktop says its screen is locked: a phone's
// request opens no window then (ADR-0514). A desktop that says neither way
// is not locked.
func screenLocked(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	if session, err := dbus.SessionBus(); err == nil && saverActive(ctx, session) {
		return true
	}
	system, err := dbus.SystemBus()
	return err == nil && lockedHint(ctx, system)
}

// saverActive asks the session's screen saver, under the name most desktops
// serve it by and under GNOME's.
func saverActive(ctx context.Context, conn *dbus.Conn) bool {
	for _, saver := range []struct {
		name string
		path dbus.ObjectPath
	}{
		{"org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver"},
		{"org.gnome.ScreenSaver", "/org/gnome/ScreenSaver"},
	} {
		var active bool
		err := conn.Object(saver.name, saver.path).
			CallWithContext(ctx, saver.name+".GetActive", dbus.FlagNoAutoStart).Store(&active)
		if err == nil && active {
			return true
		}
	}
	return false
}

// lockedHint asks logind whether the caller's session is locked.
func lockedHint(ctx context.Context, conn *dbus.Conn) bool {
	var hint dbus.Variant
	err := conn.Object("org.freedesktop.login1", "/org/freedesktop/login1/session/auto").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart,
			"org.freedesktop.login1.Session", "LockedHint").Store(&hint)
	locked, ok := hint.Value().(bool)
	return err == nil && ok && locked
}
