package hostworkspace

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	fail string
	busy bool
	// legacy is a session an earlier version's table still names, which no
	// delete reaches. noSQLiteExit is what the sqlite3 looked for exits with.
	legacy       string
	titles       []string
	noSQLiteExit int
	calls        []string
}

// rows are what a statement on the database answers: its columns as pairs, or
// the values of the columns it names.
func (f *fakeOpenCode) rows(statement string) string {
	if strings.Contains(statement, "pragma_table_info") {
		return "session id\nsession title\npart session_id\npart data\n"
	}
	if strings.Contains(statement, `"title"`) && !strings.Contains(statement, `"data"`) {
		return strings.Join(f.titles, "\n") + "\n"
	}
	var rows []string
	for id, text := range f.sessions {
		rows = append(rows, id)
		if strings.Contains(statement, `"data"`) {
			rows = append(rows, text)
		}
	}
	if f.legacy != "" {
		rows = append(rows, f.legacy)
	}

	return strings.Join(rows, "\n") + "\n"
}

func (f *fakeOpenCode) run(_ context.Context, argv []string, out io.Writer) (int, []byte, error) {
	call := strings.Join(argv, " ")
	f.calls = append(f.calls, call)
	last := argv[len(argv)-1]
	say := func(text string) (int, []byte, error) {
		_, err := io.WriteString(out, text)
		return 0, nil, err
	}
	switch {
	case f.fail != "" && strings.Contains(call, f.fail):
		return 1, []byte("Error: it failed"), nil
	case strings.HasSuffix(call, "--version") && argv[0] == "opencode":
		return say(f.major + ".1.0\n")
	case argv[0] == "/bin/sh" && last == "sqlite3":
		return f.noSQLiteExit, []byte("sqlite3: warning"), nil
	case argv[0] == "opencode" && argv[1] == "db" && strings.HasPrefix(argv[2], "SELECT"):
		return say("value\n" + f.rows(argv[2]))
	case argv[0] == "sqlite3" && strings.HasPrefix(last, "SELECT"):
		return say(f.rows(last))
	case strings.Contains(call, "session delete"):
		if _, ok := f.sessions[last]; !ok {
			return 1, []byte("Error: Session not found: " + last), nil
		}
		delete(f.sessions, last)
		return 0, nil, nil
	case strings.Contains(call, "wal_checkpoint"):
		if f.busy {
			return say("busy\tlog\tcheckpointed\n1\t3\t0\n")
		}
		return say("0|0|0\n")
	default:
		return say("0|0|0\n")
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
		"ses_gone":  "tool-output/tool_gone tool-output/tool_shared sh_gone.out notes.txt",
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
			engine.run = func(ctx context.Context, argv []string, to io.Writer) (int, []byte, error) {
				code, out, err := f.run(ctx, argv, to)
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
		"the database is unreadable": func(f *fakeOpenCode) { f.fail = "SELECT" },
		"there is no sqlite":         func(f *fakeOpenCode) { f.major, f.noSQLiteExit = "2", 127 },
		"sqlite fails":               func(f *fakeOpenCode) { f.major, f.noSQLiteExit = "2", 1 },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeStore(t, "1")
			set(f)
			queue := queued()

			err := f.on().forget(t.Context(), &queue, func() error { return nil })

			require.Error(t, err)
			assert.Equal(t, f.noSQLiteExit == 127, errors.Is(err, ErrNoSQLite), "%v", err)
			assert.Len(t, f.sessions, 3)
			assert.True(t, there(filepath.Join(f.data, "log/opencode.log")))
		})
	}
}

