package launched_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/launched"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
	"github.com/garamsh/garam/lib/versions"
)

// start is a run the launcher started in dir, with a tool that writes
// down what it is asked.
func start(t *testing.T, more map[string]string) (r *launched.Run, dir, asked string) {
	t.Helper()
	dir = t.TempDir()
	asked = filepath.Join(dir, "asked")
	tool := filepath.Join(dir, "tool")
	require.NoError(t, os.WriteFile(tool, []byte("#!/bin/sh\necho \"$@\" > \""+asked+"\"\n"), 0o700)) //nolint:gosec // a program
	t.Setenv("GARAM_LAUNCH_RUN", dir)
	t.Setenv("GARAM_LAUNCH_TOOL", tool)
	for name, value := range more {
		t.Setenv(name, value)
	}
	r = launched.FromEnvironment()
	for _, v := range os.Environ() {
		assert.False(t, strings.HasPrefix(v, "GARAM_LAUNCH_"), "what the app starts is given %s", v)
	}
	return r, dir, asked
}

func marks(t *testing.T, dir string) []string {
	t.Helper()
	var left []string
	for _, name := range []string{"ready", "passed", "ended"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			left = append(left, name)
		}
	}
	return left
}

func ready(r *launched.Run) bool {
	select {
	case <-r.Ready():
		return true
	default:
		return false
	}
}

func TestRun_AVersionNeverReadyBeginsOnceThePageIsShownAndPassesAfterItsTime(t *testing.T) {
	r, dir, asked := start(t, map[string]string{"GARAM_LAUNCH_TRIAL": "1"})
	assert.False(t, ready(r))
	assert.Empty(t, marks(t, dir))

	r.Shown()
	assert.True(t, ready(r))
	assert.Equal(t, []string{"ready"}, marks(t, dir))
	r.Shown() // as after the page is loaded again

	require.Eventually(t, func() bool {
		said, _ := os.ReadFile(asked)
		return string(said) == "settle\n"
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, []string{"ready", "passed"}, marks(t, dir))
}

func TestRun_OthersBeginAtOnce(t *testing.T) {
	for name, more := range map[string]map[string]string{
		"passed":             nil,
		"on trial and ready": {"GARAM_LAUNCH_TRIAL": "600", "GARAM_LAUNCH_WAS_READY": "1"},
	} {
		t.Run(name, func(t *testing.T) {
			r, dir, _ := start(t, more)
			assert.True(t, ready(r))
			assert.Empty(t, marks(t, dir), "it is not shown yet")
			r.Shown()
			assert.Equal(t, []string{"ready"}, marks(t, dir))
		})
	}
}

func TestRun_AFirstStartThatCannotBeMarkedDoesNotBegin(t *testing.T) {
	r, dir, _ := start(t, map[string]string{"GARAM_LAUNCH_TRIAL": "600"})
	require.NoError(t, os.Rename(dir, dir+"-gone"))
	r.Shown()
	assert.False(t, ready(r))
	require.NoError(t, os.Rename(dir+"-gone", dir))
	r.Shown()
	assert.True(t, ready(r))
}

func TestRun_NoLauncherNoMarks(t *testing.T) {
	r := launched.FromEnvironment()
	assert.True(t, ready(r))
	r.Shown()
	r.Ends()
	r.GoesOn()
}

func TestRun_AsksTheLauncherOfAnUpdate(t *testing.T) {
	r, dir, _ := start(t, nil)
	answers := func(script string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/bin/sh\n"+script), 0o700)) //nolint:gosec // a program
	}
	answers(`[ "$*" = state ] && echo '{"allowed":true,"folder":"/v","app":{"on":"1.1.0"},"later":1}'`)
	got, err := r.State(t.Context())
	require.NoError(t, err)
	assert.Equal(t, versions.Report{Allowed: true, Folder: "/v", App: versions.PartReport{On: "1.1.0"}}, got)
	answers("echo nothing")
	_, err = r.State(t.Context())
	require.ErrorIs(t, err, launched.ErrLauncher)

	answers(`[ "$*" = "turn-on garam-desktop 1.1.0" ]`)
	require.NoError(t, r.TurnOn(t.Context(), "1.1.0"))
	answers(`[ "$*" = "try-again garam-desktop 1.1.0" ]`)
	require.NoError(t, r.TryAgain(t.Context(), "1.1.0"))
	answers("echo 'it was undone' >&2; exit 1")
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	err = r.TurnOn(t.Context(), "1.1.0")
	require.ErrorIs(t, err, launched.ErrLauncher)
	assert.NotContains(t, err.Error(), "undone", "a person reads it")
	assert.Contains(t, log.String(), "it was undone")
	answers(`[ "$*" = "brought 1.1.0" ]`)
	require.NoError(t, r.Brought(t.Context(), "1.1.0"))

	_, err = launched.FromEnvironment().State(t.Context())
	require.ErrorIs(t, err, launched.ErrNoLauncher)
}

func TestRun_TheEndIsMarkedWithItsTime(t *testing.T) {
	r, dir, _ := start(t, nil)
	r.Ends()
	ran, err := os.ReadFile(filepath.Join(dir, "ended"))
	require.NoError(t, err)
	assert.Equal(t, "0", string(ran))
	r.GoesOn()
	assert.Empty(t, marks(t, dir))
	r.GoesOn()
}

func TestRun_FollowShutdown(t *testing.T) {
	secretservicetest.Bus(t)
	r, dir, _ := start(t, nil)
	conn, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	stranger, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { _ = stranger.Close() })
	_, err = conn.RequestName("org.freedesktop.login1", dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	followed := make(chan error, 1)
	go func() { followed <- r.FollowShutdown(t.Context(), dbus.ConnectSessionBus) }()
	off := func(from *dbus.Conn, off bool) {
		require.NoError(t, from.Emit("/org/freedesktop/login1", "org.freedesktop.login1.Manager.PrepareForShutdown", off))
	}
	require.Eventually(t, func() bool {
		off(conn, true) // until it listens
		return len(marks(t, dir)) == 1
	}, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, []string{"ended"}, marks(t, dir))

	require.Eventually(t, func() bool {
		off(conn, false) // the last of what was sent before may come after the first of these
		return len(marks(t, dir)) == 0
	}, 5*time.Second, 20*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	off(stranger, true)
	select {
	case err := <-followed:
		t.Fatalf("it follows no more: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	assert.Empty(t, marks(t, dir), "another program says nothing for the PC")
}
