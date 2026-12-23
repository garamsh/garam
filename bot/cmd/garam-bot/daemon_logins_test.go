package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
}

func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		files[rel] = string(raw)
		return err
	}))
	return files
}

// claudeRun is what Claude Code keeps of one run of the task id.
func claudeRun(id string) map[string]string {
	dir := "/workspace/tasks/" + id
	return map[string]string{
		"projects/" + hostworkspace.RecordWorkdir(hostworkspace.ClaudeHarness, dir) + "/s.jsonl": `{"cwd":"` + dir + `","said":"` + id + `"}` + "\n",
	}
}

// TestLinkHostSandbox_BringsAPlaceOfBeforeToLoginFolders is a PC whose Bots shared the person's
// ~/.claude and a further account's folder, opened by a daemon with login folders, in the real sandbox.
func TestLinkHostSandbox_BringsAPlaceOfBeforeToLoginFolders(t *testing.T) {
	adapter := anAdapter(t)
	if why := hostSandboxMissing(sandboxed(v1alpha1.PlacePC, adapter).sandbox); why != "" {
		t.Skip("this host cannot run the host sandbox: " + why)
	}
	root := t.TempDir()
	home, state := filepath.Join(root, "home"), filepath.Join(root, "state")
	t.Setenv("HOME", home)
	// The person keeps their folder elsewhere, behind a link.
	own, link, further := filepath.Join(root, "dotfiles", "claude"), filepath.Join(home, ".claude"), filepath.Join(state, claudeAccounts, "0a1b")
	writeTree(t, own, map[string]string{".credentials.json": "own", "projects/-home-sam/s.jsonl": `{"cwd":"/home/sam"}`})
	writeTree(t, own, claudeRun("a1"))
	writeTree(t, own, claudeRun("k1"))
	writeTree(t, further, map[string]string{".credentials.json": "further", "settings.json": "{}"})
	writeTree(t, further, claudeRun("a2"))
	for name, ids := range map[string][]string{"ada": {"a1", "a2"}, "kai": {"k1"}} {
		for _, id := range ids {
			require.NoError(t, bot.NewMessageRecords(filepath.Join(daemon.MessagesDir(state), name)).Create(id, time.Now()))
		}
	}
	require.NoError(t, os.MkdirAll(home, 0o700))
	require.NoError(t, os.Symlink(own, link))
	before := tree(t, own)

	cfg := sandboxed(v1alpha1.PlacePC, adapter)
	cfg.options.StateDir, cfg.userLoginDir, cfg.claudeAccountsDir = state, link, filepath.Dir(further)
	runtime, err := os.MkdirTemp("", "gb")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	cfg.sandbox.runtimeDir, cfg.workspaceNetwork = runtime, true
	open := func(cfg daemonConfig) (daemon.WorkspaceProvider, func() error) {
		opts, err := daemonOptions(cfg)
		require.NoError(t, err)
		cfg.options = opts
		linked, closeAll, err := linkHostSandbox(cfg, "pc")
		require.NoError(t, err)
		return linked, closeAll
	}
	spec := workspace.Spec{Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, Labels: map[string]string{"bot.garam.sh/bot-name": "ada"}}
	earlier, closeEarlier := open(cfg)
	assert.Nil(t, earlier.Logins)
	_, _, err = earlier.Isolated.Create(t.Context(), "gi-ada", spec)
	require.NoError(t, err)
	require.NoError(t, closeEarlier())
	assert.Equal(t, before, tree(t, own))

	cfg.loginsDir = filepath.Join(state, "logins")
	for range 2 {
		linked, closeAll := open(cfg)
		require.NotNil(t, linked.Logins)
		assert.False(t, linked.Loginless)
		for name, of := range map[workspace.Name]string{"gi-ada": "ada", "gb-kai": "kai"} {
			require.Eventually(t, func() bool {
				return linked.Logins.Ready(name, of, hostworkspace.ClaudeHarness, "0a1b") == ""
			}, 20*time.Second, 10*time.Millisecond)
		}
		// The guard has asked nobody whose the login is, and so lets neither provider start on it.
		for name, provider := range map[workspace.Name]workspace.Provider{"gb-new": linked.Provider, "gi-new": linked.Isolated} {
			for account, held := range map[string]bool{"0a1b": true, "": false} {
				runs := spec
				runs.Labels = map[string]string{"bot.garam.sh/bot-name": "ada"}
				if account != "" {
					runs.Labels[hostworkspace.LabelAccount] = account
				}
				_, _, err := provider.Create(t.Context(), name, runs)
				require.NoError(t, err)
				_, err = provider.Start(t.Context(), name)
				require.NoError(t, err)
				var ws workspace.Workspace
				require.Eventually(t, func() bool {
					ws, err = provider.Get(t.Context(), name)
					return err == nil && ws.Status.Phase == workspace.PhaseFailed
				}, 20*time.Second, 10*time.Millisecond, "the test's own binary is no guest helper, so none runs on")
				assert.Equal(t, held, strings.Contains(ws.Status.Reason, "whose the login is"), "%s on %q: %s", name, account, ws.Status.Reason)
				require.NoError(t, provider.Delete(t.Context(), name))
				require.Eventually(t, func() bool {
					_, err := provider.Get(t.Context(), name)
					return errors.Is(err, workspace.ErrNotFound)
				}, 20*time.Second, 10*time.Millisecond)
			}
		}
		require.NoError(t, closeAll())
	}
	assert.Equal(t, before, tree(t, own), "the person's folder is read alone")
	assert.Equal(t, "further", tree(t, cfg.loginsDir)["claude-code/0a1b/login/.credentials.json"], "no one signs in to it anew")
	require.NoDirExists(t, further)
	aside := tree(t, filepath.Join(state, "set-aside", "claude-code", "0a1b"))
	assert.Len(t, aside, 2)

	said := map[string][]string{}
	for path := range tree(t, filepath.Join(state, hostProvider)) {
		if filepath.Base(path) != "s.jsonl" {
			continue
		}
		run := filepath.Base(filepath.Dir(path))
		for _, name := range []string{"gi-ada", "gb-kai"} {
			if in, _ := filepath.Match("*/"+name+"/*/projects/*/s.jsonl", path); in {
				said[name] = append(said[name], run)
			}
		}
	}
	assert.ElementsMatch(t, []string{"-workspace-tasks-a1", "-workspace-tasks-a2"}, said["gi-ada"])
	assert.ElementsMatch(t, []string{"-workspace-tasks-k1"}, said["gb-kai"])
}

