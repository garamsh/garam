package hostworkspace

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// fakeOpenCode answers as opencode does over sessions it holds in memory,
// writing their text into the database file as the real one does.
type fakeOpenCode struct {
	t        *testing.T
	major    string
	data     string
	sessions map[string]string
	// fail names the command that exits 1, and busy answers a checkpoint that
	// another held the database at.
	fail     string
	busy     bool
	noSQLite bool
	// unfound are the names the database's bytes do not show whole, and
	// unreadable the session whose export fails.
	unfound    []string
	unreadable string
	calls      []string
}

func (f *fakeOpenCode) run(_ context.Context, argv []string) (int, []byte, error) {
	call := strings.Join(argv, " ")
	f.calls = append(f.calls, call)
	last := argv[len(argv)-1]
	switch {
	case f.fail != "" && strings.Contains(call, f.fail):
		return 1, []byte("Error: it failed"), nil
	case strings.HasSuffix(call, "--version") && argv[0] == "opencode":
		return 0, []byte(f.major + ".1.0\n"), nil
	case argv[0] == "sqlite3" && f.noSQLite:
		return 127, []byte("sqlite3: not found"), nil
	case argv[0] == "grep":
		var found []string
		for _, text := range f.sessions {
			for _, name := range outputName.FindAllString(text, -1) {
				if !slices.Contains(f.unfound, name) {
					found = append(found, name)
				}
			}
		}
		if len(found) == 0 {
			return 1, nil, nil
		}
		return 0, []byte(strings.Join(found, "\n")), nil
	case strings.Contains(call, "SELECT id"):
		return 0, []byte("id\n" + strings.Join(slices.Collect(maps.Keys(f.sessions)), "\n") + "\n"), nil
	case strings.Contains(call, "export") && last == f.unreadable:
		return 1, []byte("Error: it failed"), nil
	case strings.Contains(call, "export"):
		text, ok := f.sessions[last]
		if !ok {
			return 1, []byte("Error: Session not found: " + last), nil
		}
		return 0, []byte(text), nil
	case strings.Contains(call, "session delete"):
		if _, ok := f.sessions[last]; !ok {
			return 1, []byte("Error: Session not found: " + last), nil
		}
		delete(f.sessions, last)
		return 0, nil, nil
	case strings.Contains(call, "wal_checkpoint"):
		if f.busy {
			return 0, []byte("busy\tlog\tcheckpointed\n1\t3\t0\n"), nil
		}
		return 0, []byte("0|0|0\n"), nil
	default:
		return 0, []byte("0|0|0\n"), nil
	}
}

func (f *fakeOpenCode) on() openCode {
	return openCode{
		store:    openCodeStore{root: f.data, under: "."},
		run:      f.run,
		program:  []string{"opencode"},
		database: "/data/opencode.db",
	}
}

func there(at string) bool {
	_, err := os.Lstat(at)

	return err == nil
}

const (
	goneWorkdir = "/workspace/tasks/gone"
	keptWorkdir = "/workspace/tasks/kept"
)

// newFakeStore is a store with one session to remove, which started another,
// and one to keep, each with output files and a folder's snapshot.
func newFakeStore(t *testing.T, major string) *fakeOpenCode {
	t.Helper()
	data := t.TempDir()
	for _, at := range []string{
		"tool-output/tool_gone", "tool-output/tool_child", "tool-output/tool_shared", "tool-output/tool_kept",
		"tool-output/notes.txt", "shell/p1/sh_gone.out", "shell/p1/sh_kept.out", "log/opencode.log", "opencode.db",
		"snapshot/p1/" + snapshotName(goneWorkdir) + "/HEAD", "snapshot/p1/" + snapshotName(keptWorkdir) + "/HEAD",
		"worktree/file",
	} {
		write(t, filepath.Join(data, at), at)
	}

	return &fakeOpenCode{t: t, major: major, data: data, sessions: map[string]string{
		"ses_gone":  "tool-output/tool_gone tool-output/tool_shared sh_gone.out notes.txt ses_child",
		"ses_child": "tool-output/tool_child",
		"ses_kept":  "tool-output/tool_kept tool-output/tool_shared sh_kept.out",
	}}
}

func queued() SessionQueue {
	return SessionQueue{Bot: "a", Sessions: []string{"ses_gone"}, Workdirs: []string{goneWorkdir}}
}

