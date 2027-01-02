//go:build linux

package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/browserpin"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/screen"
)

// answering is a browser with no tab, which answers each command.
const answering = `#!/bin/bash
while IFS= read -r -d '' m <&3; do
	id=${m#*\"id\":}
	printf '{"id":%s,"result":{"targetInfos":[]}}\0' "${id%%[,\}]*}" >&4
done
`

// heldBrowsers is a launcher whose browsers run on in runners of their own, which a stand-in for systemctl starts,
// and a start of one of build for ada.
func heldBrowsers(t *testing.T) (l *browserLauncher, start func(build string, changes ...func(*hostworkspace.BrowserSpec)) *hostworkspace.HeldBrowser) {
	t.Helper()
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	needsHostSandbox(t, cfg)
	// The path of a socket is short.
	dir, err := os.MkdirTemp("", "held")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	cfg.sandbox.runnerUnit, cfg.sandbox.runnersDir = "garam-bot-runner@.service", filepath.Join(dir, "r")
	cfg.options.Logger = slog.New(slog.DiscardHandler)
	self, err := os.Executable()
	require.NoError(t, err)
	for name, content := range map[string]string{
		"chrome": answering,
		// It is asked "--user restart -- garam-bot-runner@<id>.service".
		"systemctl": "#!/bin/sh\nid=${4#*@}\nsetsid " + self + " " + runnerCommand + " --dir " + cfg.sandbox.runnersDir + "/${id%.service} >/dev/null 2>&1 &\n",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "bin"), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "bin", name), []byte(content), 0o700)) //nolint:gosec // it is run
	}
	t.Setenv("PATH", filepath.Join(dir, "bin")+":"+os.Getenv("PATH"))
	l = newBrowserLauncher(cfg)

	return l, func(build string, changes ...func(*hostworkspace.BrowserSpec)) *hostworkspace.HeldBrowser {
		sandbox, err := hostworkspace.NewSandbox(hostworkspace.SandboxConfig{Bwrap: cfg.sandbox.bwrap, HelperArgs: []string{guestCommand}})
		require.NoError(t, err)
		spec := hostworkspace.BrowserSpec{Executable: filepath.Join(dir, "bin", "chrome"), Profile: t.TempDir(), Downloads: t.TempDir(), Hosts: []string{"allowed.test"},
			Turns: hostworkspace.TurnDir(cfg.options.StateDir, "u-1")}
		for _, change := range changes {
			change(&spec)
		}
		label, err := json.Marshal(browserLabel{browserOwner: browserOwner{Bot: "ada", UID: "u-1"}, Build: build})
		require.NoError(t, err)
		held, err := l.runners(sandbox).StartBrowser(t.Context(), digest("u-1"), spec, label)
		require.NoError(t, err)
		t.Cleanup(func() { _ = held.Close() })

		return held
	}
}

// pinned has l hold a pin of version whose build is installed.
func pinned(t *testing.T, l *browserLauncher, cfg browserConfig, version string) {
	t.Helper()
	keptPin(t, cfg, version)
	armored, err := os.ReadFile(cfg.keysFile)
	require.NoError(t, err)
	keys, err := browserpin.Keys(armored)
	require.NoError(t, err)
	build := browserpin.BinaryPath(cfg.dir, version)
	require.NoError(t, os.MkdirAll(filepath.Dir(build), 0o700))
	require.NoError(t, os.WriteFile(build, nil, 0o600))
	l.pin.Store(browserpin.New(browserpin.Options{Dir: cfg.dir, Keys: keys}))
}

func over(held *hostworkspace.HeldBrowser) func() bool {
	return func() bool {
		select {
		case <-held.Done():
			return true
		default:
			return false
		}
	}
}

func TestBrowserLauncher_ABrowserThatIsLeftIsTheNextDaemonsAndHoldsItsBuild(t *testing.T) {
	l, start := heldBrowsers(t)
	held := start("1.0.0.1")
	client, err := screen.NewBrowser(t.Context(), held, held.Hosts())
	require.NoError(t, err)
	l.target(held, client, "1.0.0.1").(screen.Outliving).Leave()

	next := newBrowserLauncher(l.cfg)
	running := next.Running(t.Context())
	require.Len(t, running, 1)
	t.Cleanup(running[0].End)
	assert.Equal(t, "ada", running[0].Bot)
	assert.Equal(t, "u-1", running[0].UID)
	assert.Equal(t, []string{"allowed.test"}, running[0].Hosts)
	assert.True(t, next.InUse("1.0.0.1"), "its build is not to be removed")
	target, err := running[0].Take(t.Context())
	require.NoError(t, err)
	assert.False(t, target.(screen.Outliving).Outdated())

	require.NoError(t, target.Close())
	require.Eventually(t, func() bool { return !next.InUse("1.0.0.1") }, 10*time.Second, 5*time.Millisecond)
	assert.Empty(t, newBrowserLauncher(l.cfg).Running(t.Context()))
	assert.Empty(t, launcherOf(browserConfig{}).Running(t.Context()), "a browser with no runner ends with its daemon")
}

