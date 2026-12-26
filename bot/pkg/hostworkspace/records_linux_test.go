package hostworkspace

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// filesOf is every file below dir by its path there, a link as "-> " and what it names.
func filesOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if d.Type()&os.ModeSymlink != 0 {
			to, err := os.Readlink(path)
			got[rel] = "-> " + to
			return err
		}
		raw, err := os.ReadFile(path)
		got[rel] = string(raw)
		return err
	}))

	return got
}

// aClaudeFolder is a whole Claude Code folder an account's workspaces shared, with a link to the
// person's files that one of them left.
func aClaudeFolder(t *testing.T, o owners, dir string) {
	t.Helper()
	writeFiles(t, dir, map[string]string{
		".credentials.json": "the-login", "settings.json": "planted", "projects/-workspace-tasks-1/s.jsonl": "one", "history.jsonl": "all",
	})
	require.NoError(t, os.Symlink(filepath.Join(o.dir, ".claude"), filepath.Join(dir, "todos")))
}

func TestSetAside_LeavesTheLoginAloneAndKeepsTheRestWhereNoWorkspaceSeesIt(t *testing.T) {
	requireSandbox(t)
	// Each case is where an earlier call was cut short: what it did of the way is done by hand.
	for name, cut := range map[string]func(t *testing.T, folder, moving, aside, place string){
		"at once": func(*testing.T, string, string, string, string) {},
		"after the folder was taken": func(t *testing.T, folder, moving, _, _ string) {
			require.NoError(t, os.MkdirAll(moving, 0o700))
			require.NoError(t, os.Rename(folder, filepath.Join(moving, "login")))
		},
		"amid the move": func(t *testing.T, folder, moving, _, _ string) {
			require.NoError(t, os.MkdirAll(filepath.Join(moving, "aside"), 0o700))
			require.NoError(t, os.Rename(folder, filepath.Join(moving, "login")))
			require.NoError(t, os.Rename(filepath.Join(moving, "login", "projects"), filepath.Join(moving, "aside", "projects")))
		},
		"before the login took its place": func(t *testing.T, folder, moving, aside, _ string) {
			require.NoError(t, os.MkdirAll(filepath.Join(moving, "login"), 0o700))
			require.NoError(t, os.MkdirAll(filepath.Dir(aside), 0o700))
			require.NoError(t, os.Rename(filepath.Join(folder, ".credentials.json"), filepath.Join(moving, "login", ".credentials.json")))
			require.NoError(t, os.Rename(folder, aside))
		},
		"before the end": func(t *testing.T, folder, moving, aside, place string) {
			require.NoError(t, os.MkdirAll(moving, 0o700))
			require.NoError(t, os.MkdirAll(filepath.Join(place, "login"), 0o700))
			require.NoError(t, os.MkdirAll(filepath.Dir(aside), 0o700))
			require.NoError(t, os.Rename(filepath.Join(folder, ".credentials.json"), filepath.Join(place, "login", ".credentials.json")))
			require.NoError(t, os.Rename(folder, aside))
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := anOwner(t)
			p := newTestProvider(t, loginsConfig(t, o))
			state := filepath.Dir(p.cfg.StateDir)
			folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
			place := filepath.Join(p.cfg.Logins, ClaudeHarness, "0a1b")
			aClaudeFolder(t, o, folder)
			cut(t, folder, filepath.Join(p.cfg.Logins, movingFolder, "0a1b"), aside, place)

			for range 2 {
				require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
				assert.Equal(t, map[string]string{"login/.credentials.json": "the-login"}, filesOf(t, place))
				assert.Equal(t, map[string]string{
					"settings.json": "planted", "projects/-workspace-tasks-1/s.jsonl": "one", "history.jsonl": "all",
					"todos": "-> " + filepath.Join(o.dir, ".claude"),
				}, filesOf(t, aside))
			}
			assert.NoDirExists(t, folder)
			assert.NoDirExists(t, filepath.Join(p.cfg.Logins, movingFolder, "0a1b"))
			o.untouched(t)
		})
	}
}

