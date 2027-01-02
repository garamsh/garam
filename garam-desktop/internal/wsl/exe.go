package wsl

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// Exe is wsl.exe, started from its full path (ADR-0477 decision 18).
type Exe struct {
	Path string
	// Said takes the start of what each stream writes to its standard
	// error, which says why it ended. Nil, it is thrown away.
	Said io.Writer
}

// Run implements [Runner].
func (e Exe) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	var out, said bytes.Buffer
	cmd := e.command(ctx, args)
	// A program that wsl.exe left behind would keep the output open, and
	// with it the wait past the limit of ctx.
	cmd.WaitDelay = pipeDelay
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &said
	if err := cmd.Run(); err != nil {
		return nil, &Error{Args: args, Said: text(out.Bytes()) + text(said.Bytes()), Err: err}
	}
	return []byte(text(out.Bytes())), nil
}

// Stream implements [Host].
func (e Exe) Stream(args ...string) (net.Conn, error) {
	cmd := e.command(context.Background(), args)
	if e.Said != nil {
		cmd.Stderr = &start{w: e.Said, left: saidLimit}
	}
	return bridge.Program(cmd)
}

func (e Exe) command(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, e.Path, args...)
	// None of the person's variables is handed into a distribution (WSLENV),
	// where a script runs as root.
	cmd.Env = append(os.Environ(), "WSL_UTF8=1", "WSLENV=")
	hideWindow(cmd)
	return cmd
}

// pipeDelay is how long the output of a run that ended is waited for. It is
// a variable for the tests.
var pipeDelay = 10 * time.Second

// saidLimit bounds what one stream puts in the holder's log.
const saidLimit = 8 << 10

// start writes the first left bytes on, and takes the rest for written, so
// that the program that writes them goes on.
type start struct {
	w    io.Writer
	left int
}

func (s *start) Write(p []byte) (int, error) {
	n := min(len(p), s.left)
	if n > 0 {
		s.left -= n
		if _, err := s.w.Write(p[:n]); err != nil {
			s.left = 0
		}
	}
	return len(p), nil
}
