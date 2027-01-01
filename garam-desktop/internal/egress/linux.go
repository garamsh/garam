package egress

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"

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

// release is the sluice release whose control API the app links. It is a
// variable for the tests.
var release = sync.OnceValue(func() string {
	built, _ := debug.ReadBuildInfo()
	if built == nil {
		return ""
	}
	at := slices.IndexFunc(built.Deps, func(m *debug.Module) bool { return m.Path == "github.com/garamsh/sluice/egressapi" })
	if at < 0 {
		return ""
	}
	return built.Deps[at].Version
})

// mayGive answers table as the gateway is to be given it, or why a
// table of grants and addresses is not to be given. Between an update
// of the app and that of garam's Linux the gateway there is of another
// release, and the control API holds within one: it goes on with what
// it has, and what it has is taken back all the same.
func (g *Gateway) mayGive(ctx context.Context, table egressapi.Table, grants, addresses []string) (egressapi.Table, error) {
	if g.linux == "" {
		return table, nil
	}
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	health, err := g.client.Health(ctx)
	if err != nil {
		return table, called(err)
	}
	if health.Version == release() {
		return table, nil
	}
	if older, takes := forOtherRelease(table); takes && g.gave(grantedFile, grants) && g.gave(addressesFile, addresses) {
		return older, nil
	}
	return table, ErrOtherRelease
}

// forOtherRelease is table as a gateway of another release takes it,
// and false where it is not to be given it. One before sluice ADR 0036
// refuses a table that says where a secret is put in. A secret put in
// anywhere is the same to every release without the word, which no seal
// binds. One of a header is for a gateway that holds it to that header,
// and no other.
func forOtherRelease(table egressapi.Table) (egressapi.Table, bool) {
	table.Secrets = slices.Clone(table.Secrets)
	for i := range table.Secrets {
		if table.Secrets[i].Header != nil {
			return egressapi.Table{}, false
		}
		table.Secrets[i].Anywhere = false
	}
	return table, true
}

// OnNotTakenBack has told called where garam's Linux may still hold a
// grant or an address that was to be taken back: it refused the change,
// or did not answer while it runs. told is called with the gateway held,
// so it returns at once and calls TakeBack apart. It is set before the
// gateway is shared.
func (g *Gateway) OnNotTakenBack(told func()) { g.notTaken = told }

// TakeBack has garam's Linux hold nothing, which every release of it
// takes. One that is off holds nothing. The next Set gives back what is
// still granted, where the releases allow it.
func (g *Gateway) TakeBack(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.empty(ctx)
}

func (g *Gateway) mayStillHold() {
	if g.linux != "" && g.notTaken != nil {
		g.notTaken()
	}
}

// unmet tells of it where the table of g.copies and apps, which the
// gateway was not given, takes something away from what garam's Linux may
// hold. The table is made with a key nobody holds, as what it grants does
// not depend on the key.
func (g *Gateway) unmet(ctx context.Context, apps []App) {
	if g.linux == "" {
		return
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		g.mayStillHold()
		return
	}
	public := key.PublicKey().Bytes()
	table, _, _ := tableOf(g.workspace, egressapi.Key{ID: sealed.KeyID(public), PublicKey: public}, g.copies, apps, g.addresses(ctx))
	if g.holdsRevoked(ctx, among(grantsOf(table))) {
		g.mayStillHold()
	}
}

// holdsRevoked says whether the Linux may hold a grant that kept does
// not say, or an address that is confirmed no more.
func (g *Gateway) holdsRevoked(ctx context.Context, kept func(grant string) bool) bool {
	return g.linux != "" && (!holdsOnly(g.dir, grantedFile, kept) ||
		!holdsOnly(g.dir, addressesFile, g.stillConfirmed(ctx)))
}

// withheld is err of a table that was not given. Where that table took
// something away, it is taken back with all the rest.
func (g *Gateway) withheld(ctx context.Context, grants []string, err error) error {
	if !g.holdsRevoked(ctx, among(grants)) {
		return err
	}
	if !errors.Is(err, ErrOtherRelease) {
		g.mayStillHold()
		return err
	}
	return errors.Join(err, g.empty(ctx))
}

// gave says whether the Linux was given each of lines before. One that is
// paused is less than the same without its pause.
func (g *Gateway) gave(file string, lines []string) bool {
	had, _ := held(g.dir, file)
	return !slices.ContainsFunc(lines, func(line string) bool {
		return !slices.Contains(had, line) && !slices.Contains(had, unpaused(line))
	})
}

// replace has garam's Linux hold table in place of the one it holds. That
// Linux may stand still for longer than a call waits, as while the PC
// sleeps, and take a table that was given up once it goes on. So each
// names the one it was made to replace, and takes the place of no other
// (sluice ADR 0033).
func (g *Gateway) replace(ctx context.Context, table egressapi.Table) error {
	for {
		health, err := g.client.Health(ctx)
		if err != nil {
			return err
		}
		table.Instance, table.Replaces = health.Instance, &health.Revision
		err = g.client.SetTable(ctx, table)
		var answered *egressapi.Error
		// Another came first, or the gateway started again.
		if !errors.As(err, &answered) || answered.Status != http.StatusPreconditionFailed && answered.Status != http.StatusConflict {
			return err
		}
	}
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
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	return g.bridged(g.linux.Put(ctx, filepath.Base(path), content))
}

// take removes the file at path, from garam's Linux first. One that is
// off has none.
func (g *Gateway) take(ctx context.Context, path string) error {
	if g.linux != "" && g.said(filepath.Base(path)) {
		ctx, cancel := context.WithTimeout(ctx, g.limit)
		defer cancel()
		if err := g.linux.Remove(ctx, filepath.Base(path)); err != nil && !g.linux.Off() {
			return g.bridged(err)
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// bridged is called of a failure to give or take a list, without the
// folder of the bridge, whose path may have a space in it.
func (g *Gateway) bridged(err error) error {
	if err == nil {
		return nil
	}
	return called(errors.New(strings.ReplaceAll(err.Error(), string(g.linux), "…")))
}

// said says whether a file of this name is one that the app gives. Another
// in the copy, such as one of macOS's or of a program that syncs folders,
// garam's Linux never had.
func (g *Gateway) said(name string) bool { return g.linux == "" || bridge.IsGatewayList(name) }

// lost says that file is not in the copy, which then does not say what
// garam's Linux may hold. The folder of a gateway of this PC is its own,
// and one without the file was given no table.
func (g *Gateway) lost(file string) bool {
	if g.linux == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(g.dir, file))
	return errors.Is(err, fs.ErrNotExist)
}

// willHold is willHold of the gateway's folder. A file that is lost stays
// so until a table is taken, since lines alone would say that nothing else
// is held.
func (g *Gateway) willHold(file string, lines []string) error {
	if g.lost(file) {
		return nil
	}
	return willHold(g.dir, file, lines)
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
