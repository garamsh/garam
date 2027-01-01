package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// serve runs the person's own daemon, changed by change, in a home whose ~/.claude holds a login, and
// answers one GET of its API with the status and the body.
func serve(t *testing.T, change func(*daemonConfig)) func(path string) (int, string) {
	t.Helper()
	call := serveCalls(t, change)
	return func(path string) (int, string) { return call(http.MethodGet, path, "") }
}

// serveCalls is serve for a call of any method, with a JSON body where one is given.
func serveCalls(t *testing.T, change func(*daemonConfig)) func(method, path, body string) (int, string) {
	t.Helper()
	root, err := os.MkdirTemp("", "run")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	t.Setenv("HOME", filepath.Join(root, "home"))
	writeTree(t, filepath.Join(root, "home", ".claude"), map[string]string{".credentials.json": "own"})

	cfg := aPersonsOwnService()
	serveIn(t, root, &cfg)
	change(&cfg)

	return call(t, cfg)
}

// serveIn has cfg keep everything of the daemon's in root.
func serveIn(t *testing.T, root string, cfg *daemonConfig) {
	t.Helper()
	cfg.apiSocket = filepath.Join(root, "api", "d.sock")
	cfg.hostDir = filepath.Join(root, "host")
	cfg.sandbox.runtimeDir = filepath.Join(root, "sb")
	cfg.options.StateDir = filepath.Join(root, "state")
	cfg.options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
}

// call runs the daemon of cfg until the test ends, and answers calls of its API.
func call(t *testing.T, cfg daemonConfig) func(method, path, body string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- runDaemon(ctx, cfg) }()
	t.Cleanup(func() {
		cancel()
		<-ended
	})
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", cfg.apiSocket)
	}}}

	return func(method, path, content string) (status int, body string) {
		t.Helper()
		require.Eventually(t, func() bool {
			request, err := http.NewRequestWithContext(ctx, method, "http://daemon"+v1alpha1.Prefix+path, strings.NewReader(content))
			require.NoError(t, err)
			request.Header.Set("Content-Type", "application/json")
			response, err := client.Do(request)
			if err != nil {
				return false
			}
			defer response.Body.Close()
			raw, err := io.ReadAll(response.Body)
			status, body = response.StatusCode, string(raw)
			return err == nil
		}, 10*time.Second, 10*time.Millisecond, "the daemon serves")
		return status, body
	}
}

// A daemon started with a flag of the developer mode that is gone says that it does nothing (garam
// ADR-0451 decision 26).
func TestRunDaemon_LogsThatAFlagOfTheOldDeveloperModeDoesNothing(t *testing.T) {
	for name, flag := range map[string]func(*daemonConfig){
		"neither":                  func(*daemonConfig) {},
		"--sandbox-developer-mode": func(cfg *daemonConfig) { cfg.oldModeFlag = true },
		"--developer-mode-file":    func(cfg *daemonConfig) { cfg.oldModeFileFlag = "/etc/garam-bot/developer-mode" },
	} {
		t.Run(name, func(t *testing.T) {
			log := &syncBuffer{}
			get := serve(t, func(cfg *daemonConfig) {
				cfg.sandbox.off = true
				flag(cfg)
				cfg.options.Logger = slog.New(slog.NewTextHandler(log, nil))
			})

			status, _ := get("/logins")

			require.Equal(t, http.StatusOK, status)
			assert.Equal(t, name != "neither", strings.Contains(log.String(), "developer mode is gone"))
		})
	}
}

// TestRunDaemon_FillsInThePersonsOwnServiceBeforeItServes holds that runDaemon applies personsOwn: a
// PC's daemon started with no login flag names its own account the login's owner, which its socket
// answers by serving the logins to it and to no one else.
func TestRunDaemon_FillsInThePersonsOwnServiceBeforeItServes(t *testing.T) {
	get := serve(t, func(cfg *daemonConfig) { cfg.sandbox.off = true })
	status, _ := get("/logins")
	assert.Equal(t, http.StatusOK, status, "the daemon's own account is the logins' owner")
	status, _ = get("/accounts/" + hostworkspace.ClaudeHarness)
	assert.Equal(t, http.StatusNotFound, status, "no Bot runs on a login where there is no host sandbox")
}

