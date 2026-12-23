package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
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
	cfg.apiSocket = filepath.Join(root, "api", "d.sock")
	cfg.hostDir = filepath.Join(root, "host")
	cfg.sandbox.runtimeDir = filepath.Join(root, "sb")
	cfg.options.StateDir = filepath.Join(root, "state")
	cfg.options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	change(&cfg)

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
	if why := hostSandboxMissing(sandboxed(v1alpha1.PlacePC, adapter).sandbox); why != "" {
		t.Skip("this host cannot run the host sandbox: " + why)
	}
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
	if why := hostSandboxMissing(sandboxed(v1alpha1.PlacePC, adapter).sandbox); why != "" {
		t.Skip("this host cannot run the host sandbox: " + why)
	}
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
