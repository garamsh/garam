package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// The one app of a session bus owns instanceName, and a later launch
// calls Launched on it (ADR-0426).
const (
	instanceName  = "sh.garam.desktop"
	instancePath  = dbus.ObjectPath("/sh/garam/desktop")
	instanceCall  = instanceName + ".Launched"
	instanceWait  = 5 * time.Second
	instanceTries = 3
)

// running is the Launched method the owner of the name serves.
type running struct{ links *app.Links }

// Launched takes a later launch's command line.
func (r running) Launched(args []string) *dbus.Error {
	r.links.Launched(args)
	return nil
}

// claimInstance makes this launch the one app of its session bus, or
// hands args to the app that is it. handed says that the launch is then
// over. It comes before anything that opens the hub or asks for the
// keyring, so two launches never both do. A session with no bus, or one
// whose bus refuses the name, has no limit. An app that does not answer within [instanceWait] is an error.
func claimInstance(links *app.Links, args []string) (handed bool, err error) {
	// The connection holds the name for as long as this process runs.
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false, nil
	}
	return handOver(conn, links, args, instanceWait)
}

func handOver(conn *dbus.Conn, links *app.Links, args []string, wait time.Duration) (bool, error) {
	// Served before the name is taken, so whoever finds the name finds
	// the method.
	if err := conn.Export(running{links}, instancePath, instanceName); err != nil {
		return false, fmt.Errorf("serve the single instance: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	var last error
	for range instanceTries {
		reply, err := conn.RequestName(instanceName, dbus.NameFlagDoNotQueue)
		var refused dbus.Error
		if errors.As(err, &refused) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("take the single instance's name: %w", err)
		}
		if reply == dbus.RequestNameReplyPrimaryOwner {
			return false, nil
		}
		last = conn.Object(instanceName, instancePath).CallWithContext(ctx, instanceCall, 0, args).Err
		// The owner ended between the two calls: the name is free.
		var gone dbus.Error
		if errors.As(last, &gone) && (strings.HasSuffix(gone.Name, ".ServiceUnknown") ||
			strings.HasSuffix(gone.Name, ".NameHasNoOwner") || strings.HasSuffix(gone.Name, ".NoReply")) {
			continue
		}
		break
	}
	if last != nil {
		return false, fmt.Errorf("garam is already running and did not answer: %w", last)
	}
	return true, nil
}

// sayNotAnswering shows the person why nothing opened, since a launch
// from the desktop has no terminal to read.
func sayNotAnswering(locale string) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	body := "garam is already running and does not answer. Close it and open garam again."
	if strings.HasPrefix(locale, "ko") {
		body = "실행 중인 garam이 응답하지 않습니다. 그 garam을 끄고 다시 여세요."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").CallWithContext(ctx,
		"org.freedesktop.Notifications.Notify", 0, "garam", uint32(0), "garam-desktop",
		"garam", body, []string{}, map[string]dbus.Variant{}, int32(-1)).Err
}
