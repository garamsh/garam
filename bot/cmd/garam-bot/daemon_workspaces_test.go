package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/pkg/containerworkspace"
)

func TestWorkspacesOf_RefusesSomeOfTheContainerProvidersFlags(t *testing.T) {
	images := map[string]string{"claude-code": fixtureImage}
	for name, cfg := range map[string]daemonConfig{
		"the engine alone": {containerHost: "unix:///engine.sock"},
		"no engine":        {helperImage: fixtureImage, workspaceImages: images},
		"no image":         {containerHost: "unix:///engine.sock", helperImage: fixtureImage},
	} {
		_, _, _, err := workspacesOf(t.Context(), cfg, "place")
		assert.ErrorContains(t, err, "are set together", name)
	}
	_, _, _, err := workspacesOf(t.Context(), daemonConfig{workspaceNetwork: true}, "place")
	assert.ErrorContains(t, err, "--workspace-network needs", "a network with no workspaces")
	// The control: with none of them the daemon links no provider.
	provider, closeProvider, _, err := workspacesOf(t.Context(), daemonConfig{}, "place")
	require.NoError(t, err)
	assert.Empty(t, provider)
	assert.NoError(t, closeProvider())
}

func TestWorkspacesOf_TakesAClaudeFolderAtAPCAlone(t *testing.T) {
	cfg := daemonConfig{userLoginDir: "/var/lib/login", containerHost: "unix:///engine.sock", helperImage: fixtureImage,
		workspaceImages: map[string]string{"claude-code": fixtureImage}}
	cfg.sandbox.off = true
	cfg.options.Logger = slog.New(slog.DiscardHandler)
	cfg.options.Kind = "cloud"
	_, _, _, err := workspacesOf(t.Context(), cfg, "place")
	assert.ErrorContains(t, err, "pc's alone")

	// The control: at a PC the container provider is linked, and it is given no folder.
	cfg.options.Kind = "pc"
	provider, closeProvider, _, err := workspacesOf(t.Context(), cfg, "place")
	require.NoError(t, err)
	assert.Len(t, provider, 1)
	assert.NoError(t, closeProvider())
}

// A container's filter does not know the addresses of a PC around this Linux.
func TestWorkspacesOf_LinksNoContainerProviderInALinuxOfGaramsOwn(t *testing.T) {
	cfg := daemonConfig{containerHost: "unix:///engine.sock", helperImage: fixtureImage, workspaceImages: map[string]string{"claude-code": fixtureImage}}
	cfg.options.Logger = slog.New(slog.DiscardHandler)
	t.Setenv(pcaddress.Variable, "/run/garam-pc/pc-addresses")
	_, _, _, err := workspacesOf(t.Context(), cfg, "place")
	require.ErrorContains(t, err, "a Linux of garam's own")

	require.NoError(t, os.Unsetenv(pcaddress.Variable))
	provider, closeProvider, _, err := workspacesOf(t.Context(), cfg, "place")
	require.NoError(t, err, "the control")
	assert.Len(t, provider, 1)
	assert.NoError(t, closeProvider())
}

func TestWorkspacesOf_StopsAnOffPlacesHoldersOnceItsEngineAnswers(t *testing.T) {
	var lists atomic.Int32
	var stopped atomic.Bool
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.52")
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			// The engine is not up at the first asking.
			if lists.Add(1) == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, `[{"Id":"holder","Names":["/garam-place-ws.net"]}]`)
		case strings.HasSuffix(r.URL.Path, "/containers/holder/stop"):
			stopped.Store(true)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(engine.Close)
	cfg := daemonConfig{containerHost: "tcp://" + engine.Listener.Addr().String(), helperImage: fixtureImage, workspaceImages: map[string]string{"claude-code": fixtureImage}}
	cfg.options.Logger = slog.New(slog.DiscardHandler)

	_, closeProvider, _, err := workspacesOf(t.Context(), cfg, "place")
	require.NoError(t, err)
	t.Cleanup(func() { _ = closeProvider() })

	assert.Eventually(t, stopped.Load, 10*time.Second, 10*time.Millisecond)
}

func TestWorkspacesOf_LinksAProviderWithNoNetworkBesideOneWhoseNetworkIsOn(t *testing.T) {
	cfg := daemonConfig{
		containerHost: "unix:///engine.sock", helperImage: fixtureImage,
		workspaceImages: map[string]string{"claude-code": fixtureImage},
	}
	cfg.options.Logger = slog.New(slog.DiscardHandler)
	off, closeOff, _, err := workspacesOf(t.Context(), cfg, "place")
	require.NoError(t, err)
	require.Len(t, off, 1)
	assert.Nil(t, off[0].Isolated, "a place with no network has the one provider")
	require.NoError(t, closeOff())

	cfg.workspaceNetwork = true
	on, closeOn, _, err := workspacesOf(t.Context(), cfg, "place")
	require.NoError(t, err)
	require.Len(t, on, 1)
	assert.NotNil(t, on[0].Isolated, "a Bot that declares no egress has its workspace from it")
	caps, err := on[0].Isolated.Capabilities(t.Context())
	require.NoError(t, err)
	assert.False(t, caps.PublicNetwork, "the provider beside the one whose network is on has no network")
	assert.NoError(t, closeOn())
}

func TestCheckUserLoginDir_NeedsNothingForTheAccountsFolder(t *testing.T) {
	cfg := daemonConfig{claudeAccountsDir: "/var/lib/claude-accounts"}
	cfg.options.Kind = "pc"
	assert.NoError(t, checkUserLoginDir(cfg), "--claude-accounts-dir needs no --user-login-dir (bot ADR 0077)")
}

func TestCheckClaudeAccountsDir_MakesItPrivateAndRefusesOneOthersCanReachOrALink(t *testing.T) {
	root := t.TempDir()
	made := filepath.Join(root, "made")
	require.NoError(t, checkClaudeAccountsDir(made))
	info, err := os.Stat(made)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	open := filepath.Join(root, "open")
	require.NoError(t, os.Mkdir(open, 0o755))
	require.NoError(t, os.Chmod(open, 0o755))
	assert.ErrorContains(t, checkClaudeAccountsDir(open), "make it 0700")

	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(made, link))
	assert.ErrorContains(t, checkClaudeAccountsDir(link), "not a folder")
}

func TestContainerConfig_GivesAContainerWorkspaceNoClaudeFolder(t *testing.T) {
	cfg := daemonConfig{userLoginDir: "/var/lib/login", claudeAccountsDir: "/var/lib/claude-accounts", containerHost: "unix:///x.sock", helperImage: "h", toolSocketDir: "/run/tools"}

	got := containerConfig(cfg, "home", true)
	assert.Equal(t, containerworkspace.Config{Host: "unix:///x.sock", Place: "home", HelperImage: "h", PublicNetwork: true, SocketRoot: "/run/tools"}, got)
}
