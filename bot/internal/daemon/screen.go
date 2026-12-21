package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/screen"
)

// ScreenEntry is the name of the screen tools' socket in a Bot's tool socket directory (SOCK-1): the
// engine is given it as one of its MCP servers (bot ADR 0106 decision 3). The daemon serves it, and
// a Bot may not declare a tool of its own by this name.
const ScreenEntry = "screen"

// DefaultScreenRound is how often a running screen target is checked against the Bot's declaration:
// the desktop's round, within which an organization's forbid reaches the Bot (garam ADR 0366).
const DefaultScreenRound = 30 * time.Second

// ScreenLauncher starts the browser a Bot's screen target is, with the hosts it reaches and no
// others, and answers it as a target. The daemon holds it as long as the Bot's declaration keeps the
// target on.
type ScreenLauncher interface {
	Launch(ctx context.Context, bot string, hosts []string) (screen.Target, error)
}

// screenSource is the Bot's declaration as the screen tools' source: what it declares on, now.
type screenSource struct {
	place    Service
	bot, uid string
	launcher ScreenLauncher
}

func (s screenSource) current() ([]declaration.ScreenTarget, bool) {
	bot, ok, err := s.place.AccessBot(s.bot)
	if err != nil || !ok || bot.UID != s.uid {
		return nil, false
	}
	return bot.ScreenTargets, true
}

func (s screenSource) Targets(context.Context) []screen.Info {
	targets, _ := s.current()
	out := make([]screen.Info, 0, len(targets))
	for _, t := range targets {
		hosts := make([]string, 0, len(t.Hosts))
		for _, h := range t.Hosts {
			hosts = append(hosts, h.Host)
		}
		out = append(out, screen.Info{Kind: t.Kind, Hosts: hosts})
	}
	return out
}

func (s screenSource) Start(ctx context.Context, info screen.Info) (screen.Target, error) {
	return s.launcher.Launch(ctx, s.bot, info.Hosts)
}

// listenScreen serves the Bot's screen tools at the screen socket of its directory, which any account of
// the workspace may reach (SOCK-1): the socket is the Bot's own, as its directory is. A target is
// started at its first call, and a round closes the one the declaration no longer keeps on.
func (t *toolSockets) listenScreen(set *socketSet, place Service) (*http.Server, error) {
	manager := screen.NewManager(screenSource{place: place, bot: set.bot, uid: set.uid, launcher: t.screens},
		func(context.Context, string) bool { return true })
	// The declaration is the permission: a Bot that no longer declares the target on has none, and the
	// source answers no target for it. The round closes what runs of it.
	server, err := listenOn(filepath.Join(set.dir, ScreenEntry), manager.Handler())
	if err != nil {
		return nil, err
	}
	round := t.round
	if round <= 0 {
		round = DefaultScreenRound
	}
	ctx, stop := context.WithCancel(context.Background())
	go manager.Run(ctx, round)
	set.manager, set.stop = manager, stop

	return server, nil
}

// listenOn serves handler at a Unix socket at socket, which any account may connect to.
func listenOn(socket string, handler http.Handler) (*http.Server, error) {
	if len(socket) > maxSocketPath {
		return nil, fmt.Errorf("the tool socket %s is longer than a Unix socket's path holds", socket)
	}
	// A socket left by a daemon that ended without closing it is made again.
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the earlier tool socket: %w", err)
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return nil, fmt.Errorf("listen at the tool socket: %w", err)
	}
	if err := os.Chmod(socket, 0o666); err != nil {
		return nil, errors.Join(fmt.Errorf("set the tool socket's mode: %w", err), listener.Close())
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()

	return server, nil
}
