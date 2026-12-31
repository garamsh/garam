//go:build unix

package holder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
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
		return App{bundle: bundle, place: func(*os.File) (string, error) { return now, err }}
	}
	assert.False(t, app(trash, nil).away(nil), "another is in its place, as after an update")
	require.NoError(t, os.Remove(bundle))
	assert.True(t, app(trash, nil).away(nil))
	assert.True(t, app("/Volumes/b/.Trashes/501/garam.app/x", nil).away(nil))
	assert.True(t, app(deleted, fs.ErrNotExist).away(nil))
	assert.False(t, app(moved, nil).away(nil), "the person moved it")
	assert.False(t, app("", unknown).away(nil))
	require.NoError(t, os.Remove(folder))
	assert.False(t, app(deleted, fs.ErrNotExist).away(nil), "a disk that was taken out")
}

func TestWaitRemoved_CountsFromTheStartEachTimeTheAppMayBeThere(t *testing.T) {
	folder := t.TempDir()
	bundle := filepath.Join(folder, "garam.app")
	a := App{bundle: bundle, place: func(*os.File) (string, error) { return "", fs.ErrNotExist }, look: 5 * time.Millisecond, removedFor: 300 * time.Millisecond}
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

// The program this process was started from is gone after an update, and
// says nothing of the app that took its place.
func TestWaitRemoved_FollowsTheAppThatAnUpdatePut(t *testing.T) {
	folder := t.TempDir()
	bundle := filepath.Join(folder, "garam.app")
	program := filepath.Join(bundle, "holder")
	put := func(what string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(bundle, 0o700))
		require.NoError(t, os.WriteFile(program, []byte(what), 0o600))
	}
	put("first")
	file, err := os.Open(program) //nolint:gosec // the test's own
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	var now atomic.Pointer[string]
	where := func(at string) { now.Store(&at) }
	where(program)
	a := App{bundle: bundle, program: program, file: file, look: 5 * time.Millisecond, removedFor: 50 * time.Millisecond,
		place: func(f *os.File) (string, error) {
			if what := make([]byte, 6); func() int { n, _ := f.ReadAt(what, 0); return n }() == len("first") {
				return "", fs.ErrNotExist
			}
			return *now.Load(), nil
		}}
	removed := make(chan error, 1)
	go func() { removed <- a.WaitRemoved(t.Context()) }()
	require.NoError(t, os.RemoveAll(bundle))
	put("second")
	time.Sleep(50 * time.Millisecond)
	where("/Users/a/Desktop/garam.app/holder")
	require.NoError(t, os.RemoveAll(bundle))
	select {
	case err := <-removed:
		require.Fail(t, "an app that was moved counts as removed", err)
	case <-time.After(300 * time.Millisecond):
	}
	where("/Users/a/.Trash/garam.app/holder")
	require.NoError(t, <-removed)
}

func TestBundleOf_IsTheAppThatAPersonRemoves(t *testing.T) {
	for program, want := range map[string]string{
		"/Applications/garam.app/Contents/MacOS/holder":                                        "/Applications/garam.app",
		"/Applications/garam.app/Contents/Library/LoginItems/holder.app/Contents/MacOS/holder": "/Applications/garam.app",
		"/Users/a/garam.apps/holder":                                                           "",
		"/usr/local/bin/holder":                                                                "",
	} {
		assert.Equal(t, want, bundleOf(program), program)
	}
}
