package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// This file is the app's side of garam's Linux on a Mac (ADR-0477). It is
// built on every system, so that it is tried where no Mac is.

// linuxMemory is the memory a PC needs to hold garam's Linux.
const linuxMemory = 8 << 30

// whyNoLinux says why a Mac of this processor, memory and macOS holds
// none, and is empty where it does. A version that cannot be read is not
// held to be too old: the machine says so itself where it is.
func whyNoLinux(arch string, memory uint64, version string) app.NoBots {
	switch {
	case arch != "arm64":
		return app.NoBotsChip
	case memory < linuxMemory:
		return app.NoBotsMemory
	case olderMac(version):
		return app.NoBotsOldSystem
	}
	return ""
}

// oldestMac is the oldest macOS whose Virtualization.framework runs it.
const oldestMac = 14

// olderMac says whether version is below that.
func olderMac(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n < oldestMac
}

// whyNoWindows says why a Windows PC of this processor and memory, of
// an app that has the holder's program or not, holds none, and is empty
// where it does. The programs' image is made for x86-64 alone
// (ADR-0507).
func whyNoWindows(arch string, memory uint64, holder bool) app.NoBots {
	switch {
	case !holder:
		return app.NoBotsNotYet
	case arch != "amd64":
		return app.NoBotsChip
	case memory < linuxMemory:
		return app.NoBotsMemory
	}
	return ""
}

// mac is what a Mac gives the app of garam's Linux, or a Windows PC.
type mac struct {
	at folders.Linux
	// releases is the address of the release storage.
	releases string
	item     linuxsetup.Item
	open     func(context.Context) error
	is       func(pid int) bool
	key      interface{ Remove() error }
	old      func() bool
	// check and distributions are a Windows PC's (linuxsetup.Setup), and
	// nil on a Mac.
	check         func(context.Context) error
	distributions linuxsetup.Distributions
	// settings opens the system's settings at the login items.
	settings func() error
	// free is the free space where the disks lie.
	free func() (int64, error)
}

// macLinux is garam's Linux as the app holds it.
type macLinux struct {
	folder  bridge.Folder
	program *linuxsetup.Program
	setup   *linuxsetup.Setup
	egress  app.EgressLinux
	// follower follows the gateway of the Linux.
	follower *egress.Linux
	log      *slog.Logger
	settings func() error
}

// newMacLinux is garam's Linux of m, with the app's side of its gateway in
// the folder gateway. Nothing is started by it.
func newMacLinux(m mac, gateway string, log *slog.Logger) (*macLinux, error) {
	folder := bridge.Folder(m.at.Bridge)
	program := &linuxsetup.Program{Folder: folder, Said: m.at.Why(), Open: m.open, Is: m.is}
	files := linuxsetup.Files{Folder: folder, Disks: m.at.Disks, Systems: m.at.Systems, Programs: m.at.Programs, Key: m.key, Distributions: m.distributions}
	l := &macLinux{folder: folder, program: program, log: log, settings: m.settings, setup: &linuxsetup.Setup{
		Systems: update.Linux{
			Systems:  update.NewLinuxSystems(m.releases+"/linux-system", update.PackagesKey(), m.at.Systems, app.Version),
			Programs: update.NewLinuxPrograms(m.releases, update.PackagesKey(), m.at.Programs, app.Version),
		},
		Holding: program,
		Login:   &linuxsetup.Login{Item: m.item, Off: m.at.LoginOff()},
		Files:   files,
		OldMac:  m.old,
		Check:   m.check,
		Free:    m.free,
		Log:     log,
	}}
	// The bridge's sockets lie in it, and the app's token broker.
	for _, dir := range []string{m.at.Disks, m.at.Bridge} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	// The app's copy of what it gave the gateway names sites and addresses.
	// It is made anew, empty, for a Linux that is set up next.
	l.setup.Files.Forget = func() error {
		if err := os.RemoveAll(gateway); err != nil {
			return err
		}
		_, err := egress.NewLinux(gateway, folder, log)
		return err
	}
	follower, err := egress.NewLinux(gateway, folder, log)
	if err != nil {
		return nil, err
	}
	l.follower = follower
	l.egress = app.EgressLinux{Folder: folder, Holds: l.holds}
	return l, nil
}

// joinLinux is garam's Linux of this Mac, with the app's daemon client
// joined to it. It is nil where this PC holds none, with why and the
// system's version. Taking back what was revoked ends with ctx.
func joinLinux(ctx context.Context, hubPath string) (*macLinux, app.NoBots, string) {
	m, why, version, err := thisMac(ctx)
	if why != "" || err != nil {
		if err != nil {
			slog.Error("whether this Mac holds garam's Linux is not known", "error", err)
			why = app.NoBotsNotYet
		}
		return nil, why, version
	}
	sources, err := app.UpdateSourcesFromEnvironment(os.Getenv)
	if err != nil {
		// The app says what is wrong with the address where it checks for
		// updates.
		sources.Releases = app.DefaultReleasesURL
	}
	m.releases = sources.Releases
	l, err := newMacLinux(m, linuxGatewayDir(hubPath), slog.Default().With("component", "garam-linux"))
	if err != nil {
		slog.Error("garam's Linux is not joined", "error", err)
		return nil, app.NoBotsNotYet, version
	}
	l.dial()
	l.takesBack(ctx)
	return l, app.NoBotsNotSetUp, version
}

