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

// held is what the program's mark says is stopped.
func held(p *program) [2]bool {
	bots, linux := Stopped(p.FullMark)
	return [2]bool{bots, linux}
}

var (
	none     = [2]bool{false, false}
	theBots  = [2]bool{true, false}
	theLinux = [2]bool{true, true}
)

func TestProgram_StopsTheBotsBelow5GiBAndTheLinuxBelow2AndStartsThemAbove10(t *testing.T) {
	p, free := roomy(t, 5<<30)
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- p.Run(ctx) }()
	require.Eventually(t, func() bool { return len(p.s.said()) == 1 }, soon, time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, none, held(p), "5 GiB is room enough")

	free.Store(5<<30 - 1)
	require.Eventually(t, func() bool { return held(p) == theBots }, soon, time.Millisecond)
	// More than they were stopped below, and not yet more than is kept free.
	free.Store(KeptFree)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, theBots, held(p))
	free.Store(2 << 30)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, theBots, held(p))
	assert.Len(t, p.starts(), 1, "the Linux stays up")
	free.Store(KeptFree + 1)
	require.Eventually(t, func() bool { return held(p) == none }, soon, time.Millisecond)
	assert.Len(t, p.starts(), 1)

	free.Store(2<<30 - 1)
	require.Eventually(t, func() bool { return held(p) == theLinux }, soon, time.Millisecond)
	free.Store(KeptFree)
	time.Sleep(200 * time.Millisecond)
	assert.Len(t, p.starts(), 1)
	assert.Equal(t, theLinux, held(p))

	free.Store(KeptFree + 1)
	require.Eventually(t, func() bool { return len(p.s.said()) == 2 }, soon, time.Millisecond)
	assert.Equal(t, none, held(p))
	assert.Len(t, p.starts(), 2)
	end()
	require.NoError(t, <-over)
}

func TestProgram_StartsNoLinuxWithoutRoomAndEndsWhileItWaits(t *testing.T) {
	for name, of := range map[string]struct {
		free   int64
		before bool
	}{
		"almost full":                  {free: 2<<30 - 1},
		"ended for room by one before": {free: 7 << 30, before: true},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := roomy(t, of.free)
			if of.before {
				require.NoError(t, os.WriteFile(p.FullMark, []byte(linuxOff), 0o600))
			}
			ctx, end := context.WithCancel(t.Context())
			defer end()
			over := make(chan error, 1)
			go func() { over <- p.Run(ctx) }()
			require.Eventually(t, func() bool { return held(p) == theLinux }, soon, time.Millisecond)
			time.Sleep(100 * time.Millisecond)
			assert.Empty(t, p.starts())
			end()
			require.NoError(t, <-over)
			assert.Equal(t, theLinux, held(p), "the next holder waits too")
		})
	}
}

func TestProgram_StartsTheLinuxWithItsBotsStoppedWhereOnlyTheyAreToBe(t *testing.T) {
	p, _ := roomy(t, 3<<30)
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- p.Run(ctx) }()
	require.Eventually(t, func() bool { return len(p.s.said()) == 1 }, soon, time.Millisecond)
	assert.Equal(t, theBots, held(p))
	end()
	require.NoError(t, <-over)
}
