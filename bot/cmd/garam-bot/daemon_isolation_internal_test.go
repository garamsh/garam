package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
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
	assert.False(t, opts.IsolationRefused, "control: it fetches no engine")

	cfg.sandbox.enginesDir = filepath.Join(t.TempDir(), "engines")
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.True(t, opts.IsolationRefused)
}

func TestDaemonOptions_TheHostSandboxSharesADataVolumeWhereItHasLoginFolders(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	needsHostSandbox(t, cfg)
	cfg.options.StateDir = filepath.Join(t.TempDir(), "state")
	cfg.loginsDir = ""

	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Empty(t, opts.SharingProvider)

	cfg.loginsDir = filepath.Join(t.TempDir(), "logins")
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.Equal(t, hostProvider, opts.SharingProvider)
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

// The mark that keeps a Bot isolated ends what already runs for it with no sandbox: the daemon's answer, the
// round that asks it and the provider, together.
func TestHoldIsolation_EndsARunWithNoSandboxOnceItsBotIsMarkedToRequireOne(t *testing.T) {
	// Not below /tmp, which a workspace has its own of.
	bin, err := os.MkdirTemp("/var/tmp", "hw-adapter-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(bin)) })
	entrypoint := filepath.Join(bin, "claude-adapter")
	require.NoError(t, os.WriteFile(entrypoint, []byte("#!/bin/sh\nexec sleep 300\n"), 0o700))
	cfg := sandboxed(v1alpha1.PlacePC, entrypoint)
	needsHostSandbox(t, cfg)
	// A socket's path is short: the test's own temporary directory may be too long for one.
	runtimeDir, err := os.MkdirTemp("", "iso")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(runtimeDir)) })
	cfg.sandbox.runtimeDir, cfg.sandbox.personHome = runtimeDir, t.TempDir()
	dir := t.TempDir()
	cfg.options.StateDir, cfg.options.Logger = filepath.Join(dir, "state"), slog.New(slog.DiscardHandler)
	cfg.options.DeclarationsDir, cfg.options.BindingsDir = filepath.Join(dir, "declarations"), filepath.Join(dir, "bindings")
	cfg.options.Unisolates, cfg.options.HostProvider = func(string) bool { return true }, hostProvider
	cfg.options.WorkspaceProviders = map[string]map[string]string{hostProvider: hostImages()}
	linked, closeAll, err := linkHostSandbox(cfg, "pc")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, closeAll()) })
	svc, err := daemon.NewService(cfg.options)
	require.NoError(t, err)
	putAda := func(meta string) {
		t.Helper()
		_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
			`"metadata":{"name":"ada"`+meta+`},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","auth":"apiKey"},`+
			`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), daemon.Precondition{})
		require.NoError(t, err)
	}
	_, _, err = svc.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"`+hostProvider+`","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), daemon.Precondition{})
	require.NoError(t, err)
	putAda("")
	bot, ok, err := svc.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, bot.Unisolated, "control")
	provider := linked.Provider
	_, _, err = provider.Create(t.Context(), "open", workspace.Spec{Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, Labels: map[string]string{
		hostworkspace.LabelBotUID: bot.UID, hostworkspace.LabelUnisolated: "true",
	}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Delete(context.Background(), "open") })
	phase := func() workspace.Phase {
		ws, err := provider.Get(t.Context(), "open")
		require.NoError(t, err)

		return ws.Status.Phase
	}
	require.Eventually(t, func() bool { return phase() == workspace.PhaseRunning }, 20*time.Second, 10*time.Millisecond)
	runs := openRunsOf([]daemon.WorkspaceProvider{linked})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		holdIsolation(ctx, []daemon.WorkspaceProvider{linked}, svc.Unisolated, 10*time.Millisecond, cfg.options.Logger)
	}()
	defer func() {
		cancel()
		<-done
	}()
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, workspace.PhaseRunning, phase(), "control: it runs on while nothing marks its Bot")

	putAda(`,"annotations":{"` + v1alpha1.SandboxAnnotation + `":"true"}`)

	require.Eventually(t, func() bool { return phase() == workspace.PhaseStopped }, 20*time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool { return !runs[0].RunsOpen(bot.UID) }, 20*time.Second, 10*time.Millisecond)
}
