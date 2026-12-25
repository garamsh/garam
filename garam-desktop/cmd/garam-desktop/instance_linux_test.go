package main

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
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
	assert.Equal(t, &app.SeatLink{Organization: "acme", Request: "r1"},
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