func TestOpenCode_ForgetRemovesTheQueuedSessionAndWhatOnlyItNames(t *testing.T) {
	for _, major := range []string{"1", "2"} {
		t.Run(major, func(t *testing.T) {
			f := newFakeStore(t, major)
			// The real delete takes the sessions the one removed had started.
			engine := f.on()
			engine.run = func(ctx context.Context, argv []string) (int, []byte, error) {
				code, out, err := f.run(ctx, argv)
				if slices.Contains(argv, "delete") {
					delete(f.sessions, "ses_child")
				}
				return code, out, err
			}
			queue := queued()

			require.NoError(t, engine.forget(t.Context(), &queue, func() error { return nil }))

			for _, at := range []string{
				"tool-output/tool_gone", "tool-output/tool_child", "shell/p1/sh_gone.out", "log/opencode.log",
				"snapshot/p1/" + snapshotName(goneWorkdir),
			} {
				assert.False(t, there(filepath.Join(f.data, at)), "%s is left", at)
			}
			for _, at := range []string{
				"tool-output/tool_shared", "tool-output/tool_kept", "tool-output/notes.txt", "shell/p1/sh_kept.out",
				"snapshot/p1/" + snapshotName(keptWorkdir), "worktree/file", "opencode.db",
			} {
				assert.True(t, there(filepath.Join(f.data, at)), "%s is removed", at)
			}
			assert.Equal(t, []string{"ses_kept"}, slices.Collect(maps.Keys(f.sessions)))
		})
	}
}

func TestOpenCode_ForgetSucceedsForASessionAlreadyGone(t *testing.T) {
	f := newFakeStore(t, "1")
	delete(f.sessions, "ses_gone")
	queue := queued()

	require.NoError(t, f.on().forget(t.Context(), &queue, func() error { return nil }))
}

func TestOpenCode_ForgetRemovesTheFilesOfARemovalCutShort(t *testing.T) {
	f := newFakeStore(t, "1")
	f.fail = "VACUUM"
	queue := queued()
	var saved SessionQueue
	save := func() error { saved = queue; return nil }
	require.Error(t, f.on().forget(t.Context(), &queue, save), "the database was not cleared")
	f.fail = ""

	// The session is gone, so only what was saved names its files.
	require.NoError(t, f.on().forget(t.Context(), &saved, func() error { return nil }))

	assert.False(t, there(filepath.Join(f.data, "tool-output/tool_gone")))
}

func TestOpenCode_ForgetRemovesNothingWhereItCannotDoItAll(t *testing.T) {
	for name, set := range map[string]func(*fakeOpenCode){
		"the export fails":   func(f *fakeOpenCode) { f.fail = "export" },
		"there is no sqlite": func(f *fakeOpenCode) { f.major, f.noSQLite = "2", true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeStore(t, "1")
			set(f)
			queue := queued()

			err := f.on().forget(t.Context(), &queue, func() error { return nil })

			require.Error(t, err)
			assert.Equal(t, f.noSQLite, errors.Is(err, ErrNoSQLite), "%v", err)
			assert.Len(t, f.sessions, 3)
			assert.True(t, there(filepath.Join(f.data, "log/opencode.log")))
		})
	}
}

func TestOpenCode_ForgetFailsWhileTheDatabaseIsInUse(t *testing.T) {
	f := newFakeStore(t, "1")
	f.busy = true
	queue := queued()

	require.Error(t, f.on().forget(t.Context(), &queue, func() error { return nil }))
}

func TestOpenCode_ForgetFollowsNoLinkOutOfItsFolders(t *testing.T) {
	for _, folder := range []string{"tool-output", "shell", "snapshot", "log"} {
		t.Run(folder, func(t *testing.T) {
			f := newFakeStore(t, "1")
			// The link stays inside the store, as one into a worktree beside the data would.
			require.NoError(t, os.Rename(filepath.Join(f.data, folder), filepath.Join(f.data, "worktree", folder)))
			require.NoError(t, os.Symlink(filepath.Join("worktree", folder), filepath.Join(f.data, folder)))
			queue := queued()

			require.Error(t, f.on().forget(t.Context(), &queue, func() error { return nil }))

			for _, at := range map[string][]string{
				"tool-output": {"tool_gone"}, "shell": {"p1/sh_gone.out"},
				"snapshot": {"p1/" + snapshotName(goneWorkdir)}, "log": {"opencode.log"},
			}[folder] {
				assert.True(t, there(filepath.Join(f.data, "worktree", folder, at)), "%s was removed through the link", at)
			}
		})
	}
}