// TestRunDaemon_KeepsThePersonsOwnServicesLoginsInLoginFolders holds that runDaemon turns the login
// folders on: the login in the person's own ~/.claude is none of the place's, which asks for a sign-in.
func TestRunDaemon_KeepsThePersonsOwnServicesLoginsInLoginFolders(t *testing.T) {
	adapter := anAdapter(t)
	needsHostSandbox(t, sandboxed(v1alpha1.PlacePC, adapter))
	get := serve(t, func(cfg *daemonConfig) {
		cfg.sandbox.entrypoint, cfg.sandbox.acpEntrypoint = adapter, adapter
	})
	status, body := get("/accounts/" + hostworkspace.ClaudeHarness)
	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, `"id":"default"`)
	require.Eventually(t, func() bool {
		_, body := get("/logins/" + hostworkspace.ClaudeHarness)
		var login v1alpha1.Login
		require.NoError(t, json.Unmarshal([]byte(body), &login))
		// The computer the test runs on may have no Claude Code, or one that is too old.
		return slices.Contains([]string{v1alpha1.LoginMissing, v1alpha1.LoginNotInstalled, v1alpha1.LoginUnsupported}, login.State)
	}, 30*time.Second, 10*time.Millisecond, "the login in ~/.claude is none of the place's")
}

// TestRunDaemon_SaysWhyABotWaitsWhereItKeepsNoLogin holds that runDaemon tells the service of a sandbox
// that has no login: a daemon that shares its socket and names no folder of before keeps none.
func TestRunDaemon_SaysWhyABotWaitsWhereItKeepsNoLogin(t *testing.T) {
	adapter := anAdapter(t)
	needsHostSandbox(t, sandboxed(v1alpha1.PlacePC, adapter))
	call := serveCalls(t, func(cfg *daemonConfig) {
		cfg.sandbox.entrypoint, cfg.sandbox.acpEntrypoint = adapter, adapter
		cfg.socketGroup = os.Getgid()
	})
	status, body := call(http.MethodPut, "/objects/Bot/ada", `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`)
	require.Less(t, status, http.StatusBadRequest, body)
	status, body = call(http.MethodPut, "/objects/Bot/ada/messages/m", `{"content":"hello"}`)
	require.Less(t, status, http.StatusBadRequest, body)
	_, body = call(http.MethodGet, "/objects/Bot/ada/messages/m", "")
	var m v1alpha1.Message
	require.NoError(t, json.Unmarshal([]byte(body), &m), body)
	assert.Equal(t, v1alpha1.ReasonModelKeysUnlisted, m.Reason, "no desktop has listed a key yet")
}

// TestRunDaemon_KeepsLoginFoldersAsTheInstalledUnitStartsIt runs the daemon with the flags of the package's
// unit, whose %-names are filled in as systemd fills them for a person.
func TestRunDaemon_KeepsLoginFoldersAsTheInstalledUnitStartsIt(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "packaging", "garam-bot-daemon.service"))
	require.NoError(t, err)
	_, line, ok := strings.Cut(string(unit), "\nExecStart=/usr/bin/garam-bot daemon ")
	require.True(t, ok)
	line, _, _ = strings.Cut(line, "\n")

	root, err := os.MkdirTemp("", "unit")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	writeTree(t, filepath.Join(root, "home", ".claude"), map[string]string{".credentials.json": "own"})
	for _, dir := range []string{"state", "garam-bot"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0o700))
	}
	var args []string
	for _, arg := range strings.Fields(line) {
		if strings.HasPrefix(arg, "$DAEMON_") {
			continue // empty where the person sets none
		}
		args = append(args, strings.NewReplacer("%S", filepath.Join(root, "state"), "%t", root, "/etc/garam-bot", filepath.Join(root, "etc")).Replace(arg))
	}
	require.NotContains(t, strings.Join(args, " "), "%")

	// The unit's flags name the runners' unit: no test asks the person's own service manager of it.
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "systemctl"), []byte("#!/bin/sh\necho 'no service manager here' >&2\nexit 1\n"), 0o700)) //nolint:gosec // it is run
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	var cfg daemonConfig
	command := daemonCommand(&cfg)
	require.NoError(t, command.ParseFlags(args))
	adapter := anAdapter(t)
	// The adapters are where the package installs them.
	cfg.sandbox.entrypoint, cfg.sandbox.acpEntrypoint = adapter, adapter
	cfg.options.Logger = slog.New(slog.DiscardHandler)
	needsHostSandbox(t, cfg)
	status, body := call(t, cfg)(http.MethodGet, "/accounts/"+hostworkspace.ClaudeHarness, "")
	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, `"id":"default"`)
	assert.DirExists(t, filepath.Join(root, "state", "garam-bot", "accounts"))
	// The daemon serves before it has asked its providers, so the place lists none at first.
	place := call(t, cfg)
	require.Eventually(t, func() bool {
		status, body = place(http.MethodGet, "/place", "")
		return status == http.StatusOK && strings.Contains(body, `"name":"`+hostProvider+`"`)
	}, 30*time.Second, 10*time.Millisecond, "the place lists the host sandbox")
	assert.Contains(t, body, `"unlimited":"systemctl --user show`, "the place says why it limits none")
}

