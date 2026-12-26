package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
// whose bus refuses the name, has no limit. An app that does not answer
// within [instanceWait] is an error.
//
// joins says that the launcher saw an app run (ADR-0395). This one then
// never becomes the one app, though it be the first to ask.
func claimInstance(links *app.Links, args []string, joins bool) (handed bool, err error) {
	// The connection holds the name for as long as this process runs.
	conn, err := dbus.ConnectSessionBus()
	if joins {
		if err != nil {
			return false, fmt.Errorf("garam is already running: %w", err)
		}
		err = join(conn, args, instanceWait)
		return err == nil, err
	}
	if err != nil {
		return false, nil
	}
	return handOver(conn, links, args, instanceWait)
}

// followInstance has this launch become the one app of its session bus
// as the app it takes the place of ends. It asks for the name while
// that one still holds it, so that the bus gives it to no other launch
// in between.
func followInstance(links *app.Links) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	queue(conn, links)
}

func queue(conn *dbus.Conn, links *app.Links) {
	err := conn.Export(running{links}, instancePath, instanceName)
	if err == nil {
		_, err = conn.RequestName(instanceName, 0)
	}
	if err != nil {
		slog.Error("a later launch does not find this app", "error", err)
	}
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
		// The owner ended between the two calls: the name is free.
		if last = launch(ctx, conn, args); unowned(last) {
			continue
		}
		break
	}
	if last != nil {
		return false, fmt.Errorf("garam is already running and did not answer: %w", last)
	}
	return true, nil
}

// join hands args to the app that runs, and waits for one that has only
// begun to take the name.
func join(conn *dbus.Conn, args []string, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	for {
		err := launch(ctx, conn, args)
		if err == nil {
			return nil
		}
		if unowned(err) {
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		return fmt.Errorf("garam is already running and did not answer: %w", err)
	}
}

func launch(ctx context.Context, conn *dbus.Conn, args []string) error {
	return conn.Object(instanceName, instancePath).CallWithContext(ctx, instanceCall, 0, args).Err
}

// unowned says whether err is that of a call to a name nobody holds, or
// whose holder ended over it.
func unowned(err error) bool {
	var gone dbus.Error
	return errors.As(err, &gone) && (strings.HasSuffix(gone.Name, ".ServiceUnknown") ||
		strings.HasSuffix(gone.Name, ".NameHasNoOwner") || strings.HasSuffix(gone.Name, ".NoReply"))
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