// A session cut short, as a subagent or a command still running at a turn's end
// is, leaves output files that no session names.
func TestOpenCode_ForgetRemovesTheOutputThatNoSessionNames(t *testing.T) {
	for _, major := range []string{"1", "2"} {
		t.Run(major, func(t *testing.T) {
			f := newFakeStore(t, major)
			write(t, filepath.Join(f.data, "shell/p2/sh_cut.out"), "cut")
			write(t, filepath.Join(f.data, "tool-output/tool_cut"), "cut")
			require.NoError(t, os.Symlink("../worktree/file", filepath.Join(f.data, "tool-output/tool_link")))
			// A remaining session's file is kept though only its export shows it.
			f.unfound = []string{"tool_kept"}
			queue := queued()

			require.NoError(t, f.on().forget(t.Context(), &queue, func() error { return nil }))

			assert.False(t, there(filepath.Join(f.data, "shell/p2/sh_cut.out")))
			assert.False(t, there(filepath.Join(f.data, "tool-output/tool_cut")))
			for _, at := range []string{"tool-output/tool_kept", "shell/p1/sh_kept.out", "tool-output/tool_link", "worktree/file"} {
				assert.True(t, there(filepath.Join(f.data, at)), "%s is removed", at)
			}
		})
	}
}

func TestOpenCode_ForgetLeavesTheUnnamedWhereASessionCannotBeRead(t *testing.T) {
	for name, set := range map[string]func(*fakeOpenCode){
		"its export fails":          func(f *fakeOpenCode) { f.unreadable = "ses_kept" },
		"the sessions are unlisted": func(f *fakeOpenCode) { f.fail = "SELECT id" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeStore(t, "1")
			write(t, filepath.Join(f.data, "shell/p1/sh_cut.out"), "cut")
			set(f)
			queue := queued()

			require.Error(t, f.on().forget(t.Context(), &queue, func() error { return nil }))

			assert.True(t, there(filepath.Join(f.data, "shell/p1/sh_cut.out")))
			for _, at := range []string{"shell/p1/sh_gone.out", "tool-output/tool_gone", "log/opencode.log"} {
				assert.False(t, there(filepath.Join(f.data, at)), "%s is left", at)
			}
		})
	}
}

func TestOpenCodeStores_RefusesALinkToTheDatabaseFolder(t *testing.T) {
	data := t.TempDir()
	write(t, filepath.Join(data, "worktree/opencode.db"), "x")
	require.NoError(t, os.MkdirAll(filepath.Join(data, ".home/.local/share"), 0o700))
	require.NoError(t, os.Symlink("../../../worktree", filepath.Join(data, ".home/.local/share/opencode")))

	_, err := openCodeStores(layout{data: data, engine: t.TempDir()})

	require.Error(t, err)
}

func TestProvider_QueueSessionsTakesOnlyTheSessionsTheHomeRecorded(t *testing.T) {
	cfg := Config{StateDir: t.TempDir(), Place: "p"}
	p := &Provider{cfg: cfg}
	const name = "w"
	data := p.layout(name, false).data
	require.NoError(t, os.MkdirAll(data, 0o700))
	for _, run := range []string{"gone", "forged"} {
		require.NoError(t, agenthome.KeepRunSession(data, run, "ses_"+run))
	}
	// A record copied from another task is none.
	copied, err := os.ReadFile(filepath.Join(data, agenthome.RunSessionPath("gone")))
	require.NoError(t, err)
	write(t, filepath.Join(data, agenthome.RunSessionPath("forged")), string(copied))
	chat := agenthome.NewConversation(data, "chat")
	require.NoError(t, os.MkdirAll(chat.Dir(), 0o700))
	require.NoError(t, chat.Keep("ses_chat"))

	recorded, err := p.QueueSessions(t.Context(), name, "a", []string{"gone", "forged", "old"}, []string{"chat"})
	require.NoError(t, err)

	queue, err := p.readQueue(name)
	require.NoError(t, err)
	assert.Equal(t, []string{"gone"}, recorded)
	assert.Equal(t, []string{"ses_chat", "ses_gone"}, queue.Sessions)
	waiting, err := p.QueuedSessions()
	require.NoError(t, err)
	assert.Equal(t, map[workspace.Name]string{name: "a"}, waiting)
}
