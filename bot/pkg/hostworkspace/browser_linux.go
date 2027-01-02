package hostworkspace

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
)

// Browser is one running browser sandbox. Reading it gives what the browser writes to its
// debugging pipe and writing it gives what the browser reads from it, each message ended by a NUL
// byte, as the Chrome DevTools Protocol's pipe transport has it.
type Browser struct {
	toBrowser   *os.File
	fromBrowser *os.File
	pid         int
	done        chan struct{}
	err         error // why it ended, read after done
	egress      *egressProxy
	egressDir   string
	closeOnce   sync.Once
}

// StartBrowser runs the pinned browser in a sandbox built as a workspace's is, and answers once it
// has started: the browser is not yet ready for commands, which wait on its pipe until it is.
func (s *Sandbox) StartBrowser(spec BrowserSpec) (*Browser, error) {
	if err := spec.check(); err != nil {
		return nil, err
	}

	return s.startBrowserCommand(spec, browserArgs(spec.Executable))
}

// startBrowserCommand runs argv in the browser sandbox of spec, with the debugging pipe's two ends
// at descriptors 3 and 4; StartBrowser runs the browser, and a test any other command.
func (s *Sandbox) startBrowserCommand(spec BrowserSpec, argv []string) (*Browser, error) {
	dir, err := os.MkdirTemp(spec.RuntimeDir, "browser-")
	if err != nil {
		return nil, fmt.Errorf("hostworkspace: the browser's egress folder: %w", err)
	}

	return runBrowser(s.bubblewrap.args(s.browserSandbox(spec, dir, argv)), dir, spec)
}

// runBrowser runs args, a browser sandbox's command, whose egress proxy is made in dir. Of spec it reads the
// hosts, the network and the log. dir is removed once the sandbox ended.
func runBrowser(args []string, dir string, spec BrowserSpec) (*Browser, error) {
	b := &Browser{done: make(chan struct{}), egressDir: dir}
	fail := func(err error) (*Browser, error) {
		b.release()
		return nil, err
	}
	var err error
	log := slog.New(slog.DiscardHandler)
	rules := newBrowserRules(spec.Hosts)
	rules.pcTold = spec.pcTold
	rules.turns, rules.browser = spec.Turns, true
	if b.egress, err = startEgress(filepath.Join(dir, egressSocketName), rules, log, spec.Network); err != nil {
		return fail(fmt.Errorf("hostworkspace: the browser's egress proxy: %w", err))
	}

	commandsRead, commandsWrite, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	answersRead, answersWrite, err := os.Pipe()
	if err != nil {
		commandsRead.Close()
		commandsWrite.Close()
		return fail(err)
	}
	b.toBrowser, b.fromBrowser = commandsWrite, answersRead
	defer commandsRead.Close()
	defer answersWrite.Close()

	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the provider builds every argument
	cmd.Env = []string{"PATH=" + workspacePath}
	cmd.ExtraFiles = []*os.File{commandsRead, answersWrite}
	if spec.Log != nil {
		cmd.Stdout, cmd.Stderr = spec.Log, spec.Log
	}
	// The sandbox dies with the thread that started it, which waits for it, so with the caller.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}

	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the sandbox
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		b.pid = cmd.Process.Pid
		started <- nil
		b.err = cmd.Wait()
		b.release()
		close(b.done)
	}()
	if err := <-started; err != nil {
		return fail(fmt.Errorf("hostworkspace: start the browser's sandbox: %w", err))
	}

	return b, nil
}

// release ends the egress proxy, removes its folder and closes the pipes' ends the caller holds.
func (b *Browser) release() {
	if b.egress != nil {
		b.egress.close()
	}
	_ = os.RemoveAll(b.egressDir)
	if b.toBrowser != nil {
		_ = b.toBrowser.Close()
		_ = b.fromBrowser.Close()
	}
}

// Read reads what the browser wrote to its pipe.
func (b *Browser) Read(p []byte) (int, error) { return b.fromBrowser.Read(p) }

// Write writes to the browser's pipe.
func (b *Browser) Write(p []byte) (int, error) { return b.toBrowser.Write(p) }

// Done is closed once the browser's sandbox has ended, and Err then says why.
func (b *Browser) Done() <-chan struct{} { return b.done }

// Err is why the sandbox ended, nil for an exit with code 0; read it after Done is closed.
func (b *Browser) Err() error { return b.err }

// Close ends the sandbox, the browser and everything it started with it, and waits for it.
func (b *Browser) Close() error {
	b.closeOnce.Do(func() {
		// A sandbox that has ended is not signalled: its process group's number may be another's now.
		select {
		case <-b.done:
			return
		default:
		}
		_ = syscall.Kill(-b.pid, syscall.SIGKILL)
		<-b.done
	})

	return nil
}

var _ io.ReadWriteCloser = (*Browser)(nil)
