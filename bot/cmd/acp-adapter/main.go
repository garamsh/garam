// Command acp-adapter serves the agent interface, v1alpha1 (api/agent/v1alpha1), in a workspace by
// driving an agent that speaks the Agent Client Protocol (ADR 0048). Its one argument names the
// harness, one of internal/acpadapter's profiles: `acp-adapter codex`. It listens on the
// interface's port, or at the socket its environment names (T-2), and reads the bearer token from the
// interface's token file at each request.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/internal/acpadapter"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/runleft"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, os.Args[1:], log); err != nil {
		log.Error("the adapter stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, log *slog.Logger) error {
	profile, err := profileOf(args)
	if err != nil {
		return err
	}
	// Before any other process starts, so that what one detaches stays this one's to end.
	if err := runleft.Adopt(); err != nil {
		return fmt.Errorf("be the parent of what the harness detaches: %w", err)
	}
	socket := agentserver.TakeSocket()
	probe, cancel := context.WithTimeout(ctx, 30*time.Second)
	version := acpadapter.Version(probe, profile)
	cancel()
	srv := &http.Server{
		Handler:           acpadapter.New(acpadapter.Config{Profile: profile, Version: version, EndAll: runleft.EndAll(), Log: log}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := agentserver.Listen(ctx, socket)
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(listener) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	return nil
}

// profileOf is the profile args name, as their one argument.
func profileOf(args []string) (acpadapter.Profile, error) {
	names := make([]string, 0, len(acpadapter.Profiles))
	for name := range acpadapter.Profiles {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(args) != 1 {
		return acpadapter.Profile{}, fmt.Errorf("usage: acp-adapter HARNESS, one of %s", strings.Join(names, ", "))
	}
	profile, ok := acpadapter.Profiles[args[0]]
	if !ok {
		return acpadapter.Profile{}, fmt.Errorf("no harness %q: one of %s", args[0], strings.Join(names, ", "))
	}

	return profile, nil
}
