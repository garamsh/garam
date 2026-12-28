package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestDaemonOptions_ReadsWhatItsOwnerTurnedOffOnlyInAPersonsOwnService(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	needsHostSandbox(t, cfg)
	cfg.options.StateDir = filepath.Join(t.TempDir(), "state")

	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Nil(t, opts.Unisolates, "a daemon that is no one's own service reads no entry")

	cfg.sandbox.personHome = t.TempDir()
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.NotNil(t, opts.Unisolates, "control: a person's own service")
	assert.Equal(t, hostProvider, opts.HostProvider)

	cfg.sandbox.developerMode = true
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.Nil(t, opts.Unisolates, "developer mode")
}

// isolating is a provider that hands on what it is told to keep.
type isolating struct {
	workspace.Provider
	told chan func(string) bool
}

func (p isolating) Isolate(keep func(string) bool) error {
	select {
	case p.told <- keep:
	default:
	}

	return nil
}

func TestHoldIsolation_TellsEveryProviderThatRunsOneWithNoSandbox(t *testing.T) {
	with := isolating{told: make(chan func(string) bool, 1)}
	beside := isolating{told: make(chan func(string) bool, 1)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		holdIsolation(ctx, []daemon.WorkspaceProvider{{Provider: with, Isolated: beside}},
			func(uid string) bool { return uid == "open" }, time.Millisecond, slog.New(slog.DiscardHandler))
	}()
	defer func() {
		cancel()
		<-done
	}()

	for name, p := range map[string]isolating{"the provider": with, "the one beside it": beside} {
		select {
		case keep := <-p.told:
			assert.True(t, keep("open"), name)
			assert.False(t, keep("isolated"), name)
		case <-time.After(5 * time.Second):
			t.Fatal(name + " was told nothing")
		}
	}
}
