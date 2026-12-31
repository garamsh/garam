//go:build unix

package holder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAway_IsSeenAndNotGuessed(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Applications")
	bundle := filepath.Join(folder, "garam.app")
	require.NoError(t, os.MkdirAll(bundle, 0o700))
	trash, deleted, moved, unknown := "/Users/a/.Trash/garam.app/x", "", "/Users/a/Desktop/garam.app/x", errors.New("no")
	app := func(now string, err error) App {
		return App{bundle: bundle, now: func() (string, error) { return now, err }}
	}
	assert.False(t, app(trash, nil).away(), "another is in its place, as after an update")
	require.NoError(t, os.Remove(bundle))
	assert.True(t, app(trash, nil).away())
	assert.True(t, app("/Volumes/b/.Trashes/501/garam.app/x", nil).away())
	assert.True(t, app(deleted, fs.ErrNotExist).away())
	assert.False(t, app(moved, nil).away(), "the person moved it")
	assert.False(t, app("", unknown).away())
	require.NoError(t, os.Remove(folder))
	assert.False(t, app(deleted, fs.ErrNotExist).away(), "a disk that was taken out")
}

func TestWaitRemoved_CountsFromTheStartEachTimeTheAppMayBeThere(t *testing.T) {
	folder := t.TempDir()
	bundle := filepath.Join(folder, "garam.app")
	a := App{bundle: bundle, now: func() (string, error) { return "", fs.ErrNotExist }, look: 5 * time.Millisecond, removedFor: 300 * time.Millisecond}
	removed := make(chan error, 1)
	go func() { removed <- a.WaitRemoved(t.Context()) }()
	time.Sleep(150 * time.Millisecond)
	require.NoError(t, os.Mkdir(bundle, 0o700))
	time.Sleep(200 * time.Millisecond)
	select {
	case err := <-removed:
		require.Fail(t, "an update counts as a removal", err)
	default:
	}
	at := time.Now()
	require.NoError(t, os.Remove(bundle))
	require.NoError(t, <-removed)
	assert.GreaterOrEqual(t, time.Since(at), 295*time.Millisecond)

	ctx, cancel := context.WithCancel(t.Context())
	require.NoError(t, os.Mkdir(bundle, 0o700))
	cancel()
	assert.ErrorIs(t, a.WaitRemoved(ctx), context.Canceled)
}