// inService are the settings of a unit's [Service] but for those of names.
func inService(t *testing.T, unit string, names ...string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "packaging", unit))
	require.NoError(t, err)
	_, service, ok := strings.Cut(string(raw), "\n[Service]\n")
	require.True(t, ok)
	service, _, _ = strings.Cut(service, "\n[")
	var settings []string
	for line := range strings.Lines(service) {
		name, _, is := strings.Cut(strings.TrimSpace(line), "=")
		if is && !strings.HasPrefix(name, "#") && !slices.Contains(names, name) {
			settings = append(settings, strings.TrimSpace(line))
		}
	}

	return settings
}

// Each Bot's workspace ran in the daemon's unit before it had one of its own, and is held to the same.
func TestUnits_ARunnersHardeningIsTheDaemons(t *testing.T) {
	daemons := inService(t, "garam-bot-daemon.service", "Type", "TimeoutStartSec", "WatchdogSec", "Environment", "EnvironmentFile", "ExecStart",
		"Restart", "RestartSec", "StateDirectory", "StateDirectoryMode", "RuntimeDirectory", "RuntimeDirectoryMode")
	runners := inService(t, "garam-bot-runner@.service", "Type", "Slice", "ExecStart", "Restart", "Delegate")
	// A Bot's browser runs in a runner alone, and confines its processes with this call.
	require.Contains(t, runners, "SystemCallFilter=seccomp", "a Bot's browser would end as it starts")
	assert.Equal(t, daemons, slices.DeleteFunc(runners, func(line string) bool { return line == "SystemCallFilter=seccomp" }))
	assert.Contains(t, inService(t, "garam-bot-runner@.service"), "Delegate=yes", "the runner divides its control group (garam ADR-0469)")
	assert.Contains(t, daemons, "NoNewPrivileges=yes")
	assert.Contains(t, daemons, "KillMode=mixed", "a signal of systemd's to the sandbox would cut a login's renewal")
	assert.Contains(t, daemons, "OOMPolicy=continue", "a build that takes too much memory would end the Bot's runner")
	assert.Contains(t, daemons, "SystemCallFilter=@pkey", "a Bot's browser would end as it starts")
	assert.Contains(t, daemons, fmt.Sprintf("TimeoutStopSec=%.0f", (stopCalls+90*time.Second).Seconds()), "the tool calls in hand, then the engines' end")
	assert.Contains(t, inService(t, "garam-bot-daemon.service"), fmt.Sprintf("TimeoutStartSec=%.0f", startStep.Seconds()))
}

func TestStaysOn_NotWhereTheNextDaemonTakesNoWorkspaceOver(t *testing.T) {
	assert.True(t, staysOn(filepath.Join("..", "..", "packaging", "garam-bot-daemon.service")), "the package's own")
	assert.True(t, staysOn(""), "no unit is known")
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"earlier.service": "[Service]\nExecStart=/usr/bin/garam-bot daemon --api-socket=%t/garam-bot/api.sock\n"})
	assert.False(t, staysOn(filepath.Join(dir, "earlier.service")))
	assert.False(t, staysOn(filepath.Join(dir, "removed.service")))
}

// renewing is a workspace provider an engine of which renews its login until done is closed.
type renewing struct {
	workspace.Provider
	done chan struct{}
}

func (r renewing) Renewed(ctx context.Context) {
	select {
	case <-r.done:
	case <-ctx.Done():
	}
}

func TestAfterRenewals_RunsOnUntilNoEngineRenewsItsLogin(t *testing.T) {
	provider, isolated := renewing{done: make(chan struct{})}, renewing{done: make(chan struct{})}
	signalled, signal := context.WithCancel(t.Context())
	calls := make(chan struct{})
	finish := func(ctx context.Context) {
		left, ok := ctx.Deadline()
		assert.True(t, ok && time.Until(left) <= v1alpha1.ToolCallTimeout, "a call that does not end keeps no daemon")
		<-calls
	}
	ctx, renewed := afterRenewals(signalled, []daemon.WorkspaceProvider{{Provider: provider, Isolated: isolated}, {}}, finish, slog.New(slog.DiscardHandler))
	signal()
	ends := func() bool { return ctx.Err() != nil }
	require.Never(t, ends, 50*time.Millisecond, 5*time.Millisecond)
	close(provider.done)
	require.Never(t, ends, 50*time.Millisecond, 5*time.Millisecond, "the workspaces with no network of the place's are asked too")
	close(isolated.done)
	require.Never(t, ends, 50*time.Millisecond, 5*time.Millisecond, "a tool call is in hand")
	close(calls)
	require.Eventually(t, ends, 5*time.Second, time.Millisecond)
	renewed()
}

// syncBuffer is a buffer the daemon logs to while a test reads it.
type syncBuffer struct {
	mu   sync.Mutex
	held bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.held.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.held.String()
}
