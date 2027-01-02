package bridge

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"
)

// program is the stream over the standard input and output of a program
// this one started.
type program struct {
	from, to *os.File
	cmd      *exec.Cmd
	close    func() error
}

// programAddr is both addresses of such a stream, which has none.
type programAddr struct{}

func (programAddr) Network() string { return "program" }
func (programAddr) String() string  { return "program" }

// Program starts cmd and is the stream over its standard input and
// output, which Close ends the program of. Its Close ends a Read or a
// Write that waits, as Join needs of a stream, and answers the same
// however often it is called.
func Program(cmd *exec.Cmd) (stream net.Conn, err error) {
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
	p := &program{from: from, to: to, cmd: cmd}
	p.close = sync.OnceValue(p.end)
	return p, nil
}

func (p *program) Read(b []byte) (int, error)  { return p.from.Read(b) }
func (p *program) Write(b []byte) (int, error) { return p.to.Write(b) }

func (p *program) LocalAddr() net.Addr  { return programAddr{} }
func (p *program) RemoteAddr() net.Addr { return programAddr{} }

func (p *program) SetReadDeadline(t time.Time) error  { return p.from.SetReadDeadline(t) }
func (p *program) SetWriteDeadline(t time.Time) error { return p.to.SetWriteDeadline(t) }

func (p *program) SetDeadline(t time.Time) error {
	return errors.Join(p.SetReadDeadline(t), p.SetWriteDeadline(t))
}

// Close implements [net.Conn].
func (p *program) Close() error { return p.close() }

// end ends the program first, so that nobody is at the other end.
func (p *program) end() error {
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