func TestSetAside_AFolderABotShutIsSetAsideToo(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	state := filepath.Dir(p.cfg.StateDir)
	folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
	aClaudeFolder(t, o, folder)
	require.NoError(t, os.Chmod(filepath.Join(folder, "projects"), 0))
	require.NoError(t, os.Chmod(folder, 0))

	require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
	assert.Equal(t, map[string]string{"login/.credentials.json": "the-login"}, filesOf(t, filepath.Join(p.cfg.Logins, ClaudeHarness, "0a1b")))
	assert.Equal(t, "one", filesOf(t, aside)["projects/-workspace-tasks-1/s.jsonl"])
	o.untouched(t)
}

func TestSetAside_ALoginFileThatIsALinkIsNoLogin(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	state := filepath.Dir(p.cfg.StateDir)
	folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
	require.NoError(t, os.MkdirAll(folder, 0o700))
	require.NoError(t, os.Symlink(filepath.Join(o.dir, "note"), filepath.Join(folder, ".credentials.json")))

	require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
	assert.Empty(t, filesOf(t, filepath.Join(p.cfg.Logins, ClaudeHarness, "0a1b")))
	assert.Equal(t, map[string]string{".credentials.json": "-> " + filepath.Join(o.dir, "note")}, filesOf(t, aside))
	o.untouched(t)
}

func TestSetAside_AFolderThatCannotBeMovedKeepsEverythingAndItsAccountGetsNoFolder(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	state := filepath.Dir(p.cfg.StateDir)
	folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
	aClaudeFolder(t, o, folder)
	before := filesOf(t, folder)
	require.NoError(t, os.Chmod(filepath.Dir(folder), 0o500))
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(folder), 0o700) }) //nolint:gosec // a folder of the test's

	require.Error(t, p.SetAside(t.Context(), "0a1b", folder, aside))
	assert.Equal(t, before, filesOf(t, folder))
	_, err := p.LoginFile(t.Context(), ClaudeHarness, "0a1b")
	assert.ErrorContains(t, err, "has no login folder")
}

// recordsOf are an engine's folder as the person and two Bots left it: the records below the
// workspace's folder, by path, with the working folder each is of, and all the folder's files.
func recordsOf(t *testing.T, harness string, o owners) (folder string, want []Record) {
	t.Helper()
	folder = shortDir(t)
	if harness == ClaudeHarness {
		writeFiles(t, folder, map[string]string{
			"projects/-workspace-tasks-m1/a.jsonl":          "m1",
			"projects/-workspace-tasks-m1/a/subagents/b":    "m1 more",
			"projects/-workspace-tasks-m1/memory/MEMORY.md": "notes",
			"projects/-workspace/c.jsonl":                   "before tasks had folders",
			"projects/-workspaces-mine/d.jsonl":             "the person's",
			"projects/-workspace-tasks-m1/f.jsonl":          `{"type":"summary"}` + "\n" + `{"cwd":"/workspace/tasks/m1"}` + "\n" + `{"cwd":"/tmp"}` + "\n",
			"projects/-workspace-notes/g.jsonl":             `{"type":"summary"}` + "\n" + `{"cwd":"/workspace-notes"}` + "\n",
			"projects/-workspace-both/h.jsonl":              `{"cwd":"/workspace/both"}`,
			"projects/-workspace-both/i.jsonl":              `{"cwd":"/workspace-both"}`,
			"projects/-home-person-workspace-tasks/e.jsonl": "the person's",
			"history.jsonl": "all",
		})
		require.NoError(t, os.Symlink(filepath.Join(o.dir, ".claude", "projects", "p"), filepath.Join(folder, "projects", "-workspace-tasks-link")))

		return folder, []Record{
			{Path: "projects/-workspace", Workdir: "-workspace"},
			{Path: "projects/-workspace-tasks-m1", Workdir: "-workspace-tasks-m1", Notes: true},
		}
	}
	head := func(cwd string) string {
		return `{"type":"session_meta","payload":{"id":"x","cwd":"` + cwd + `"}}` + "\n" + `{"type":"turn","payload":{"cwd":"/workspace/tasks/quoted"}}` + "\n"
	}
	writeFiles(t, folder, map[string]string{
		"sessions/2026/12/01/rollout-1.jsonl": head("/workspace/tasks/m1"),
		"sessions/2026/12/01/rollout-2.jsonl": head("/workspace"),
		"sessions/2026/12/02/rollout-3.jsonl": head("/workspaces/mine"),
		"sessions/2026/12/02/rollout-4.jsonl": "no record\n",
		"sessions/2026/12/02/rollout-5.jsonl": "",
		"history.jsonl":                       "all",
	})
	require.NoError(t, os.Symlink(filepath.Join(folder, "sessions/2026/12/01/rollout-1.jsonl"), filepath.Join(folder, "sessions/2026/12/02/rollout-6.jsonl")))
	require.NoError(t, os.Symlink(filepath.Join(o.dir, ".codex", "sessions"), filepath.Join(folder, "sessions/2027")))

	return folder, []Record{
		{Path: "sessions/2026/12/01/rollout-1.jsonl", Workdir: "/workspace/tasks/m1"},
		{Path: "sessions/2026/12/01/rollout-2.jsonl", Workdir: "/workspace"},
	}
}

