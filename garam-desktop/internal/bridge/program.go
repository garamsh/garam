package bridge

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// program is the stream over the standard input and output of a program
// this one started.
type program struct {
	from, to *os.File
	cmd      *exec.Cmd
}

// Program starts cmd and is the stream over its standard input and
// output, which Close ends the program of. Its Close ends a Read or a
// Write that waits, as Join needs of a stream.
func Program(cmd *exec.Cmd) (stream io.ReadWriteCloser, err error) {
	from, out, err := pipe(true, false)
	if err != nil {
		return nil, fmt.Errorf("make the pipe from the program: %w", err)
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	to, in, err := pipe(false, false)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("make the pipe to the program: %w", err), from.Close())
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	cmd.Stdin, cmd.Stdout = in, out
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(fmt.Errorf("start the other side of the bridge: %w", err), from.Close(), to.Close())
	}
	return &program{from: from, to: to, cmd: cmd}, nil
}

func (p *program) Read(b []byte) (int, error)  { return p.from.Read(b) }
func (p *program) Write(b []byte) (int, error) { return p.to.Write(b) }

// Close ends the program first, so that nobody is at the other end.
func (p *program) Close() error {
	killed := p.cmd.Process.Kill()
	if errors.Is(killed, os.ErrProcessDone) {
		killed = nil
	}
	waited := p.cmd.Wait()
	var exit *exec.ExitError
	if errors.As(waited, &exit) {
		waited = nil
	}
	return errors.Join(killed, waited, p.from.Close(), p.to.Close())
}
