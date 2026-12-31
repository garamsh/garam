package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/launch"
	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

func TestPlaces_AreThoseTheProgramsUse(t *testing.T) {
	home := func() (string, error) { return "/home/a", nil }
	tests := []struct {
		name        string
		env         map[string]string
		home        func() (string, error)
		app, daemon string
		own         bool
	}{
		{"unset", nil, home, "/home/a/.local/share/garam/desktop", "/home/a/.local/state/garam-bot", true},
		{"set", map[string]string{"XDG_DATA_HOME": "/d", "XDG_STATE_HOME": "/s"}, home, "/d/garam/desktop", "/s/garam-bot", true},
		{"relative", map[string]string{"XDG_DATA_HOME": "d", "XDG_STATE_HOME": "s"}, home, "/home/a/.local/share/garam/desktop", "/home/a/.local/state/garam-bot", true},
		{"nobody's", nil, func() (string, error) { return "", errors.New("no home") }, "garam/desktop", "garam-bot", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, own := places(func(name string) string { return tt.env[name] }, tt.home)
			assert.Equal(t, tt.app, got.AppData)
			assert.Equal(t, tt.daemon, got.DaemonData)
			assert.Equal(t, tt.own, own)
		})
	}
}

func TestVerb_StatePrintsWhatTheAppReads(t *testing.T) {
	dir := t.TempDir()
	places := launch.SystemPlaces(filepath.Join(dir, "share"), filepath.Join(dir, "state"))
	places.Package = filepath.Join(dir, "lib")
	versionstest.Write(t, places.Package, versionstest.Manifest("1.0.0"), "", nil)
	var out bytes.Buffer
	require.NoError(t, verb(launch.NewLauncher(places, launch.Linux{}, time.Now), []string{"state"}, &out))
	assert.JSONEq(t, `{"allowed":true,"folder":"`+places.Versions+`","package":"1.0.0","systemPart":1,
		"app":{"on":"","highest":"","current":"","next":"1.0.0","refused":[],"undone":""},
		"daemon":{"on":"","highest":"","current":"","next":"1.0.0","refused":[],"undone":""}}`, out.String())
}

func TestPick(t *testing.T) {
	dir := t.TempDir()
	places := launch.SystemPlaces(filepath.Join(dir, "share"), filepath.Join(dir, "state"))
	places.Package = filepath.Join(dir, "lib")
	versionstest.Write(t, places.Package, versionstest.Manifest("1.0.0"), "", nil)
	l := launch.NewLauncher(places, launch.Linux{}, time.Now)
	runner := filepath.Join(dir, "runner")
	require.NoError(t, os.MkdirAll(runner, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(runner, "version"), []byte("9.9.9\n"), 0o600))

	tests := []struct {
		name string
		args []string
		own  bool
		// picked says that a version was picked, whose run is watched.
		picked bool
	}{
		{name: "the app", args: []string{"garam-desktop"}, own: true, picked: true},
		{name: "the app as root", args: []string{"garam-desktop"}},
		{name: "the app asked for its version", args: []string{"garam-desktop", "--version"}, own: true},
		{name: "the unit's daemon", args: []string{"garam-bot", "daemon", "--state-dir=" + places.DaemonData}, own: true, picked: true},
		{name: "the same in two arguments", args: []string{"garam-bot", "daemon", "--state-dir", places.DaemonData}, own: true, picked: true},
		{name: "a daemon of another folder", args: []string{"garam-bot", "daemon", "--state-dir=/tmp/x"}, own: true},
		{name: "a command", args: []string{"garam-bot", "status"}, own: true},
		{name: "a command that names a daemon's flag", args: []string{"garam-bot", "admit", "--state-dir=" + places.DaemonData}, own: true},
		{name: "nothing", args: []string{"garam-bot"}, own: true},
		{name: "a runner of a version that is not there", args: []string{"garam-bot", "workspace-runner", "--dir", runner}, own: true},
		{name: "a keeper of a version that is not there", args: []string{"garam-desktop", "egress-keeper", "--dir", runner}, own: true},
		{name: "a keeper of none that is named", args: []string{"garam-desktop", "egress-keeper", "--dir=" + dir}, own: true},
		{name: "a runner of none that is named", args: []string{"garam-bot", "workspace-runner", "--dir", dir}, own: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pick(l, tt.args[0], tt.args, places, tt.own)
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(places.Package, tt.args[0]), got.Path)
			assert.Equal(t, tt.picked, len(got.Env) > 0)
			assert.NoError(t, os.RemoveAll(filepath.Join(places.State, "running")))
		})
	}

	t.Run("the package's, where the state cannot be kept", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(places.State))
		require.NoError(t, os.WriteFile(places.State, nil, 0o600))
		got, err := pick(l, "garam-desktop", []string{"garam-desktop"}, places, true)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(places.Package, "garam-desktop"), got.Path)
		assert.Empty(t, got.Env)
	})
}

func TestTellBefore_WritesOverThePairAndLeavesItOpen(t *testing.T) {
	read, write, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = read.Close() }()
	tellBefore(strconv.Itoa(int(write.Fd())))
	_, err = write.WriteString("and on")
	require.NoError(t, err)
	require.NoError(t, write.Close())
	said, err := io.ReadAll(read)
	require.NoError(t, err)
	assert.Equal(t, `{"begins":true}`+"\nand on", string(said))
	tellBefore("")
	tellBefore("987654")
}

func TestMay_StartsOnlyWhatTheProgramItselfIsAndNoAppAsRoot(t *testing.T) {
	tests := []struct {
		called, file string
		euid         int
		starts       bool
	}{
		{versions.App, "garam-desktop", 1000, true},
		{versions.App, "garam-desktop", 0, false},
		{versions.App, "garam-bot", 1000, false},
		{versions.App, "garam-bot", 0, false},
		{versions.Daemon, "garam-bot", 1000, true},
		{versions.Daemon, "garam-bot", 0, true},
		{versions.Daemon, "garam-desktop", 0, false},
		{versions.Daemon, "garam-big", 0, false},
	}
	for _, tt := range tests {
		err := may(tt.called, "/usr/bin/"+tt.file, tt.euid)

		assert.Equal(t, tt.starts, err == nil, "%s called as %s by %d: %v", tt.file, tt.called, tt.euid, err)
	}
}

// Under each name the test binary is another program, so none starts: the
// two that pick a version refuse it, and any other name takes only the
// launcher's own verbs.
func TestRun_StartsNothingUnderABorrowedName(t *testing.T) {
	for _, name := range []string{versions.App, versions.Daemon, "garam-big"} {
		require.Error(t, run(name, []string{name, "isolation-on"}), name)
	}
}
