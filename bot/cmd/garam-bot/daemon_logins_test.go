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
	needsHostSandbox(t, sandboxed(v1alpha1.PlacePC, adapter))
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
	assert.Nil(t, earlier.Logins, "as a shared place that names no owner")
	_, _, err = earlier.Isolated.Create(t.Context(), "gi-ada", spec)
	require.NoError(t, err)
	require.NoError(t, closeEarlier())
	assert.Equal(t, before, tree(t, own))

	cfg.loginsDir = filepath.Join(state, "logins")
	for range 2 {
		linked, closeAll := open(cfg)
		require.NotNil(t, linked.Logins)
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

// TestLinkHostSandbox_MountsWhatThePlaceKeepsOfEachEngine has a workspace of each engine run in the real
// sandbox on the person's own folder, as every daemon before the login folders ran it, and the same
// installation opened again: with no login folders each finds what it had, and with them none of it but
// its own files, but for opencode on the person's login.
func TestLinkHostSandbox_MountsWhatThePlaceKeepsOfEachEngine(t *testing.T) {
	folders := map[string]struct{ dir, login, conversation string }{
		hostworkspace.ClaudeHarness: {".claude", ".credentials.json", "projects/-workspace/s.jsonl"},
		"codex":                     {".codex", "auth.json", "sessions/2026/s.jsonl"},
		"opencode":                  {".local/share/opencode", "auth.json", "storage/s.json"},
	}
	for name, on := range map[string]bool{"without login folders": false, "with login folders": true} {
		t.Run(name, func(t *testing.T) {
			adapter := anAdapter(t)
			require.NoError(t, os.WriteFile(adapter, []byte("#!/bin/sh\nexec sleep 600\n"), 0o700))
			cfg := sandboxed(v1alpha1.PlacePC, adapter)
			needsHostSandbox(t, cfg)
			root, err := os.MkdirTemp("", "gb")
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(root) })
			home, state := filepath.Join(root, "home"), filepath.Join(root, "state")
			t.Setenv("HOME", home)
			for _, variable := range append([]string{"XDG_DATA_HOME"}, engineFolderVariables...) {
				t.Setenv(variable, "")
			}
			for _, f := range folders {
				writeTree(t, filepath.Join(home, f.dir), map[string]string{f.login: "own"})
			}
			cfg.options.StateDir, cfg.userLoginDir = state, filepath.Join(home, ".claude")
			cfg.sandbox.runtimeDir, cfg.sandbox.readOnly = filepath.Join(root, "run"), []string{filepath.Dir(adapter)}
			open := func() (daemon.WorkspaceProvider, func() error) {
				opened := cfg
				opened.options, err = daemonOptions(cfg)
				require.NoError(t, err)
				linked, closeAll, err := linkHostSandbox(opened, "pc")
				require.NoError(t, err)
				return linked, closeAll
			}

			create := func(provider workspace.Provider, id workspace.Name, harness, account string) {
				labels := map[string]string{hostworkspace.LabelBotName: "ada"}
				if harness != hostworkspace.ClaudeHarness {
					labels[hostworkspace.HarnessLabel] = harness
				}
				if account != "" {
					labels[hostworkspace.LabelAccount] = account
				}
				_, _, err := provider.Create(t.Context(), id, workspace.Spec{
					Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, Labels: labels,
				})
				require.NoError(t, err)
			}
			// answers runs the script in the engine's folder of a workspace, with the paths of its login and
			// of a conversation, and said in each engine's.
			answers := func(provider workspace.Provider, id workspace.Name, harness, script string) string {
				require.Eventually(t, func() bool {
					ws, err := provider.Get(t.Context(), id)
					return err == nil && ws.Status.Phase == workspace.PhaseRunning
				}, 30*time.Second, 20*time.Millisecond, id)
				f := folders[harness]
				res, err := provider.Exec(t.Context(), id, workspace.ExecRequest{
					Command: []string{"sh", "-c", `cd "$HOME/$1" && ` + script, "sh", f.dir, f.login, f.conversation}, Timeout: 30 * time.Second,
				})
				require.NoError(t, err)
				return string(res.Stdout) + string(res.Stderr)
			}
			said := func(provider workspace.Provider, script string) map[string]string {
				got := map[string]string{}
				for harness := range folders {
					got[harness] = answers(provider, workspace.Name("gb-"+harness), harness, script)
				}
				return got
			}
			each := func(answer string) map[string]string {
				return map[string]string{hostworkspace.ClaudeHarness: answer, "codex": answer, "opencode": answer}
			}
			const look = `for f in "$2" "$3" /workspace/work; do cat "$f" 2>/dev/null || echo none; done`

			before, closeBefore := open()
			for harness := range folders {
				create(before.Provider, workspace.Name("gb-"+harness), harness, "")
			}
			assert.Equal(t, each("own"), said(before.Provider, `cat "$2" && echo renewed > "$2" && mkdir -p "$(dirname "$3")" && echo said > "$3" && echo work > /workspace/work`))
			require.NoError(t, closeBefore())
			kept := tree(t, home)
			for _, f := range folders {
				assert.Equal(t, "renewed\n", kept[filepath.Join(f.dir, f.login)])
				assert.Equal(t, "said\n", kept[filepath.Join(f.dir, f.conversation)])
			}

			if on {
				cfg.loginsDir = filepath.Join(state, "logins")
			}
			after, closeAfter := open()
			if on {
				for harness := range folders {
					_, err := after.Provider.Start(t.Context(), workspace.Name("gb-"+harness))
					require.NoError(t, err)
				}
				assert.Equal(t, each("none\nnone\nwork\n"), said(after.Provider, look))
				create(after.Provider, "gb-own", "opencode", hostworkspace.DefaultAccount)
				assert.Equal(t, "renewed\nsaid\nnone\n", answers(after.Provider, "gb-own", "opencode", look),
					"opencode has no login folder: on the person's login it has their folder")
			} else {
				assert.Equal(t, each("renewed\nsaid\nwork\n"), said(after.Provider, look))
				made, err := os.ReadDir(state)
				require.NoError(t, err)
				require.Len(t, made, 1, "nothing is made beside what the place kept")
				assert.Equal(t, hostProvider, made[0].Name())
				assert.Nil(t, after.Logins)
				assert.Nil(t, after.Guard)
			}
			require.NoError(t, closeAfter())
			assert.Equal(t, kept, tree(t, home), "the person's folders are as the Bots left them")
		})
	}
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
