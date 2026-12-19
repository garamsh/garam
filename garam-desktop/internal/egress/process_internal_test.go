package egress

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindBeside_TakesThePackagesProgramBeforeOneBesideTheApp(t *testing.T) {
	root := t.TempDir()
	self := filepath.Join(root, "usr", "bin", "garam-desktop")
	installed := filepath.Join(root, "usr", "lib", "garam", Binary)
	beside := filepath.Join(root, "usr", "bin", Binary)
	_, ok := findBeside(self)
	assert.False(t, ok, "no program is there")

	require.NoError(t, os.MkdirAll(filepath.Dir(beside), 0o755))
	require.NoError(t, os.WriteFile(beside, nil, 0o755))
	found, ok := findBeside(self)
	require.True(t, ok)
	assert.Equal(t, beside, found)

	require.NoError(t, os.MkdirAll(filepath.Dir(installed), 0o755))
	require.NoError(t, os.WriteFile(installed, nil, 0o755))
	found, ok = findBeside(self)
	require.True(t, ok)
	assert.Equal(t, installed, found)
}

// fakeGatewayEnv makes the test binary act as the gateway: it answers
// every request on the control socket its --control names, and exits
// after the lifetime the variable holds.
const fakeGatewayEnv = "EGRESS_FAKE_GATEWAY_LIFETIME"

func TestMain(m *testing.M) {
	if lifetime := os.Getenv(fakeGatewayEnv); lifetime != "" {
		d, _ := time.ParseDuration(lifetime)
		var control string
		for i, a := range os.Args {
			if a == "--control" && i+1 < len(os.Args) {
				control = os.Args[i+1]
			}
		}
		_ = os.Remove(control)
		l, err := net.Listen("unix", control)
		if err != nil {
			os.Exit(2)
		}
		go func() {
			_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }))
		}()
		time.Sleep(d)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestProcessKeep_StartsTheGatewayAgainWhenItExits(t *testing.T) {
	t.Setenv(fakeGatewayEnv, "500ms")
	restartAfter, restartMax = 10*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { restartAfter, restartMax = time.Second, time.Minute })
	self, err := os.Executable()
	require.NoError(t, err)
	dir, err := os.MkdirTemp("", "egk")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	p := NewProcess(self, dir, slog.New(slog.DiscardHandler))

	ctx, cancel := context.WithCancel(context.Background())
	var starts, again atomic.Int32
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		p.Keep(ctx, func(_ context.Context, restarted bool) {
			starts.Add(1)
			if restarted {
				again.Add(1)
				cancel()
			}
		})
	}()
	select {
	case <-finished:
	case <-time.After(20 * time.Second):
		t.Fatal("Keep did not start the gateway again")
	}
	assert.GreaterOrEqual(t, starts.Load(), int32(2))
	assert.Equal(t, int32(1), again.Load())
}

func TestProcessKeep_StopsWithTheContextWhereTheGatewayCannotStart(t *testing.T) {
	restartAfter, restartMax = 10*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { restartAfter, restartMax = time.Second, time.Minute })
	p := NewProcess(filepath.Join(t.TempDir(), "missing"), t.TempDir(), slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		p.Keep(ctx, func(context.Context, bool) { t.Error("up called for a gateway that never ran") })
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("Keep outlived its context")
	}
}