// TestHeldTarget_SaysInTheTurnFolderThatAPersonHoldsItUntilItCloses holds that a browser target is one the
// person's hold reaches the proxy of.
func TestHeldTarget_SaysInTheTurnFolderThatAPersonHoldsItUntilItCloses(t *testing.T) {
	l, start := heldBrowsers(t)
	held := start("1.0.0.1")
	client, err := screen.NewBrowser(t.Context(), held, held.Hosts())
	require.NoError(t, err)
	target := l.target(held, client, "1.0.0.1")
	file := filepath.Join(hostworkspace.TurnDir(l.cfg.options.StateDir, "u-1"), "person.json")

	require.NoError(t, target.HandedTo(time.Now().Add(time.Minute)))
	require.FileExists(t, file)
	assert.Error(t, target.Shows("github.com"), "no task has a turn")
	require.NoError(t, target.Close())
	assert.NoFileExists(t, file)
}

// One that a program before turns started holds no turn.
func TestBrowserLauncher_ABrowserThatHoldsNothingToTurnsIsNotTakenOver(t *testing.T) {
	l, start := heldBrowsers(t)
	held := start("1.0.0.1", func(spec *hostworkspace.BrowserSpec) { spec.Turns = "" })
	held.Leave()

	assert.Empty(t, newBrowserLauncher(l.cfg).Running(t.Context()))
}

func TestHeldTarget_ClosesWhereTheNextDaemonTakesItNotOver(t *testing.T) {
	l, start := heldBrowsers(t)
	l.cfg.sandbox.daemonUnitFile = filepath.Join(t.TempDir(), "earlier.service")
	require.NoError(t, os.WriteFile(l.cfg.sandbox.daemonUnitFile, []byte("[Service]\nExecStart=/usr/bin/garam-bot daemon\n"), 0o600))
	held := start("1.0.0.1")
	client, err := screen.NewBrowser(t.Context(), held, held.Hosts())
	require.NoError(t, err)
	l.target(held, client, "1.0.0.1").(screen.Outliving).Leave()
	assert.Eventually(t, over(held), 10*time.Second, 5*time.Millisecond)
	assert.Empty(t, newBrowserLauncher(l.cfg).Running(t.Context()))
}

func TestHeldTarget_IsOutdatedByANewerProgramOrBuild(t *testing.T) {
	l, start := heldBrowsers(t)
	target := l.target(start("1.0.0.2"), nil, "1.0.0.2").(screen.Outliving)
	assert.False(t, target.Outdated(), "no pin is read")

	cfg := browserConfig{keysFile: filepath.Join(t.TempDir(), "keys.asc"), dir: t.TempDir()}
	for _, c := range []struct {
		pin      string
		outdated bool
	}{{"1.0.0.2", false}, {"1.0.0.3", true}} {
		t.Run(c.pin, func(t *testing.T) {
			pinned(t, l, cfg, c.pin)
			assert.Equal(t, c.outdated, target.Outdated())
		})
	}

	l.pin.Store(nil)
	was := version
	t.Cleanup(func() { version = was })
	version = was + "-next"
	assert.True(t, target.Outdated())
}

// A browser the daemon runs itself is told of a person at it too, and its end ends the hold.
func TestLocalTarget_SaysInTheTurnFolderThatAPersonHoldsItUntilItCloses(t *testing.T) {
	_, start := heldBrowsers(t)
	held := start("1.0.0.1")
	client, err := screen.NewBrowser(t.Context(), held, held.Hosts())
	require.NoError(t, err)
	turns := t.TempDir()
	target := localTarget{Browser: client, turnHeld: turnHeld{turns: turns}}
	file := filepath.Join(turns, "person.json")

	require.NoError(t, target.HandedTo(time.Now().Add(time.Minute)))
	require.FileExists(t, file)
	assert.Error(t, target.Shows("github.com"), "no task has a turn")
	require.NoError(t, target.Close())
	assert.NoFileExists(t, file)
}

// A browser that an earlier program runs goes by its own bot's turn alone, so no chat drives it (SCREEN-13).
func TestHeldTarget_AChatDrivesNoBrowserThatCannotFollowIt(t *testing.T) {
	state := t.TempDir()
	own := turnHeld{state: state}.turnOf("bot")
	target := heldTarget{turnHeld: turnHeld{turns: own, state: state}, held: &hostworkspace.HeldBrowser{}}

	require.ErrorIs(t, target.DrivenBy(screen.Turn{UID: "chat", Task: "c"}), hostworkspace.ErrBrowserUpdating)
	require.NoError(t, target.DrivenBy(screen.Turn{UID: "bot", Task: "a"}), "control")

	_, start := heldBrowsers(t)
	assert.True(t, start("1.0.0.1").Follows(), "one started now follows")
}
