package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/launched"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
)

func onBus(t *testing.T) *dbus.Conn {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestHandOver_ALaterLaunchHandsItsCommandLineToTheFirst(t *testing.T) {
	secretservicetest.Bus(t)
	first, second := &app.Links{}, &app.Links{}

	handed, err := handOver(onBus(t), first, []string{"garam-desktop"}, time.Second)
	require.NoError(t, err)
	require.False(t, handed)

	handed, err = handOver(onBus(t), second, []string{"garam-desktop", "garam://inbox/seat/acme/r1"}, time.Second)
	require.NoError(t, err)
	assert.True(t, handed)
	assert.Equal(t, &app.Link{Screen: app.LinkSeat, Organization: "acme", Request: "r1"},
		app.NewLinkService(first).Take(t.Context()))
	assert.Nil(t, app.NewLinkService(second).Take(t.Context()))
}

func TestHandOver_TheNameOfAnAppThatEndedIsTaken(t *testing.T) {
	secretservicetest.Bus(t)
	ended := onBus(t)
	_, err := handOver(ended, &app.Links{}, nil, time.Second)
	require.NoError(t, err)
	require.NoError(t, ended.Close())

	handed, err := handOver(onBus(t), &app.Links{}, nil, time.Second)
	require.NoError(t, err)
	assert.False(t, handed)
}

func TestHandOver_ABusThatRefusesTheNameStartsTheApp(t *testing.T) {
	secretservicetest.BusRefusing(t, instanceName)

	handed, err := handOver(onBus(t), &app.Links{}, nil, time.Second)

	require.NoError(t, err)
	assert.False(t, handed)
}

// watched is a run that the launcher watches in the folder it answers.
func watched(t *testing.T) (*launched.Run, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GARAM_LAUNCH_RUN", dir)
	t.Setenv("GARAM_LAUNCH_TRIAL", "600")
	return launched.FromEnvironment(), dir
}

func TestOnlyApp_AWatchedLaunchThatHandsOverTellsTheLauncherThatItEnds(t *testing.T) {
	secretservicetest.Bus(t)
	run, dir := watched(t)
	handed, err := onlyApp(run, &app.Links{}, nil)
	require.NoError(t, err)
	require.False(t, handed)
	assert.NoFileExists(t, filepath.Join(dir, "ended"), "it goes on")

	run, dir = watched(t)
	handed, err = onlyApp(run, &app.Links{}, nil)
	require.NoError(t, err)
	require.True(t, handed)
	said, err := os.ReadFile(filepath.Join(dir, "ended")) //nolint:gosec // the test's
	require.NoError(t, err)
	assert.Equal(t, "0", string(said))
}

// TestOnlyApp_OneThatJoinsNeverBecomesTheApp holds that a launch beside
// one that has only begun waits for it to take the name.
func TestOnlyApp_OneThatJoinsNeverBecomesTheApp(t *testing.T) {
	secretservicetest.Bus(t)
	t.Setenv("GARAM_LAUNCH_JOINS", "1")
	run := launched.FromEnvironment()
	first := &app.Links{}
	conn := onBus(t)
	taken := make(chan error, 1)
	time.AfterFunc(300*time.Millisecond, func() {
		handed, err := handOver(conn, first, nil, time.Second)
		if handed {
			err = errors.New("the one that joins took the name")
		}
		taken <- err
	})
	handed, err := onlyApp(run, &app.Links{}, []string{"garam-desktop", "garam://inbox/seat/acme/r1"})
	require.NoError(t, err)
	assert.True(t, handed)
	require.NoError(t, <-taken)
	assert.NotNil(t, app.NewLinkService(first).Take(t.Context()))
}

func TestJoin_SaysThatNoneAnswers(t *testing.T) {
	secretservicetest.Bus(t)
	assert.ErrorContains(t, join(onBus(t), nil, 200*time.Millisecond), "did not answer")
}

// hung owns the name and never answers, as a stopped app does.
type hung struct{ release chan struct{} }

func (h hung) Launched([]string) *dbus.Error {
	<-h.release
	return nil
}

func TestHandOver_AnAppThatDoesNotAnswerEndsTheLaunchInTime(t *testing.T) {
	secretservicetest.Bus(t)
	stuck := onBus(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	require.NoError(t, stuck.Export(hung{release}, instancePath, instanceName))
	_, err := stuck.RequestName(instanceName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		handed, err := handOver(onBus(t), &app.Links{}, nil, 200*time.Millisecond)
		assert.False(t, handed)
		done <- err
	}()
	select {
	case err := <-done:
		assert.ErrorContains(t, err, "did not answer")
	case <-time.After(10 * time.Second):
		t.Fatal("the launch waits on an app that does not answer")
	}
}

func TestQueue_AnAppThatFollowsIsTheOneOnceTheAppBeforeEnds(t *testing.T) {
	secretservicetest.Bus(t)
	before, conn := &app.Links{}, onBus(t)
	_, err := handOver(conn, before, nil, time.Second)
	require.NoError(t, err)
	after := &app.Links{}
	queue(onBus(t), after)

	address := []string{"garam-desktop", "garam://inbox/seat/acme/r1"}
	handed, err := handOver(onBus(t), &app.Links{}, address, time.Second)
	require.NoError(t, err)
	require.True(t, handed)
	assert.NotNil(t, app.NewLinkService(before).Take(t.Context()), "the app before is still the one")

	require.NoError(t, conn.Close())
	handed, err = handOver(onBus(t), &app.Links{}, address, time.Second)
	require.NoError(t, err)
	assert.True(t, handed, "no other launch gets the name in between")
	assert.NotNil(t, app.NewLinkService(after).Take(t.Context()))
}
