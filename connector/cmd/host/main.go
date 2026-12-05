// Command host is the host connector: a service beside garam-bot daemon
// that registers this computer at garam with the token the daemon
// holds, keeps the identity it gets (ADR-0210) and reports the place to
// garam.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/connector/internal/handover"
	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/identity/clusterconnection"
	"github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/connector/internal/report"
	"github.com/garamsh/garam/lib/errorx"
)

// version is the connector's version, sent at registration and set at
// link time.
var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	err := run(ctx, log)
	stop()
	if err != nil {
		log.Error("host connector stopped", "error", err)
		os.Exit(1)
	}
}

// run composes the connector and runs it until ctx ends.
func run(ctx context.Context, log *slog.Logger) (err error) {
	cfg, err := connector.LoadHost(os.Getenv)
	if err != nil {
		return err
	}
	var root []byte
	if cfg.CAFile != "" {
		if root, err = os.ReadFile(cfg.CAFile); err != nil {
			return errorx.Wrap(err, "read the root file",
				errorx.KindInvalidArgument)
		}
	}
	garam, err := clusterconnection.New(clusterconnection.Config{
		BaseURL: cfg.ServerURL, RootPEM: root, Version: version})
	if err != nil {
		return err
	}
	store, err := file.Open(cfg.StateDir, log)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	held, err := identity.NewService(ctx, identity.Config{
		Store: store, Garam: garam, Log: log})
	if err != nil {
		return err
	}
	registrations := handover.NewService(handover.Config{
		Daemon:    daemonapi.New(cfg.DaemonSocket),
		Registrar: held,
		Log:       log,
	})
	// No declarations source yet: the loop that carries them out is not
	// composed here.
	reports := report.NewService(report.Config{
		// A client of its own: daemonapi.Client is one loop's.
		Daemon: daemonapi.New(cfg.DaemonSocket), Garam: garam,
		Identity: held, Version: version, Log: log})
	log.Info("host connector started", "version", version,
		"server", cfg.ServerURL, "daemon", cfg.DaemonSocket)

	// Each Run returns only once ctx ends.
	loops := []func(context.Context) error{
		held.Run, reports.Run, registrations.Run}
	stopped := make(chan error, len(loops))
	for _, loop := range loops {
		go func() { stopped <- loop(ctx) }()
	}
	for range loops {
		if ended := <-stopped; !errors.Is(ended, context.Canceled) {
			err = errors.Join(err, ended)
		}
	}
	return err
}
