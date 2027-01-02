package wsl

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
)

// Exe is wsl.exe, started from its full path (ADR-0477 decision 18).
type Exe struct{ Path string }

// Run implements [Runner].
func (e Exe) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	var out, said bytes.Buffer
	cmd := exec.CommandContext(ctx, e.Path, args...)
	// None of the person's variables is handed into a distribution (WSLENV),
	// where a script runs as root.
	cmd.Env = append(os.Environ(), "WSL_UTF8=1", "WSLENV=")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &said
	hideWindow(cmd)
	if err := cmd.Run(); err != nil {
		return nil, &Error{Args: args, Said: text(out.Bytes()) + text(said.Bytes()), Err: err}
	}
	return []byte(text(out.Bytes())), nil
}
