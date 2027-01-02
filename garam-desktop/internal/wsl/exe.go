package wsl

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// Exe is wsl.exe, started from its full path (ADR-0477 decision 18).
type Exe struct{ Path string }

// Run implements [Runner].
func (e Exe) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	var out, said bytes.Buffer
	cmd := e.command(ctx, args)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &said
	if err := cmd.Run(); err != nil {
		return nil, &Error{Args: args, Said: text(out.Bytes()) + text(said.Bytes()), Err: err}
	}
	return []byte(text(out.Bytes())), nil
}

// Stream implements [Host].
func (e Exe) Stream(args ...string) (net.Conn, error) {
	return bridge.Program(e.command(context.Background(), args))
}

func (e Exe) command(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, e.Path, args...)
	// None of the person's variables is handed into a distribution (WSLENV),
	// where a script runs as root.
	cmd.Env = append(os.Environ(), "WSL_UTF8=1", "WSLENV=")
	hideWindow(cmd)
	return cmd
}