func TestLoginFolders_AreThePersonsOwnServicesAndOfASharedPlaceThatRanBotsOnALogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	state := filepath.Join(home, ".local", "state", "garam-bot")
	of := func(change func(*daemonConfig)) string {
		cfg := aPersonsOwnService()
		cfg.options.StateDir = state
		change(&cfg)
		return loginFolders(personsOwn(cfg, os.Getuid())).loginsDir
	}
	logins := filepath.Join(state, "logins")
	shared := func(cfg *daemonConfig) { cfg.socketGroup = 1000 }

	assert.Equal(t, logins, of(func(*daemonConfig) {}))
	assert.Equal(t, logins, of(func(cfg *daemonConfig) { cfg.sandbox.developerMode = true }))
	assert.Equal(t, logins, of(func(cfg *daemonConfig) {
		shared(cfg)
		cfg.loginUIDs, cfg.userLoginDir = []int{4242}, "/srv/claude"
	}), "the owner of the login its Bots ran on can sign in again")
	assert.Equal(t, logins, of(func(cfg *daemonConfig) {
		cfg.admitDir, cfg.loginUIDs, cfg.claudeAccountsDir = "/var/lib/admitted", []int{4242}, "/srv/accounts"
	}))

	for name, change := range map[string]func(*daemonConfig){
		"a shared place that ran no Bot on a login": func(cfg *daemonConfig) { shared(cfg); cfg.loginUIDs = []int{4242} },
		"a login nobody may sign in to":             func(cfg *daemonConfig) { shared(cfg); cfg.userLoginDir = "/srv/claude" },
		"no host sandbox":                           func(cfg *daemonConfig) { cfg.sandbox.off = true },
		"no pc":                                     func(cfg *daemonConfig) { cfg.options.Kind = "cluster"; cfg.loginUIDs = []int{4242} },
		"no state folder":                           func(cfg *daemonConfig) { cfg.options.StateDir = "" },
	} {
		assert.Empty(t, of(change), name)
	}
}

func TestPersonsOwn_HasLoginFoldersThoughAFileHasTheirOldFoldersName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude"), nil, 0o600))
	cfg := aPersonsOwnService()
	cfg.options.StateDir = filepath.Join(home, "state")

	assert.Equal(t, filepath.Join(home, "state", "logins"), loginFolders(personsOwn(cfg, os.Getuid())).loginsDir)
}
