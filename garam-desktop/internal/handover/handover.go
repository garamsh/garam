// Package handover is how the app that runs gives its window to the one
// started after it, over a pair of sockets that has no name another
// program could open (desktop-update.md §The button). What is said over
// it holds words a person did not send yet: neither side writes it to
// disk or to a log.
package handover

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// What the app that starts says to the launcher, which passes both on
// (garam-launch's contract.go).
const (
	// envPair is the descriptor of the new app's end.
	envPair = "GARAM_HANDOVER"
	// envUndoes is a version that did not show itself, for the launcher.
	envUndoes = "GARAM_HANDOVER_UNDOES"
)

// Limit is how long a new version may take to show its page, from when
// the launcher has the data ready for it.
const Limit = 20 * time.Second

// readyLimit is how long the launcher may take to copy the data, or to
// put a copy back. It is for one that hangs: a large database on a slow
// disk takes minutes.
const readyLimit = 15 * time.Minute

// ErrNotShown is a new app that ended, or did not show its page in
// time.
var ErrNotShown = errorx.New(errorx.KindUnavailable, "the new version did not show itself")

// View is what a window shows, as the page wrote it. The core reads
// nothing of it.
type View = json.RawMessage

// said is one thing the ends tell each other. A field that an end of
// another version does not know is passed over.
type said struct {
	// View is the first the old app says.
	View View `json:"view,omitempty"`
	// Launched is the command line of a launch that found the old app.
	Launched []string `json:"launched,omitempty"`
	// Begins is what the launcher says as it becomes the new app
	// (garam-launch's contract.go), and Shown all that the app says.
	Begins bool `json:"begins,omitempty"`
	Shown  bool `json:"shown,omitempty"`
}

// Next is the app that was started to follow this one.
type Next struct {
	conn net.Conn
	cmd  *exec.Cmd
	// ended is closed once its process is gone.
	ended chan struct{}
	// begun is closed once the new app begins: the data is ready.
	begun chan struct{}
	begin sync.Once

	mu    sync.Mutex
	write *json.Encoder
}

// Start has the launcher start the app that follows this one, and gives
// it view. undoes is a version that was started so before and did not
// show itself, or "".
func Start(launcher string, view View, undoes string) (*Next, error) {
	ours, theirs, err := pair()
	if err != nil {
		return nil, errorx.Wrap(err, "make the pair of sockets", errorx.KindInternal)
	}
	defer func() { _ = theirs.Close() }()
	conn, err := connOf(ours)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(context.Background(), launcher) //nolint:gosec // the launcher named itself
	const first = 3
	cmd.Args = []string{versions.App}
	cmd.Env = append(os.Environ(), envPair+"="+strconv.Itoa(first))
	if undoes != "" {
		cmd.Env = append(cmd.Env, envUndoes+"="+undoes)
	}
	cmd.ExtraFiles, cmd.Stdout, cmd.Stderr = []*os.File{theirs}, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(errorx.Wrap(err, "start the launcher", errorx.KindUnavailable), conn.Close())
	}
	n := &Next{conn: conn, cmd: cmd, ended: make(chan struct{}), begun: make(chan struct{}), write: json.NewEncoder(conn)}
	go func() {
		_ = cmd.Wait()
		close(n.ended)
	}()
	// The new app waits for a view, so a page that gave none has an empty
	// one.
	if len(view) == 0 {
		view = View("{}")
	}
	// It reads once it runs, and a view may be larger than a socket holds.
	n.mu.Lock()
	go func() {
		defer n.mu.Unlock()
		_ = n.write.Encode(said{View: view})
	}()
	return n, nil
}

// Shown waits until the new app shows its page. One that does not
// within limit of its beginning, or ends before, is ended here and is
// ErrNotShown.
func (n *Next) Shown(limit time.Duration) error {
	_ = n.conn.SetReadDeadline(time.Now().Add(readyLimit))
	read := json.NewDecoder(n.conn)
	for {
		var s said
		if err := read.Decode(&s); err != nil {
			_ = n.conn.Close()
			_ = n.cmd.Process.Kill()
			<-n.ended
			return ErrNotShown
		}
		if s.Shown {
			return nil
		}
		if s.Begins {
			n.begin.Do(func() { close(n.begun) })
			_ = n.conn.SetReadDeadline(time.Now().Add(limit))
		}
	}
}

// Begun is closed once the new app begins, which Shown hears. Until
// then the launcher makes the data ready for it.
func (n *Next) Begun() <-chan struct{} { return n.begun }

// Launched passes on a launch that found this app and not the new one.
func (n *Next) Launched(args []string) {
	go func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		_ = n.write.Encode(said{Launched: args})
	}()
}

// Before is the app whose window this one takes over.
type Before struct {
	conn net.Conn
	view chan View
	gone chan struct{}
}

// FromEnvironment answers the app before, and nil where a person opened
// this one. launched is called with each launch the app before is still
// found by. It takes what it read out of the environment.
func FromEnvironment(launched func(args []string)) *Before {
	fd, err := strconv.Atoi(os.Getenv(envPair))
	_, _ = os.Unsetenv(envPair), os.Unsetenv(envUndoes)
	if err != nil {
		return nil
	}
	conn, err := connOf(os.NewFile(uintptr(fd), "handover")) //nolint:gosec // the launcher's word
	if err != nil {
		return nil
	}
	b := &Before{conn: conn, view: make(chan View, 1), gone: make(chan struct{})}
	go b.read(launched)
	return b
}

func (b *Before) read(launched func([]string)) {
	defer close(b.gone)
	read := json.NewDecoder(b.conn)
	given := false
	for {
		var s said
		if err := read.Decode(&s); err != nil {
			if !given {
				close(b.view)
			}
			return
		}
		if s.View != nil && !given {
			given = true
			b.view <- s.View
			close(b.view)
		}
		if len(s.Launched) > 0 {
			launched(s.Launched)
		}
	}
}

// View waits for the view and answers it once, and nil after that or
// where the app before ended without giving it.
func (b *Before) View(ctx context.Context) View {
	select {
	case v := <-b.view:
		return v
	case <-ctx.Done():
		return nil
	}
}

// Shown tells the app before that this one's page is shown.
func (b *Before) Shown() error {
	return errorx.Wrap(json.NewEncoder(b.conn).Encode(said{Shown: true}), "tell the app before", errorx.KindUnavailable)
}

// Gone is closed once the app before runs no more: it alone holds the
// other end of the pair.
func (b *Before) Gone() <-chan struct{} { return b.gone }

// connOf is the connection over a socket, which it takes. What the app
// starts later is given no part of it.
func connOf(f *os.File) (net.Conn, error) {
	if f == nil {
		return nil, errorx.New(errorx.KindInvalidArgument, "it names no descriptor")
	}
	defer func() { _ = f.Close() }()
	conn, err := net.FileConn(f)
	return conn, errorx.Wrap(err, "open the pair of sockets", errorx.KindInternal)
}