func TestRecords_AnswersAWorkspacesRunsAloneAndCopiesThemToItsEngineFolder(t *testing.T) {
	requireSandbox(t)
	for harness, want := range map[string][]string{
		ClaudeHarness: {"projects/-workspace-tasks-m1/a.jsonl", "projects/-workspace-tasks-m1/a/subagents/b", "projects/-workspace-tasks-m1/f.jsonl"},
		"codex":       {"sessions/2026/12/01/rollout-1.jsonl"},
	} {
		t.Run(harness, func(t *testing.T) {
			o := anOwner(t)
			p := newTestProvider(t, loginsConfig(t, o))
			folder, records := recordsOf(t, harness, o)
			before := filesOf(t, folder)
			got, _, err := p.Records(t.Context(), harness, folder)
			require.NoError(t, err)
			assert.ElementsMatch(t, records, got)

			var mine []string
			for _, r := range got {
				if r.Workdir == RecordWorkdir(harness, "/workspace/tasks/m1") {
					mine = append(mine, r.Path)
				}
			}
			written := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
			require.NoError(t, os.Chtimes(filepath.Join(folder, want[0]), written, written))
			engine := p.layout("a", false).engine
			// A copy cut short left the part of a file; the workspace wrote one of the files since.
			writeFiles(t, engine, map[string]string{".garam-copy": "part of a fi"})
			n, _, err := p.CopyRecords(t.Context(), "a", harness, folder, mine)
			require.NoError(t, err)
			assert.Equal(t, len(want), n)
			copied := map[string]string{}
			for _, path := range want {
				copied[path] = before[path]
			}
			assert.Equal(t, copied, filesOf(t, engine))
			info, err := os.Stat(filepath.Join(engine, want[0]))
			require.NoError(t, err)
			assert.True(t, info.ModTime().Equal(written), info.ModTime())

			require.NoError(t, os.WriteFile(filepath.Join(engine, want[0]), []byte("grown since"), 0o600))
			n, _, err = p.CopyRecords(t.Context(), "a", harness, folder, mine)
			require.NoError(t, err)
			assert.Zero(t, n, "what is there is not copied over")
			copied[want[0]] = "grown since"
			assert.Equal(t, copied, filesOf(t, engine))
			assert.Equal(t, before, filesOf(t, folder), "the folder the records are copied from is as it was")

			running(t, p, "a", engineSpec(harness, DefaultAccount))
			engineFolder := map[string]string{ClaudeHarness: ".claude", "codex": ".codex"}[harness]
			_, out := run(t, p, "a", "cat", filepath.Join(homePath, engineFolder, want[0]))
			assert.Contains(t, out, "grown since")
			_, _, err = p.CopyRecords(t.Context(), "a", harness, folder, mine)
			assert.ErrorIs(t, err, ErrRuns)
			o.untouched(t)
		})
	}
}

func TestCopyRecords_WritesThroughNoLinkAWorkspaceLeft(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	folder, _ := recordsOf(t, ClaudeHarness, o)
	engine := p.layout("a", false).engine
	require.NoError(t, os.MkdirAll(engine, 0o700))
	require.NoError(t, os.Symlink(filepath.Join(o.dir, ".claude", "projects"), filepath.Join(engine, "projects")))
	require.NoError(t, os.Symlink(filepath.Join(o.dir, "note"), filepath.Join(engine, ".garam-copy")))

	_, _, err := p.CopyRecords(t.Context(), "a", ClaudeHarness, folder, []string{"projects/-workspace-tasks-m1"})
	require.NoError(t, err)
	assert.Equal(t, "m1", filesOf(t, engine)["projects/-workspace-tasks-m1/a.jsonl"])
	o.untouched(t)
}

