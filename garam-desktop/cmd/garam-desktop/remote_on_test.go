//go:build garam_remote

package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/session"
)

// The parts of a build with the switch start, take a change of account
// and a sign-out, and end with the app. Remote use is off, so neither the
// keyring nor garam is reached.
func TestNewRemoteUse_RunsWithTheAppAndAsksNothingWhileOff(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	signedIn := account.New(session.New(account.App, "http://127.0.0.1:1", filepath.Join(dir, "credentials"), nil))

	use := newRemoteUse(remoteGiven{
		db: db, daemon: place.New(nil), signedIn: signedIn, speech: app.NewSpeech(nil, ""),
		send: func(app.Notification) error { return nil },
	})

	runs, ok := use.runs.(*remoteRuns)
	require.True(t, ok)
	require.NotNil(t, use.screen, "the app registers the screen beside what runs")
	ctx, cancel := context.WithCancel(t.Context())
	require.NoError(t, runs.ServiceStartup(ctx, application.ServiceOptions{}))
	use.changed()
	assert.NoError(t, use.left(t.Context()))
	cancel()
	require.NoError(t, runs.ServiceShutdown())
}
