package claudeadapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAfterRenewal_EndsARunOnceNoLoginIsRenewed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(loginDirVariable, dir)
	lock := filepath.Join(dir, renewalLock)
	dated := func(age time.Duration) {
		require.NoError(t, os.MkdirAll(lock, 0o700))
		at := time.Now().Add(-age)
		require.NoError(t, os.Chtimes(lock, at, at))
	}
	stopped := func() context.Context {
		ctx, stop := context.WithCancel(t.Context())
		run, release := afterRenewal(ctx)
		t.Cleanup(release)
		require.NoError(t, run.Err())
		stop()
		return run
	}
	ends := func(run context.Context) func() bool { return func() bool { return run.Err() != nil } }

	require.Eventually(t, ends(stopped()), 5*time.Second, time.Millisecond, "no login is renewed")
	dated(renewalStale)
	require.Eventually(t, ends(stopped()), 5*time.Second, time.Millisecond, "the lock was left behind")
	dated(-time.Minute)
	require.Eventually(t, ends(stopped()), 5*time.Second, time.Millisecond, "a Bot dated the lock ahead")
	dated(0)
	run := stopped()
	require.Never(t, ends(run), 100*time.Millisecond, 5*time.Millisecond)
	require.NoError(t, os.Remove(lock))
	require.Eventually(t, ends(run), 5*time.Second, time.Millisecond)
	assert.False(t, renewing(""), "a place that keeps no login")
}