func TestCopyRecords_AFullDiskLeavesNoPartOfAFile(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	folder := shortDir(t)
	writeFiles(t, folder, map[string]string{"projects/-workspace-tasks-m1/a.jsonl": strings.Repeat("a", 1<<20)})
	// The engine folder is a small file system of the sandbox's own, filled by the one file.
	binds := []string{"--ro-bind", folder, recordMount, "--size", "65536", "--tmpfs", "/tmp/full"}
	req := guest.CopyRequest{From: recordMount, To: "/tmp/full", Kind: guest.RecordsByFolder, Root: v1alpha1.DataPath, Paths: []string{"projects/-workspace-tasks-m1"}}
	var answer guest.CopyAnswer
	err := p.folderCommand(t.Context(), "copy-records", binds, req, &answer)
	assert.ErrorContains(t, err, "no space left on device")
	assert.Len(t, filesOf(t, folder)["projects/-workspace-tasks-m1/a.jsonl"], 1<<20)
}

func TestNew_APlaceOfLoginFoldersStartsNoWorkspaceByItself(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	p := newTestProvider(t, cfg)
	running(t, p, "a", engineSpec(ClaudeHarness, DefaultAccount))
	require.NoError(t, p.Close())
	p = newTestProvider(t, cfg)
	ws, err := p.Get(t.Context(), "a")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseStopped, ws.Status.Phase)
	_, err = p.Start(t.Context(), "a")
	require.NoError(t, err)
	waitPhase(t, p, "a", v1alpha1.PhaseRunning)
}

func TestCopyRecords_ReadsThroughNoLinkInTheFolder(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	folder := shortDir(t)
	writeFiles(t, folder, map[string]string{"private/-workspace-tasks-m1/a.jsonl": "of another"})
	require.NoError(t, os.Symlink("private", filepath.Join(folder, "projects")))

	records, _, err := p.Records(t.Context(), ClaudeHarness, folder)
	require.NoError(t, err)
	assert.Empty(t, records)
	n, _, err := p.CopyRecords(t.Context(), "a", ClaudeHarness, folder, []string{"projects/-workspace-tasks-m1"})
	require.ErrorContains(t, err, "no record")
	assert.Zero(t, n)
}

func TestSetAside_AFolderMadeAgainAfterItWasSetAsideIsRefusedAndKept(t *testing.T) {
	requireSandbox(t)
	for name, earlier := range map[string]func(t *testing.T, p *Provider, folder, aside string){
		"a folder is at the place aside": func(t *testing.T, _ *Provider, _, aside string) {
			writeFiles(t, aside, map[string]string{"projects/-workspace-tasks-0/s.jsonl": "older"})
		},
		"it was set aside whole": func(t *testing.T, p *Provider, folder, aside string) {
			writeFiles(t, folder, map[string]string{".credentials.json": "older", "projects/-workspace-tasks-0/s.jsonl": "older"})
			require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := anOwner(t)
			p := newTestProvider(t, loginsConfig(t, o))
			state := filepath.Dir(p.cfg.StateDir)
			folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
			earlier(t, p, folder, aside)
			aClaudeFolder(t, o, folder)
			before, kept, logins := filesOf(t, folder), filesOf(t, aside), filesOf(t, p.cfg.Logins)

			for range 2 {
				require.ErrorIs(t, p.SetAside(t.Context(), "0a1b", folder, aside), ErrLeftBehind)
				assert.Equal(t, before, filesOf(t, folder))
				assert.Equal(t, kept, filesOf(t, aside))
			}
			got := filesOf(t, p.cfg.Logins)
			delete(got, "claude-code/0a1b.used")
			delete(logins, "claude-code/0a1b.used")
			assert.Equal(t, logins, got)
		})
	}
}

