//go:build unix

package holder

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// roomy is a program on a disk with free bytes, which the test sets.
func roomy(t *testing.T, free int64) (*program, *atomic.Int64) {
	t.Helper()
	p := programOf(t, func(string, int, *linux) {})
	var has atomic.Int64
	has.Store(free)
	p.Room = func() (int64, error) { return has.Load(), nil }
	p.FullMark = filepath.Join(filepath.Dir(p.logins), "full")
	p.lookRoom = 5 * time.Millisecond
	return p, &has
}

func marked(p *program) bool {
	_, err := os.Stat(p.FullMark)
	return err == nil
}

func TestProgram_EndsTheLinuxBelow5GiBAndStartsItAbove10(t *testing.T) {
	p, free := roomy(t, 5<<30)
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- p.Run(ctx) }()
	require.Eventually(t, func() bool { return len(p.s.said()) == 1 }, soon, time.Millisecond, "5 GiB is room enough")
	assert.False(t, marked(p))

	free.Store(5<<30 - 1)
	require.Eventually(t, func() bool { return marked(p) }, soon, time.Millisecond)
	// More than it ended below, and not yet more than is kept free.
	free.Store(KeptFree)
	time.Sleep(200 * time.Millisecond)
	assert.Len(t, p.starts(), 1)
	assert.True(t, marked(p))

	free.Store(KeptFree + 1)
	require.Eventually(t, func() bool { return len(p.s.said()) == 2 }, soon, time.Millisecond)
	assert.False(t, marked(p))
	assert.Len(t, p.starts(), 2)
	end()
	require.NoError(t, <-over)
}

func TestProgram_StartsNoLinuxWithoutRoomAndEndsWhileItWaits(t *testing.T) {
	for name, of := range map[string]struct {
		free   int64
		before bool
	}{
		"almost full":                  {free: 5<<30 - 1},
		"ended for room by one before": {free: 7 << 30, before: true},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := roomy(t, of.free)
			if of.before {
				require.NoError(t, os.WriteFile(p.FullMark, nil, 0o600))
			}
			ctx, end := context.WithCancel(t.Context())
			defer end()
			over := make(chan error, 1)
			go func() { over <- p.Run(ctx) }()
			require.Eventually(t, func() bool { return marked(p) }, soon, time.Millisecond)
			time.Sleep(100 * time.Millisecond)
			assert.Empty(t, p.starts())
			end()
			require.NoError(t, <-over)
			assert.True(t, marked(p), "the next holder waits too")
		})
	}
}
