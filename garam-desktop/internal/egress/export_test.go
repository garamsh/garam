package egress

import (
	"context"
	"time"
)

// UnitBy has unit do what systemctl does to the keeper.
func (r *Runner) UnitBy(unit func(ctx context.Context, verb string) error) { r.unit = unit }

// Hurry has a keeper wait for no longer than a test does, and answers
// what puts its times back.
func Hurry(alone, broker time.Duration) (back func()) {
	was := []time.Duration{lease, brokerWait, drainLook, restartAfter}
	lease, brokerWait, drainLook, restartAfter = alone, broker, 50*time.Millisecond, 50*time.Millisecond
	return func() { lease, brokerWait, drainLook, restartAfter = was[0], was[1], was[2], was[3] }
}

// LinuxAt has the gateway of garam's Linux serve its sockets in dir.
func LinuxAt(dir string) (back func()) {
	was := linuxSockets
	linuxSockets = dir
	return func() { linuxSockets = was }
}

// ReleaseIs has the app be one that links release.
func ReleaseIs(is string) (back func()) {
	was := release
	release = func() string { return is }
	return func() { release = was }
}

// Limit has g wait for no call longer than limit.
func Limit(g *Gateway, limit time.Duration) { g.limit = limit }
