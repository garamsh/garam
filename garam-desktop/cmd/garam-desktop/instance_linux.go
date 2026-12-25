package main

import "github.com/godbus/dbus/v5"

// instanceRunning says whether this session's bus can be reached, and
// whether an app of this session already holds the single instance's
// name on it. Without a bus the app runs as before, with no single
// instance, where Wails would end the start.
func instanceRunning() (bus, running bool) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false, false
	}
	defer func() { _ = conn.Close() }()
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0,
		instanceID+".SingleInstance").Store(&running)
	if err != nil {
		return false, false
	}
	return true, running
}
