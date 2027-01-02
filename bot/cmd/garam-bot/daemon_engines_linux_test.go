package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/engines"
)

// fetchedClaude stands for Claude Code as a maker serves it: it says whether the folder the sandbox
// names holds a login, and answers a task. Where it can write the file it runs from, it says so.
const fetchedClaude = `#!/bin/sh
case "$*" in
--help) echo "Usage: claude"; exit 0 ;;
--version) echo "9.9.9 (Claude Code)"; exit 0 ;;
*"auth status"*)
	if [ -s "$CLAUDE_SECURESTORAGE_CONFIG_DIR/.credentials.json" ]; then
		echo '{"loggedIn":true,"authMethod":"claude.ai","email":"owner@example.test","orgId":"org","subscriptionType":"max"}'
	else
		echo '{"loggedIn":false}'
	fi
	exit 0 ;;
esac
cat >/dev/null
said="the fetched engine at $0"
if (: >>"$0") 2>/dev/null; then said="$said, which it can write"; fi
echo "{\"type\":\"assistant\",\"message\":{\"content\":[{\"type\":\"text\",\"text\":\"$said\"}]}}"
echo "{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"result\":\"$said\"}"
`

// A daemon given a folder for engines serves them, fetches one when the place's owner asks, and a Bot
// runs on it in the host sandbox, which it cannot write (garam ADR-0502).
func TestRunDaemon_FetchesAnEngineABotThenRunsOn(t *testing.T) {
	adapter := filepath.Join(t.TempDir(), "claude-adapter")
	built, err := exec.Command("go", "build", "-o", adapter, "../claude-adapter").CombinedOutput()
	require.NoError(t, err, "%s", built)
	needsHostSandbox(t, sandboxed(v1alpha1.PlacePC, adapter))

	maker := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(fetchedClaude))
	}))
	t.Cleanup(maker.Close)
	sum := sha256.Sum256([]byte(fetchedClaude))
	list := engines.List{Engines: []engines.Engine{{
		Name: "claude-code", Version: "9.9.9", Maker: "A maker", License: "A license", Terms: "https://example.test/terms",
		Programs: map[string]string{"claude": "claude"},
		Platforms: map[string][]engines.Piece{runtime.GOARCH: {{
			URL: maker.URL + "/claude", Size: int64(len(fetchedClaude)),
			Digest: "sha256:" + hex.EncodeToString(sum[:]), Unpack: engines.UnpackFile, To: "claude",
		}}},
	}}}

	// The host child and the runners are this binary.
	t.Setenv(runAsBinaryEnv, "1")
	var folder, state string
	call := serveCalls(t, func(cfg *daemonConfig) {
		cfg.sandbox.entrypoint, cfg.sandbox.acpEntrypoint = adapter, adapter
		folder, state = filepath.Join(filepath.Dir(cfg.options.StateDir), "engines"), cfg.options.StateDir
		cfg.sandbox.enginesDir, cfg.sandbox.engineList, cfg.sandbox.engineClient = folder, &list, maker.Client()
	})
	engine := func() v1alpha1.Engine {
		status, body := call(http.MethodGet, "/engines", "")
		require.Equal(t, http.StatusOK, status, body)
		var listed v1alpha1.List[v1alpha1.Engine]
		require.NoError(t, json.Unmarshal([]byte(body), &listed), body)
		require.Len(t, listed.Items, 1, body)
		return listed.Items[0]
	}
	want := v1alpha1.Engine{
		Harness: "claude-code", Version: "9.9.9", DownloadBytes: int64(len(fetchedClaude)),
		Maker: "A maker", License: "A license", Terms: "https://example.test/terms", Sources: []string{maker.Listener.Addr().String()},
	}
	assert.Equal(t, want, engine(), "nothing is fetched before it is asked for")
	assert.NoDirExists(t, folder)
	status, body := call(http.MethodPost, "/engines/codex/download", "")
	assert.Equal(t, http.StatusNotFound, status, body)

	status, body = call(http.MethodPost, "/engines/claude-code/download", "")
	require.Equal(t, http.StatusOK, status, body)
	require.Eventually(t, func() bool { return engine().Installed == "9.9.9" }, 30*time.Second, 10*time.Millisecond)

	// The owner's login, as a sign-in would have left it.
	status, body = call(http.MethodGet, "/accounts/claude-code", "")
	require.Equal(t, http.StatusOK, status, body)
	login := filepath.Join(state, "logins", "claude-code", "default", "login")
	require.NoError(t, os.MkdirAll(login, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(login, ".credentials.json"), []byte(`{"claudeAiOauth":{}}`), 0o600))

	status, body = call(http.MethodPut, "/objects/WorkspaceClass/standard", `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"host-sandbox","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`)
	require.Less(t, status, http.StatusBadRequest, body)
	status, body = call(http.MethodPut, "/objects/Bot/ada", `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","auth":"subscription"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`)
	require.Less(t, status, http.StatusBadRequest, body)
	status, body = call(http.MethodPut, "/objects/Bot/ada/messages/m", `{"content":"hello"}`)
	require.Less(t, status, http.StatusBadRequest, body)
	var m v1alpha1.Message
	deadline := time.Now().Add(90 * time.Second)
	for m.State != v1alpha1.MessageDone && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		_, body = call(http.MethodGet, "/objects/Bot/ada/messages/m", "")
		require.NoError(t, json.Unmarshal([]byte(body), &m), body)
	}
	require.Equal(t, v1alpha1.MessageDone, m.State, body)
	assert.Equal(t, "the fetched engine at /.garam/engines/claude", m.Result)
}
