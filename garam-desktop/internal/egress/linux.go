package egress

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/sluice/egressapi"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// On macOS and Windows the gateway runs in garam's Linux, whose service
// manager starts it, and the app reaches it over the bridge (ADR-0477).
// Its table names the Linux's sockets. What the app writes for the
// daemon beside them it keeps a copy of on the PC, by which it knows what
// the Linux may hold: a file is in the copy before it is given and until
// after it is taken back.

// LinuxDir is the folder of the gateway in garam's Linux, as
// egresssocket names one. It is gone when that Linux ends, as the
// gateway's table is.
const LinuxDir = "/run/garam-egress"

// linuxSockets is egresssocket.Sockets of LinuxDir on any system. It is a
// variable for the tests.
var linuxSockets = LinuxDir + "/sock"

// NewInLinux returns the Gateway of garam's Linux, which the holder of
// the bridge gives the app at linux, with its copy in dir.
func NewInLinux(dir string, linux bridge.Folder, confirmed Confirmed) *Gateway {
	g := New(dir, confirmed)
	g.linux, g.client = linux, egressapi.NewClient(linux.Egress())
	return g
}

// give has garam's Linux hold the file at path, which err says whether it
// was written.
func (g *Gateway) give(ctx context.Context, path string, err error) error {
	if err != nil || g.linux == "" {
		return err
	}
	content, err := os.ReadFile(path) //nolint:gosec // in the gateway's folder
	if err != nil {
		return err
	}
	return called(g.linux.Put(ctx, filepath.Base(path), content))
}

// take removes the file at path, from garam's Linux first.
func (g *Gateway) take(ctx context.Context, path string) error {
	if g.linux != "" {
		if err := g.linux.Remove(ctx, filepath.Base(path)); err != nil {
			return called(err)
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Linux follows the gateway of garam's Linux for the app, in place of a
// Runner.
type Linux struct {
	folder bridge.Folder
	log    *slog.Logger
}

// NewLinux returns the Linux behind folder, and makes the folder dir of
// NewInLinux.
func NewLinux(dir string, folder bridge.Folder, log *slog.Logger) (*Linux, error) {
	if err := makeFolders(dir, dir); err != nil {
		return nil, err
	}
	return &Linux{folder: folder, log: log}, nil
}

// Keep calls up each time a gateway that holds no table answers, as
// Runner.Keep does, until ctx ends. One that started again has another
// epoch.
func (l *Linux) Keep(ctx context.Context, up func(ctx context.Context, again bool)) {
	client, epoch, silent := egressapi.NewClient(l.folder.Egress()), "", false
	for {
		asked, cancel := context.WithTimeout(ctx, callLimit)
		// Of its own epoch it answers what came after the last there can be.
		r, err := client.Records(asked, epoch, 1<<62)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil && !silent {
			l.log.Warn("the egress gateway of garam's Linux does not answer", "error", called(err))
		}
		if err == nil && silent {
			l.log.Info("the egress gateway of garam's Linux answers again")
		}
		silent = err != nil
		if err == nil && r.Epoch != epoch {
			again := epoch != ""
			epoch = r.Epoch
			up(ctx, again)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
