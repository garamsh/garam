// Command claude-adapter serves the agent interface, v1alpha1 (api/agent/v1alpha1), in a workspace
// by running the Claude Code CLI. It listens on the interface's port, or at the socket its
// environment names (T-2), and reads the bearer token from the interface's token file at each request. As `claude-adapter confinement FILE` it looks at whether that
// CLI keeps a confined session confined, and ends.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/runleft"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("the adapter stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	command := os.Getenv("CLAUDE_COMMAND")
	if command == "" {
		command = "claude"
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 3 || os.Args[1] != claudeadapter.ConfinementCommand {
			return fmt.Errorf("the adapter takes no arguments but %s and the name of the engine's login file", claudeadapter.ConfinementCommand)
		}

		return claudeadapter.WriteConfinement(ctx, command, os.Args[2], os.Stdout)
	}
	// Before any other process starts, so that what one detaches stays this one's to end.
	if err := runleft.Adopt(); err != nil {
		return fmt.Errorf("be the parent of what the harness detaches: %w", err)
	}
	socket := agentserver.TakeSocket()
	srv := &http.Server{
		Handler:           claudeadapter.New(claudeadapter.Config{Command: command, Version: version(ctx, command), EndAll: runleft.EndAll(), Log: log}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := agentserver.Listen(ctx, socket)
	if err != nil {
		return err
	}
	go runleft.ReapIdle(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(listener) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	return nil
}

// version asks the harness for its version, which is the first word of what `claude --version`
// prints, and says "unknown" when it cannot.
func version(ctx context.Context, command string) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, command, "--version").Output()
	if err != nil {
		return "unknown"
	}
	if f := strings.Fields(string(out)); len(f) > 0 {
		return f[0]
	}

	return "unknown"
}
