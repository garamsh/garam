package hostworkspace

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// browserRunnerPrefix starts the name of a browser's runner, which no workspace's does (Config.runnerID).
const browserRunnerPrefix = "browser-"

// BrowserRunners runs each Bot's browser in a runner of its own that StartRunner starts, as a workspace has one,
// so that the browser outlives the place that started it, which one made anew takes over.
type BrowserRunners struct {
	Sandbox *Sandbox
	// Dir, Start and Version are a Config's RunnersDir, StartRunner and RunnerVersion.
	Dir     string
	Start   func(ctx context.Context, id string) error
	Version string
}

// HeldBrowser is a browser in its runner. Reading and writing it is its debugging pipe's, as Browser's is.
type HeldBrowser struct {
	runner *runnerClient
	launch runnerBrowser
	note   json.RawMessage
	pipe   net.Conn
	from   *bufio.Reader
	once   sync.Once
}

// Label is what the browser was started with, and Version the version of the program that runs it.
func (b *HeldBrowser) Label() json.RawMessage { return b.launch.Label }

func (b *HeldBrowser) Version() string { return b.launch.Version }

// Hosts are the names the browser reaches.
func (b *HeldBrowser) Hosts() []string { return b.launch.Hosts }

// Turns is the turn folder the browser's connections to GitHub are held to, empty for one started by a
// program that held them to none.
func (b *HeldBrowser) Turns() string { return string(b.launch.Turns) }

// Follows reports whether the browser goes by the turn that drives it (DriveBrowser): one that an earlier
// program runs goes by its own Bot's turn alone.
func (b *HeldBrowser) Follows() bool { return b.launch.Screen }

// Note is what the place before last had the runner keep, empty for nothing.
func (b *HeldBrowser) Note() json.RawMessage { return b.note }

func (r BrowserRunners) dir(name string) string {
	return filepath.Join(r.Dir, browserRunnerPrefix+name)
}

// StartBrowser is Sandbox.StartBrowser in the runner name, in place of the browser it had. Of spec it takes no
// runtime folder, log or network. label is kept with the browser (HeldBrowser.Label).
func (r BrowserRunners) StartBrowser(ctx context.Context, name string, spec BrowserSpec, label json.RawMessage) (*HeldBrowser, error) {
	return r.start(ctx, name, spec, label, browserArgs(spec.Executable))
}

func (r BrowserRunners) start(ctx context.Context, name string, spec BrowserSpec, label json.RawMessage, argv []string) (*HeldBrowser, error) {
	dir := r.dir(name)
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return nil, err
	}
	spec.RuntimeDir = r.Dir
	if err := spec.check(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, runnerStarts)
	defer cancel()
	runner, err := startUnit(ctx, dir, r.Version, r.Start)
	if err != nil {
		return nil, err
	}
	b := &HeldBrowser{runner: runner}
	egress := filepath.Join(dir, runnerEgressName)
	b.launch = runnerBrowser{
		Argv: r.Sandbox.bubblewrap.args(r.Sandbox.browserSandbox(spec, egress, argv)), Egress: hostText(egress),
		Hosts: spec.Hosts, Turns: hostText(spec.Turns), PCTold: pcaddress.FromEnvironment().Set(), Label: label, Version: r.Version, Screen: true,
	}
	err = runner.ask(ctx, http.MethodPost, runnerBrowserPath, nil, b.launch, nil)
	if err == nil && b.launch.Turns != "" {
		// What the runner says it kept is believed over what it was given: one of an earlier program drops what it
		// does not know, and its browser does not follow (Follows).
		b.launch.Screen, err = runner.holdsTurns(ctx)
	}
	if err == nil {
		err = b.attach(ctx)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("hostworkspace: the browser: %w", err), b.Close())
	}

	return b, nil
}

// ErrBrowserUpdating is a browser that an earlier version of the app left running, which cannot be held to a
// task's turn. It ends by itself once it is left alone.
var ErrBrowserUpdating = errors.New("the browser still runs as the version before the update: wait about 10 minutes after the update and try again")

// holdsTurns fails unless the runner says that its browser is held to a turn folder. One of an earlier program
// drops the folder it does not know. It answers too whether the runner's browser goes by the screen file.
func (c *runnerClient) holdsTurns(ctx context.Context) (bool, error) {
	state, err := c.state(ctx)
	if err != nil {
		return false, err
	}
	if state.Browser == nil || state.Browser.Turns == "" {
		return false, ErrBrowserUpdating
	}

	return state.Browser.Screen, nil
}