func TestSetAside_AnAccountsEmptyLoginFolderIsNoSignThatItWasSetAside(t *testing.T) {
	requireSandbox(t)
	for name, below := range map[string]string{"empty": "", "with the empty folder of a login": "login"} {
		t.Run(name, func(t *testing.T) {
			o := anOwner(t)
			p := newTestProvider(t, loginsConfig(t, o))
			state := filepath.Dir(p.cfg.StateDir)
			folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
			aClaudeFolder(t, o, folder)
			place := filepath.Join(p.cfg.Logins, ClaudeHarness, "0a1b")
			require.NoError(t, os.MkdirAll(filepath.Join(place, below), 0o700))
			login := filesOf(t, folder)[".credentials.json"]

			require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
			assert.Equal(t, map[string]string{"login/.credentials.json": login}, filesOf(t, place))
			assert.Equal(t, "one", filesOf(t, aside)["projects/-workspace-tasks-1/s.jsonl"])
		})
	}
}

func TestSetAside_ALoginMadeAgainBesideTheAccountsStaysWhereItIs(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	state := filepath.Dir(p.cfg.StateDir)
	folder, aside := filepath.Join(state, "claude-accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
	writeFiles(t, folder, map[string]string{".credentials.json": "older", "history.jsonl": "all"})
	require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
	writeFiles(t, folder, map[string]string{".credentials.json": "newer"})

	require.ErrorIs(t, p.SetAside(t.Context(), "0a1b", folder, aside), ErrLeftBehind)
	assert.Equal(t, map[string]string{".credentials.json": "newer"}, filesOf(t, folder))
	assert.Equal(t, map[string]string{"login/.credentials.json": "older"}, filesOf(t, filepath.Join(p.cfg.Logins, ClaudeHarness, "0a1b")))
}

func TestSetAside_RefusesAnAccountAWorkspaceRunsOn(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	state := filepath.Dir(p.cfg.StateDir)
	folder, aside := filepath.Join(state, "claude-accounts", "second"), filepath.Join(state, "set-aside", "second")
	aClaudeFolder(t, o, folder)
	before := filesOf(t, folder)
	running(t, p, "a", engineSpec(ClaudeHarness, "second"))

	require.ErrorContains(t, p.SetAside(t.Context(), "second", folder, aside), "runs on the account")
	assert.Equal(t, before, filesOf(t, folder))
}

func TestRecords_ARecordThatCannotBeReadIsCountedAndKeepsNoOtherBack(t *testing.T) {
	requireSandbox(t)
	for harness, c := range map[string]struct {
		files              map[string]string
		shut, readable     []string
		listed, uncopiable int
	}{
		ClaudeHarness: {
			files: map[string]string{
				"projects/-workspace-tasks-m1/a.jsonl": "a", "projects/-workspace-tasks-m1/b.jsonl": "b", "projects/-workspace-tasks-m2/c.jsonl": "c",
			},
			shut:     []string{"projects/-workspace-tasks-m1/b.jsonl", "projects/-workspace-tasks-m2"},
			readable: []string{"projects/-workspace-tasks-m1/a.jsonl"}, listed: 1, uncopiable: 1,
		},
		"codex": {
			files: map[string]string{
				"sessions/1/rollout-1.jsonl": `{"payload":{"cwd":"/workspace/tasks/m1"}}`,
				"sessions/1/rollout-2.jsonl": `{"payload":{"cwd":"/workspace/tasks/m1"}}`,
				"sessions/2/rollout-3.jsonl": `{"payload":{"cwd":"/workspace/tasks/m1"}}`,
			},
			shut:     []string{"sessions/1/rollout-2.jsonl", "sessions/2"},
			readable: []string{"sessions/1/rollout-1.jsonl"}, listed: 2,
		},
	} {
		t.Run(harness, func(t *testing.T) {
			p := newTestProvider(t, loginsConfig(t, anOwner(t)))
			folder := shortDir(t)
			writeFiles(t, folder, c.files)
			for _, path := range c.shut {
				require.NoError(t, os.Chmod(filepath.Join(folder, path), 0))
				t.Cleanup(func() { _ = os.Chmod(filepath.Join(folder, path), 0o700) }) //nolint:gosec // the test's own
			}
			records, unread, err := p.Records(t.Context(), harness, folder)
			require.NoError(t, err)
			assert.Equal(t, c.listed, unread)
			paths := make([]string, 0, len(records))
			for _, r := range records {
				paths = append(paths, r.Path)
			}
			files, unread, err := p.CopyRecords(t.Context(), "a", harness, folder, paths)
			require.NoError(t, err)
			assert.Equal(t, len(c.readable), files)
			assert.Equal(t, c.uncopiable, unread)
			want := map[string]string{}
			for _, path := range c.readable {
				want[path] = c.files[path]
			}
			assert.Equal(t, want, filesOf(t, p.layout("a", false).engine))
		})
	}
}

func TestCopyRecords_TakesOnlyTheRecordsThatWereFoundAndWaitsForAStart(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	folder, _ := recordsOf(t, ClaudeHarness, o)
	for _, path := range []string{"projects", ".", "history.jsonl", "projects/-workspace-tasks-m1/memory", "projects/-workspaces-mine", "projects/../projects/-workspace"} {
		_, _, err := p.CopyRecords(t.Context(), "a", ClaudeHarness, folder, []string{"projects/-workspace", path})
		require.ErrorContains(t, err, "no record", path)
	}
	assert.Empty(t, filesOf(t, p.layout("a", false).engine))

	start := p.starts.of("a")
	start.Lock()
	done := make(chan error, 1)
	go func() {
		_, _, err := p.CopyRecords(t.Context(), "a", ClaudeHarness, folder, []string{"projects/-workspace"})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the copy did not wait for the start: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	start.Unlock()
	require.NoError(t, <-done)
}

// aWorkspaceOfBefore runs a process that sees the folder where an earlier daemon's workspace of Claude
// Code saw its account's, and answers what ends it.
func aWorkspaceOfBefore(t *testing.T, folder string) (end func()) {
	t.Helper()
	cmd := exec.Command("bwrap", "--unshare-user", "--unshare-pid", "--die-with-parent", "--ro-bind", "/usr", "/usr",
		"--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64",
		"--proc", "/proc", "--dev", "/dev", "--bind", folder, filepath.Join(homePath, Profiles[ClaudeHarness].Login),
		"sh", "-c", "echo runs; exec sleep 600")
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	end = sync.OnceFunc(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	t.Cleanup(end)
	said := make([]byte, 5)
	_, err = io.ReadFull(out, said)
	require.NoError(t, err)

	return end
}

// TestSetAside_WaitsForTheWorkspacesOfBeforeOnTheFolder has one running, as a daemon that was not stopped
// well leaves one.
func TestSetAside_WaitsForTheWorkspacesOfBeforeOnTheFolder(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	state := filepath.Dir(p.cfg.StateDir)
	folder, aside := filepath.Join(state, "claude accounts", "0a1b"), filepath.Join(state, "set-aside", "0a1b")
	aClaudeFolder(t, o, folder)
	end := aWorkspaceOfBefore(t, folder)
	before := filesOf(t, folder)

	require.ErrorIs(t, p.SetAside(t.Context(), "0a1b", folder, aside), ErrShown)
	assert.Equal(t, before, filesOf(t, folder))
	require.NoDirExists(t, aside)
	require.NoError(t, Shown(ClaudeHarness, filepath.Join(o.dir, ".claude")), "a folder no workspace is on")

	// The folder named through a link to one it lies in, as where /home is a link to /var/home.
	linked := filepath.Join(t.TempDir(), "home")
	require.NoError(t, os.Symlink(state, linked))
	through := filepath.Join(linked, "claude accounts", "0a1b")
	require.ErrorIs(t, Shown(ClaudeHarness, through), ErrShown)
	require.ErrorIs(t, p.SetAside(t.Context(), "0a1b", through, filepath.Join(linked, "set-aside", "0a1b")), ErrShown)
	assert.Equal(t, before, filesOf(t, folder))

	// Cut short, the folder has another name, and the workspace goes on writing in it.
	moving := filepath.Join(p.cfg.Logins, movingFolder, "0a1b", "login")
	require.NoError(t, os.MkdirAll(filepath.Dir(moving), 0o700))
	require.NoError(t, os.Rename(folder, moving))
	require.ErrorIs(t, p.SetAside(t.Context(), "0a1b", folder, aside), ErrShown)
	require.NoError(t, os.Rename(moving, folder))

	end()
	require.Eventually(t, func() bool { return Shown(ClaudeHarness, folder) == nil }, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, p.SetAside(t.Context(), "0a1b", folder, aside))
	assert.Equal(t, "one", filesOf(t, aside)["projects/-workspace-tasks-1/s.jsonl"])
}