// takesBack has the Linux ended where what was revoked cannot be taken
// back from it.
func (l *macLinux) takesBack(ctx context.Context) {
	taking := app.NewTakingBack(ctx, func(ctx context.Context) error { return l.egress.TakeBack(ctx) }, l.restart, l.setup.SetStuck, l.log)
	l.egress.NotTakenBack = taking.Failed
}

// botsOf are the bots that what is pending of deleted ones is asked of.
func botsOf(local *place.Client, linux *macLinux) interface {
	Bots(ctx context.Context) ([]place.Bot, error)
} {
	if linux == nil {
		return local
	}
	return app.LinuxBots{Daemon: local, Gone: linux.gone}
}

// appsHeld says whether the bots' app connections are to be bound now,
// and is nil where they always are.
func appsHeld(linux *macLinux) func() bool {
	if linux == nil {
		return nil
	}
	return linux.SetUp
}

// SetUp implements app.LinuxSeen: the work disk is there from the first
// start of the Linux until all of it is removed. One that cannot be
// looked at counts as there.
func (l *macLinux) SetUp() bool {
	_, err := os.Lstat(l.setup.Files.Work())
	return !errors.Is(err, fs.ErrNotExist)
}

// holds says whether a Linux of this Mac may hold anything. A removal
// that has not ended may have left a disk or a holder.
func (l *macLinux) holds() bool { return l.SetUp() || l.There() }

// There implements app.LinuxSeen.
func (l *macLinux) There() bool { return l.program.There() }

// Answers implements app.LinuxSeen.
func (l *macLinux) Answers(ctx context.Context) bool { return l.program.Answers(ctx) }

// gone says that no Linux is there to ask about bots.
func (l *macLinux) gone() bool { return !l.SetUp() }

// dial has the app's daemon client reach the daemon of the Linux.
func (l *macLinux) dial() { place.Reach(l.folder.DialDaemon) }

// start goes on with a removal that did not end, and else starts one that
// was set up, which also brings a newer system. It does nothing on a Mac
// that has none: a person asks for the first.
func (l *macLinux) start(ctx context.Context) {
	go l.setup.Resume(ctx)
	if l.SetUp() {
		l.setup.SetUp(ctx)
	}
}

// endsAsked bounds how long the app's end waits to say so to a holder
// that has not said which process it is.
const endsAsked = 2 * time.Second

// quit ends the Linux as the app ends for good (ADR-0477 decision 28). It
// tells the holder and does not wait for it: the holder ends the Linux in
// order by itself.
func (l *macLinux) quit() {
	l.setup.Cancel()
	if err := l.program.Tell(endsAsked); err != nil {
		l.log.Warn("garam's Linux was not told to end", "error", err)
	}
}

// restart ends the Linux, and starts a new one where this Mac still has
// one set up: it holds nothing of the one before. It never sets one up.
func (l *macLinux) restart(ctx context.Context) error {
	if err := l.program.Stop(ctx); err != nil {
		return err
	}
	if ctx.Err() == nil && l.SetUp() {
		l.setup.SetUp(ctx)
	}
	return nil
}

// linuxGateway follows the gateway of garam's Linux while the bots are
// there, in place of an egress.Runner. The Linux ends apart from it.
type linuxGateway struct {
	here  *app.LinuxHere
	linux *egress.Linux
	// broker is the socket the app answers for its token broker at.
	broker string
}

var _ laterKeeper = (*linuxGateway)(nil)

// Keep implements gatewayKeeper.
func (g *linuxGateway) Keep(ctx context.Context, up func(context.Context, bool)) {
	came := false
	for g.here.Await(ctx, true) == nil {
		while, cancel := context.WithCancel(ctx)
		go func() {
			if g.here.Await(while, false) == nil {
				cancel()
			}
		}()
		g.linux.Keep(while, func(_ context.Context, again bool) {
			// With the app's context: the token broker that up starts lives on
			// it, through a Linux that is removed and set up again.
			up(ctx, again || came)
			came = true
		})
		cancel()
	}
}

// Await implements laterKeeper.
func (g *linuxGateway) Await(ctx context.Context) error { return g.here.Await(ctx, true) }

// TokenBroker implements gatewayKeeper.
func (g *linuxGateway) TokenBroker() string { return g.broker }

// Synced implements gatewayKeeper: the bots of the Linux come to its
// gateway by themselves.
func (g *linuxGateway) Synced(bool) error { return nil }

// End implements gatewayKeeper.
func (g *linuxGateway) End() error { return nil }

// Leave implements gatewayKeeper.
func (g *linuxGateway) Leave() error { return nil }

// linuxGatewayDir is the app's copy of what it gave the gateway of
// garam's Linux, beside the hub's database.
func linuxGatewayDir(hubPath string) string {
	return filepath.Join(filepath.Dir(hubPath), "linux-egress")
}