// Running takes the lease of each browser whose runner runs on since a place before. One that cannot be held
// ends, and is among the errors.
func (r BrowserRunners) Running(ctx context.Context) ([]*HeldBrowser, error) {
	entries, err := os.ReadDir(r.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	taken, failed := make([]*HeldBrowser, len(entries)), make([]error, len(entries))
	var taking sync.WaitGroup
	for i, entry := range entries {
		if strings.HasPrefix(entry.Name(), browserRunnerPrefix) {
			taking.Go(func() { taken[i], failed[i] = r.take(ctx, filepath.Join(r.Dir, entry.Name())) })
		}
	}
	taking.Wait()
	var running []*HeldBrowser
	for _, b := range taken {
		if b != nil {
			running = append(running, b)
		}
	}

	return running, errors.Join(failed...)
}

// take holds the browser of the runner in dir, and answers none where nothing runs there.
func (r BrowserRunners) take(ctx context.Context, dir string) (*HeldBrowser, error) {
	ctx, cancel := context.WithTimeout(ctx, runnerAnswers)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", filepath.Join(dir, runnerSocketName))
	if err != nil {
		return nil, nil //nolint:nilerr,nilnil // nobody listens, so there is no browser and nothing failed
	}
	runner := newRunnerClient(dir, runnerProcess{})
	runner.process, err = runnerOf(conn, func() error { return nil })
	_ = conn.Close() // a runner that ends waits for one that says nothing
	if err != nil {
		return nil, fmt.Errorf("a browser's runner cannot be held; it ends by itself: %w", err)
	}
	b := &HeldBrowser{runner: runner}
	var version runnerVersion
	var state runnerState
	if err = runner.take(ctx); err == nil {
		err = runner.ask(ctx, http.MethodGet, runnerVersionPath, nil, nil, &version)
	}
	if err == nil && !speaks(version.Protocol) {
		err = fmt.Errorf("it speaks protocol %d", version.Protocol)
	}
	if err == nil {
		state, err = runner.state(ctx)
	}
	if err == nil && state.Browser == nil {
		err = errors.New("it was given no browser")
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("a browser's runner cannot be taken over; it ends: %w", err), b.Close())
	}
	b.launch, b.note = *state.Browser, state.Note

	return b, nil
}

// Attach takes the browser's pipe, of which Read and Write are then a caller's that comes anew: the pages the
// browser is attached to and the requests it holds are told again.
func (b *HeldBrowser) Attach(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, runnerAnswers)
	defer cancel()

	return b.attach(ctx)
}

func (b *HeldBrowser) attach(ctx context.Context) error {
	conn, from, err := openCall(ctx, b.runner.calls.socket, runnerPipePath)
	if err != nil {
		return fmt.Errorf("the browser's pipe: %w", err)
	}
	b.pipe, b.from = conn, from

	return nil
}

// Read reads what the browser wrote to its pipe.
func (b *HeldBrowser) Read(p []byte) (int, error) {
	if b.from == nil {
		return 0, net.ErrClosed
	}

	return b.from.Read(p)
}

// Write writes to the browser's pipe.
func (b *HeldBrowser) Write(p []byte) (int, error) {
	if b.pipe == nil {
		return 0, net.ErrClosed
	}

	return b.pipe.Write(p)
}

// Done is closed once the browser and its runner have ended.
func (b *HeldBrowser) Done() <-chan struct{} { return b.runner.process.gone }

// Keep has the runner keep note, which Note of a place's that takes the browser over is.
func (b *HeldBrowser) Keep(note json.RawMessage) error {
	ctx, cancel := context.WithTimeout(context.Background(), runnerAnswers)
	defer cancel()

	return b.runner.ask(ctx, http.MethodPut, runnerNotePath, nil, note, nil)
}

// Leave has the browser run on for the next place, for no longer than a runner that nobody holds does.
func (b *HeldBrowser) Leave() {
	b.once.Do(func() {
		b.drop()
		b.runner.leave()
	})
}

func (b *HeldBrowser) drop() {
	if b.pipe != nil {
		_ = b.pipe.Close()
	}
}

// Close ends the browser and its runner, and waits for them. One that was left it leaves.
func (b *HeldBrowser) Close() error {
	b.once.Do(func() {
		b.drop()
		b.runner.process.tell()
		select {
		case <-b.runner.process.gone:
		case <-time.After(runnerAnswers):
			b.runner.process.kill()
			<-b.runner.process.gone
		}
		b.runner.close()
	})

	return nil
}

var _ io.ReadWriteCloser = (*HeldBrowser)(nil)
