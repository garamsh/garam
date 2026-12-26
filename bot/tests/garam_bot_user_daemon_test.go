//go:build linux

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGaramBotDaemon_RunsAsThePersonInTheirOwnFolders runs the built daemon as a person's own service
// does (ADR 0100): with only HOME and the XDG folders set, its state is in $XDG_STATE_HOME/garam-bot
// and its socket in $XDG_RUNTIME_DIR/garam-bot, each folder this account's alone, and a Bot whose
// class names the host sandbox has its workspace there, where this computer can run bubblewrap.
func TestGaramBotDaemon_RunsAsThePersonInTheirOwnFolders(t *testing.T) {
	binary := buildGaramBotBinary(t)
	// A socket's path is bounded near 100 bytes, which a short temporary folder passes.
	directory, err := os.MkdirTemp("", "gbu")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(directory)) })
	home, runtime, declarations := filepath.Join(directory, "home"), filepath.Join(directory, "run"), filepath.Join(directory, "decl")
	for _, dir := range []string{home, runtime, declarations} {
		require.NoError(t, os.Mkdir(dir, 0o700))
	}
	adapter := filepath.Join(directory, "adapter")
	require.NoError(t, os.WriteFile(adapter, []byte("#!/bin/sh\nexec sleep 600\n"), 0o700)) //nolint:gosec // G306: an executable the sandbox starts
	for name, manifest := range map[string]string{
		"class.yaml": "apiVersion: bot.garam.sh/v1alpha1\nkind: WorkspaceClass\nmetadata: {name: standard}\n" +
			"spec: {provider: host-sandbox, resources: {cpu: '1', memory: 1Gi, disk: 1Gi}}\n",
		"ada.yaml": "apiVersion: bot.garam.sh/v1alpha1\nkind: Bot\nmetadata: {name: ada, namespace: default}\n" +
			"spec:\n  persona: {role: Writer}\n  agent: {harness: claude-code, auth: subscription}\n" +
			"  workspaces: [{name: main, template: {class: standard, lifetime: Bot}}]\n",
		"bea.yaml": "apiVersion: bot.garam.sh/v1alpha1\nkind: Bot\nmetadata: {name: bea, namespace: default}\n" +
			"spec:\n  persona: {role: Writer}\n  agent: {harness: opencode, model: ollama/x}\n" +
			"  workspaces: [{name: main, template: {class: standard, lifetime: Bot}}]\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(declarations, name), []byte(manifest), 0o600))
	}

	var output bytes.Buffer
	daemon := exec.Command(binary, "daemon", "--declarations-dir", declarations, "--bindings-dir", filepath.Join(directory, "bindings"),
		"--sandbox-entrypoint", adapter, "--sandbox-acp-entrypoint", adapter)
	daemon.Env = append(os.Environ(), "HOME="+home, "XDG_RUNTIME_DIR="+runtime, "XDG_STATE_HOME=", "GARAM_BOT_DAEMON_SOCKET=",
		"CLAUDE_CONFIG_DIR=", "CODEX_HOME=")
	daemon.Stdout, daemon.Stderr = &output, &output
	daemon.WaitDelay = 5 * time.Second
	require.NoError(t, daemon.Start())
	t.Cleanup(func() {
		_ = daemon.Process.Kill()
		_ = daemon.Wait()
		if t.Failed() {
			t.Log(output.String())
		}
	})

	socket := filepath.Join(runtime, "garam-bot", "api.sock")
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	get := func(path string) (string, error) {
		response, err := client.Get("http://localhost/daemon/v1alpha1" + path)
		if err != nil {
			return "", err
		}
		defer func() { _ = response.Body.Close() }()
		data, err := io.ReadAll(response.Body)
		return string(data), err
	}
	// The place names its providers once the daemon has started them, which is after it answers.
	sandbox := ""
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		var place struct {
			Providers []struct {
				Name    string `json:"name"`
				Message string `json:"message"`
			} `json:"providers"`
		}
		body, err := get("/place")
		if !assert.NoError(c, err) || !assert.NoError(c, json.Unmarshal([]byte(body), &place)) {
			return
		}
		sandbox = ""
		for _, p := range place.Providers {
			if p.Name == "host-sandbox" {
				sandbox = "linked"
				if p.Message != "" {
					sandbox = p.Message
				}
			}
		}
		assert.NotEmpty(c, sandbox, "a PC's daemon names the host sandbox, linked or not")
	}, 20*time.Second, 50*time.Millisecond)

	for path, want := range map[string]os.FileMode{
		filepath.Join(runtime, "garam-bot"): 0o700,
		socket:                              0o600,
		filepath.Join(home, ".local", "state", "garam-bot"): 0o700,
	} {
		info, err := os.Stat(path)
		require.NoError(t, err, path)
		assert.Equal(t, want, info.Mode().Perm(), path)
	}

	if sandbox != "linked" {
		t.Skip("this computer cannot run the host sandbox, so no Bot's workspace is made here: " + sandbox)
	}
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		body, err := get("/workspaces")
		if assert.NoError(c, err) {
			assert.True(c, strings.Contains(body, `"bea`), "bea's workspace is made in the host sandbox: %s", body)
		}
		// This home has no Claude Code and no login of it, so ada waits, and its status says for what.
		body, err = get("/objects/Bot/ada")
		if assert.NoError(c, err) {
			assert.Regexp(c, `"message":"(the engine is not installed on this PC|auth expired, the account needs a new sign-in)"`, body)
		}
	}, 30*time.Second, 100*time.Millisecond)
}