// A table an earlier version wrote, which the delete does not reach, still holds
// the session's words.
func TestOpenCode_ForgetFailsWhereTheDatabaseStillNamesTheSession(t *testing.T) {
	for _, major := range []string{"1", "2"} {
		t.Run(major, func(t *testing.T) {
			f := newFakeStore(t, major)
			f.legacy = "ses_gone"
			queue := queued()

			require.Error(t, f.on().forget(t.Context(), &queue, func() error { return nil }))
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
func TestOpenCode_ForgetAnswersNoRemovalBesideAFork(t *testing.T) {
	f := newFakeStore(t, "1")
	f.titles = []string{"the greeting (fork #1)"}
	queue := queued()

	assert.ErrorIs(t, f.on().forget(t.Context(), &queue, func() error { return nil }), errForked)
	assert.False(t, there(filepath.Join(f.data, "tool-output/tool_gone")), "what can be removed is")
}

func TestOpenCode_ForgetRemovesTheOutputThatNoSessionNames(t *testing.T) {
	for _, major := range []string{"1", "2"} {
		t.Run(major, func(t *testing.T) {
			f := newFakeStore(t, major)
			write(t, filepath.Join(f.data, "shell/p2/sh_cut.out"), "cut")
			write(t, filepath.Join(f.data, "tool-output/tool_cut"), "cut")
			require.NoError(t, os.Symlink("../worktree/file", filepath.Join(f.data, "tool-output/tool_link")))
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

func TestOpenCode_ForgetLeavesEveryOutputWhereTheRowsCannotBeRead(t *testing.T) {
	f := newFakeStore(t, "1")
	f.fail = `"data"`
	queue := queued()

	require.Error(t, f.on().forget(t.Context(), &queue, func() error { return nil }))

	for _, at := range []string{"shell/p1/sh_gone.out", "tool-output/tool_gone", "tool-output/tool_shared"} {
		assert.True(t, there(filepath.Join(f.data, at)), "%s is removed", at)
	}
}

func TestScanner_FindsANameCutByTheEndOfAWrite(t *testing.T) {
	s := &scanner{pattern: outputName, found: map[string]bool{}}
	for _, part := range []string{strings.Repeat("x ", 4<<20) + "sh_ab", "cd.o", "ut end"} {
		_, err := s.Write([]byte(part))
		require.NoError(t, err)
	}

	assert.True(t, s.found["sh_abcd.out"])
}

// newProvider is a provider whose workspace w has opencode's session ses_1
// recorded for the task m.
func newProvider(t *testing.T) *Provider {
	t.Helper()
	p := &Provider{cfg: Config{StateDir: t.TempDir(), Place: "p"}}
	data := p.layout("w", false).data
	require.NoError(t, os.MkdirAll(data, 0o700))
	require.NoError(t, agenthome.KeepRunSession(data, "m", "ses_1"))

	return p
}

func TestProvider_ASessionNeverFoundIsNotTakenAsRemoved(t *testing.T) {
	for name, database := range map[string]string{"no database": "", "a database of another name": "opencode-dev.db"} {
		t.Run(name, func(t *testing.T) {
			p := newProvider(t)
			if database != "" {
				write(t, filepath.Join(p.layout("w", false).data, ".home/.local/share/opencode", database), "x")
			}
			_, err := p.QueueSessions(t.Context(), "w", "a", []string{"m"}, nil)
			require.NoError(t, err)

			require.Error(t, p.ForgetQueued(t.Context(), "w"))

			queue, err := p.readQueue("w")
			require.NoError(t, err)
			assert.Equal(t, []string{"ses_1"}, queue.Sessions)
		})
	}
}

func TestProvider_PutsAFailedRemovalFurtherOffEachTime(t *testing.T) {
	p := newProvider(t)
	_, err := p.QueueSessions(t.Context(), "w", "a", []string{"m"}, nil)
	require.NoError(t, err)

	var waits []time.Duration
	for range 3 {
		require.Error(t, p.ForgetQueued(t.Context(), "w"))
		queue, err := p.readQueue("w")
		require.NoError(t, err)
		waits = append(waits, time.Until(queue.NotBefore).Round(time.Minute))
	}

	assert.Equal(t, []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute}, waits)
	due, err := p.QueuedSessions()
	require.NoError(t, err)
	assert.Empty(t, due)
}

func TestProvider_TriesNothingMoreForASessionThatIsNowhere(t *testing.T) {
	p := newProvider(t)
	require.NoError(t, p.writeQueue("w", SessionQueue{Bot: "a", Sessions: []string{"ses_1"}, Settled: true}))

	due, err := p.QueuedSessions()
	require.NoError(t, err)
	assert.Empty(t, due)
	pending, err := p.PrepareForget(t.Context(), "w")
	assert.False(t, pending)
	assert.ErrorIs(t, err, errUnfound)
}

func TestProvider_OneWorkspacesRemovalHoldsUpNoOthers(t *testing.T) {
	p := newProvider(t)
	defer p.lockForgetting("other")()

	_, err := p.QueueSessions(t.Context(), "w", "a", []string{"m"}, nil)

	require.NoError(t, err)
}

func TestProvider_AQueueThatCannotBeReadStopsNoOtherAndIsNotTakenAsDone(t *testing.T) {
	p := newProvider(t)
	_, err := p.QueueSessions(t.Context(), "w", "a", []string{"m"}, nil)
	require.NoError(t, err)
	write(t, filepath.Join(p.cfg.dir("broken"), queueFile), "{")

	due, err := p.QueuedSessions()

	require.NoError(t, err)
	assert.Equal(t, map[workspace.Name]string{"w": "a"}, due)
	assert.ErrorIs(t, p.ForgetQueued(t.Context(), "broken"), errLost)
	pending, err := p.PrepareForget(t.Context(), "broken")
	assert.False(t, pending)
	assert.ErrorIs(t, err, errLost)
}

// A forgetting asked for again finds the task's record gone with the first.
func TestProvider_QueueSessionsRemembersWhatItQueued(t *testing.T) {
	p := newProvider(t)
	_, err := p.QueueSessions(t.Context(), "w", "a", []string{"m"}, nil)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Join(p.layout("w", false).data, "sessions")))

	recorded, err := p.QueueSessions(t.Context(), "w", "a", []string{"m"}, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"m"}, recorded)
}

func TestOpenCodeStores_RefusesALinkToTheDatabaseFolder(t *testing.T) {
	data := t.TempDir()
	write(t, filepath.Join(data, "worktree/opencode.db"), "x")
	require.NoError(t, os.MkdirAll(filepath.Join(data, ".home/.local/share"), 0o700))
	require.NoError(t, os.Symlink("../../../worktree", filepath.Join(data, ".home/.local/share/opencode")))

	_, err := openCodeStores(layout{data: data, engine: t.TempDir()})

	require.Error(t, err)
}

// opencode names the database of a preview release apart, and the sessions there
// would be passed over in silence.
func TestOpenCodeStores_RefusesADatabaseOfAnotherName(t *testing.T) {
	data := t.TempDir()
	at := filepath.Join(data, ".home/.local/share/opencode")
	write(t, filepath.Join(at, openCodeDatabase), "x")
	write(t, filepath.Join(at, "opencode-dev.db"), "x")

	_, err := openCodeStores(layout{data: data, engine: t.TempDir()})

	require.ErrorContains(t, err, "opencode-dev.db")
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
	// A task begun again keeps its earlier session, and a name of another shape
	// is given to no command.
	require.NoError(t, agenthome.KeepRunSession(data, "gone", "ses_again"))
	require.NoError(t, agenthome.KeepRunSession(data, "gone", "ses_no.shape"))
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
	assert.Equal(t, []string{"ses_again", "ses_chat", "ses_gone"}, queue.Sessions)
	waiting, err := p.QueuedSessions()
	require.NoError(t, err)
	assert.Equal(t, map[workspace.Name]string{name: "a"}, waiting)
}
