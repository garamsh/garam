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
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/pkexec"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/session"
)

// parted records what the app has remote use do.
type parted struct {
	remote.Service
	changed, discarded int
}

func (p *parted) AccountChanged() { p.changed++ }

func (p *parted) Discard(context.Context) error {
	p.discarded++
	return nil
}

// A change of account ends the connection, and a sign-out deletes what is
// kept for the account.
func TestRemoteUseOf_EndsTheConnectionAndDeletesTheKeys(t *testing.T) {
	service := &parted{}
	use := remoteUseOf(service)

	use.changed()
	require.NoError(t, use.left(t.Context()))

	assert.Equal(t, []int{1, 1}, []int{service.changed, service.discarded})
}

// Each system asks in its own way, and one that has none gets no remote
// use. A build for Linux holds nothing of the Mac's.
func TestConfirmerOf_AsksByPolkitOnLinuxAndNothingElseInThisBuild(t *testing.T) {
	assert.IsType(t, pkexec.Confirmer{}, confirmerOf("linux", nil))
	assert.Nil(t, confirmerOf("windows", nil))
}

// The parts start, take a change of account and a sign-out, and end with
// the app. Nobody is signed in and remote use is off, so neither the
// keyring nor garam is reached.
func TestNewRemoteUse_RunsWithTheAppAndAsksNothingWhileOff(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	signedIn := account.New(session.New(account.App, "http://127.0.0.1:1", filepath.Join(dir, "credentials"), nil))

	given := remoteGiven{
		db: db, daemon: place.New(nil), signedIn: signedIn, speech: app.NewSpeech(nil, ""),
		send: func(app.Notification) error { return nil },
	}
	for _, goos := range []string{"windows", "darwin"} {
		assert.Equal(t, remoteUse{}, newRemoteUse(goos, given), "%s has no way to ask for the password in this build", goos)
	}
	use := newRemoteUse("linux", given)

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
