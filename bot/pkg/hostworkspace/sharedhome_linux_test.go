package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// inside runs script in the workspace and answers what it printed.
func inside(t *testing.T, p *Provider, name v1alpha1.Name, script string) string {
	t.Helper()
	code, out := run(t, p, name, "sh", "-c", script)
	require.Zero(t, code, "%s in %s: %s", script, name, out)

	return out
}

// familyOf makes a lead and a chat that shares its data volume, both running.
func familyOf(t *testing.T) *Provider {
	t.Helper()
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "lead", v1alpha1.Spec{})
	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead"})

	return p
}

func TestSharedHome_AChatReadsAtOnceWhatItsBotWrote(t *testing.T) {
	p := familyOf(t)

	inside(t, p, "lead", "echo remembered > /workspace/memory && echo home > /workspace/.home/seen")

	assert.Equal(t, "remembered\nhome\n", inside(t, p, "chat", "cat /workspace/memory /workspace/.home/seen"))
}

func TestSharedHome_NeitherSeesWhatIsTheOthersOwn(t *testing.T) {
	p := familyOf(t)
	own := []string{"/tmp/mine", "/run/mine", "/workspace/.claude/mine", "/workspace/.claude-adapter/mine", "/workspace/.home/.claude/mine"}
	for _, file := range own {
		t.Run(file, func(t *testing.T) {
			inside(t, p, "lead", "echo lead > "+file)
			assert.Equal(t, "", inside(t, p, "chat", "cat "+file+" 2>/dev/null || true"), "the chat reads its bot's")

			inside(t, p, "chat", "echo chat > "+file)
			assert.Equal(t, "lead\n", inside(t, p, "lead", "cat "+file), "the bot has the chat's")
		})
	}
}

func TestSharedHome_NoRunRemovesWhatTheOthersOwnFoldersAreLaidOver(t *testing.T) {
	p := familyOf(t)

	for _, name := range []v1alpha1.Name{"lead", "chat"} {
		inside(t, p, name, "! mv /workspace/.claude /workspace/moved 2>/dev/null && ! mv /workspace/.claude-adapter /workspace/moved 2>/dev/null")
	}
}

func TestSharedHome_ALinkInPlaceOfAnOwnFolderIsSetAside(t *testing.T) {
	p := familyOf(t)
	require.NoError(t, p.Delete(t.Context(), "chat"))
	stop(t, p, "lead")
	data := p.layout("lead", false).data
	require.NoError(t, os.RemoveAll(filepath.Join(data, ".claude")))
	require.NoError(t, os.Symlink("elsewhere", filepath.Join(data, ".claude")))

	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead"})

	info, err := os.Lstat(filepath.Join(data, ".claude"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestSharedHome_DeletingAChatKeepsWhatItShared(t *testing.T) {
	p := familyOf(t)
	inside(t, p, "chat", "echo kept > /workspace/memory && echo kept > /workspace/.home/seen")

	require.NoError(t, p.Delete(t.Context(), "chat"))

	assert.Equal(t, "kept\nkept\n", inside(t, p, "lead", "cat /workspace/memory /workspace/.home/seen"))
}

func TestSharedHome_ABotIsNotDeletedWhileAChatOfItRuns(t *testing.T) {
	p := familyOf(t)
	stop(t, p, "lead")
	data := p.layout("lead", false).data

	assert.ErrorIs(t, p.Delete(t.Context(), "lead"), v1alpha1.ErrConflict)
	assert.ErrorIs(t, p.RemoveFolder(t.Context(), "lead", Removal{Permanent: true}), v1alpha1.ErrConflict)
	assert.DirExists(t, data)

	stop(t, p, "chat")
	require.NoError(t, p.Delete(t.Context(), "lead"))
	_, err := p.Start(t.Context(), "chat")
	assert.ErrorIs(t, err, v1alpha1.ErrNotFound)
	assert.NoDirExists(t, data, "a chat that cannot start makes no folder of its bot's")
}

func TestSharedHome_AChatsSizeHoldsNothingOfItsBots(t *testing.T) {
	p := familyOf(t)
	inside(t, p, "lead", "head -c 1000000 /dev/zero > /workspace/large && head -c 1000000 /dev/zero > /workspace/.home/large")

	size, err := p.Size(t.Context(), "chat")

	require.NoError(t, err)
	assert.Less(t, size, int64(1000000))
}

func TestSharedHome_NothingIsProvedOfAFolderAChatWritesIn(t *testing.T) {
	p := familyOf(t)
	stop(t, p, "lead")

	_, _, err := p.Unsaved(t.Context(), "lead")
	assert.ErrorIs(t, err, ErrRunning)
	_, _, err = p.Unsaved(t.Context(), "chat")
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)

	stop(t, p, "chat")
	_, before, err := p.Unsaved(t.Context(), "lead")
	require.NoError(t, err)
	startAndStop(t, p, "chat")

	assert.ErrorIs(t, p.DeleteChecked(t.Context(), "lead", before), ErrChanged)
}

func TestSharedHome_NoWorkIsCarriedToOrFromAChat(t *testing.T) {
	p := familyOf(t)
	running(t, p, "worker", v1alpha1.Spec{})

	_, err := p.CloneRepository(t.Context(), p, "chat", "worker", Clone{Folder: "repo", Branch: "main", Name: "copy"})
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
	_, err = p.CloneRepository(t.Context(), p, "lead", "chat", Clone{Folder: "repo", Branch: "main", Name: "copy"})
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
	_, err = p.BringBack(t.Context(), p, "chat", "worker", Bring{Clone: "copy", Branch: "main", As: "w-1"})
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
}

func TestSharedHome_ABotsFolderIsNotMovedWhileAChatOfItRuns(t *testing.T) {
	p := familyOf(t)

	_, err := p.Take(t.Context(), p, "lead", "moved")

	assert.ErrorIs(t, err, v1alpha1.ErrConflict)
	assert.DirExists(t, p.layout("lead", false).data)
}

// A chat with no sandbox writes the repository's configuration, so no run of
// its bot takes it as kept while one goes on.
func TestSharedHome_AChatWithNoSandboxLeavesTheRepositoryToBeReadiedAgain(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	opening(&cfg)
	p := newTestProvider(t, cfg)
	lead := v1alpha1.Spec{Labels: map[string]string{LabelBotName: "bot", LabelBotUID: openBot}}
	running(t, p, "lead", lead)
	marker := filepath.Join(p.cfg.dir("lead"), workReadyFile)
	require.FileExists(t, marker, "control: a run in a sandbox keeps the configuration")

	chat := unisolatedSpec(openBot)
	chat.HomeOf = "lead"
	running(t, p, "chat", chat)
	assert.NoFileExists(t, marker)

	stop(t, p, "lead")
	startAndStop(t, p, "lead")
	assert.NoFileExists(t, marker, "the chat still runs")
}

// A worker that never ran has a folder for a clone, and is no workspace whose
// data another may have.
func TestSharedHome_NoChatIsMadeOfAWorkspaceThatIsNotMade(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	require.NoError(t, p.unmade(t.Context(), "worker", map[string]string{LabelBotName: "w", LabelBotUID: "uid"}))

	_, _, err := p.Create(t.Context(), "chat", v1alpha1.Spec{Resources: resources, HomeOf: "worker"})

	assert.ErrorIs(t, err, v1alpha1.ErrNotFound)
}

// A chat that starts between the bot's run looking for one and writing down
// that its repository was kept would have that taken as kept.
func TestSharedHome_NoChatStartsWhileTheBotsRepositoryIsReadied(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	lead := v1alpha1.Spec{Labels: map[string]string{LabelBotName: "bot"}}
	running(t, p, "lead", lead)
	home := p.homes.of("lead")
	home.RLock()
	done := make(chan error, 1)

	go func() { done <- p.readyWork("lead", lead, p.layout("lead", false)) }()

	assert.Never(t, func() bool { return len(done) > 0 }, 200*time.Millisecond, 10*time.Millisecond)
	home.RUnlock()
	require.NoError(t, <-done)
}

func TestSharedHome_AChatOfABotThatCameToShareDoesNotStart(t *testing.T) {
	p := familyOf(t)
	running(t, p, "other", v1alpha1.Spec{})
	stop(t, p, "chat")
	stop(t, p, "lead")
	require.NoError(t, p.Delete(t.Context(), "lead"))
	running(t, p, "lead", v1alpha1.Spec{HomeOf: "other"})

	_, err := p.Start(t.Context(), "chat")

	assert.ErrorIs(t, err, v1alpha1.ErrInvalid)
}

func TestSharedHome_ForgettingAChatsRunsLeavesItsBotsEngineRecords(t *testing.T) {
	p := familyOf(t)
	record := func(parts ...string) string {
		file := filepath.Join(append(parts, "projects", "-workspace-conversations-c1", "s1.jsonl")...)
		write(t, file, "x")

		return file
	}
	lead, chat := p.layout("lead", false), p.layout("chat", false)
	bots := record(lead.data, ".claude")
	rollout := filepath.Join(lead.data, ".home", ".codex", "sessions", "rollout-1.jsonl")
	write(t, rollout, `{"payload":{"cwd":"/workspace/conversations/c1"}}`+"\n")
	own := record(chat.sharedFolder(".claude", "claude"))

	require.NoError(t, p.ForgetRuns(t.Context(), "chat", nil, []string{"c1"}))

	assert.NoFileExists(t, own)
	assert.FileExists(t, bots)
	assert.FileExists(t, rollout)
}

func TestSharedHome_AChatsOpenCodeDatabaseIsInItsEngineFolderAlone(t *testing.T) {
	p := familyOf(t)
	lead, chat := p.layout("lead", false), p.layout("chat", false)
	write(t, filepath.Join(lead.data, ".home/.local/share/opencode", openCodeDatabase), "x")
	write(t, filepath.Join(chat.engine, openCodeDatabase), "x")

	stores, err := openCodeStores(chat)

	require.NoError(t, err)
	require.Len(t, stores, 1)
	assert.Equal(t, chat.engine, stores[0].root)
}

// A removal of a chat's folder is how a person deletes one chat, and the bot's files stay.
func TestSharedHome_RemovingAChatsFolderKeepsWhatItShared(t *testing.T) {
	for name, permanent := range map[string]bool{"to the trash": false, "for good": true} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", filepath.Join(filepath.Dir(t.TempDir()), "xdg"))
			p := familyOf(t)
			inside(t, p, "lead", "echo kept > /workspace/memory && echo kept > /workspace/.home/seen && echo kept > /workspace/.claude/own")
			inside(t, p, "chat", "echo chat > /workspace/.claude/own")
			stop(t, p, "chat")

			require.NoError(t, p.RemoveFolder(t.Context(), "chat", Removal{Permanent: permanent}))

			assert.Equal(t, "kept\nkept\nkept\n", inside(t, p, "lead", "cat /workspace/memory /workspace/.home/seen /workspace/.claude/own"))
		})
	}
}

// A bot's folder that moves between the two places of its egress takes the names its chats know it by.
func TestSharedHome_AChatNamesItsBotsFolderByTheNameItMovedTo(t *testing.T) {
	public, isolated := twoPlaces(t)
	workedIn(t, public, "gb-lead", "data/work.txt", time.Now())
	for _, p := range []*Provider{public, isolated} {
		require.NoError(t, os.MkdirAll(p.cfg.dir("chat"), 0o700))
		require.NoError(t, p.cfg.save("chat", record{Spec: v1alpha1.Spec{HomeOf: "gb-lead"}}))
	}

	_, err := isolated.Take(t.Context(), public, "gb-lead", "gi-lead")

	require.NoError(t, err)
	for _, p := range []*Provider{public, isolated} {
		assert.Equal(t, v1alpha1.Name("gi-lead"), p.cfg.homeOf("chat"))
	}
}

// A chat goes by the one entry that names the bot it works for, and is one of that bot's runs.
func TestSharedHome_AChatWithNoSandboxGoesByItsBotsEntry(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	on := opening(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "lead", unisolatedSpec(openBot))
	chat := unisolatedSpec("the-chat")
	chat.HomeOf = "lead"

	running(t, p, "chat", chat)
	stop(t, p, "lead")

	assert.True(t, runOf(p, "chat").made.Unsandboxed)
	assert.True(t, p.RunsOpen(openBot), "the bot's chat runs with no sandbox")
	require.NoError(t, p.Isolate(func(uid string) bool { return uid == openBot }))
	assert.True(t, p.RunsOpen(openBot), "kept for its bot")

	on.Store(false)
	require.NoError(t, p.Isolate(func(string) bool { return false }))
	assert.Eventually(t, func() bool { return !p.RunsOpen(openBot) }, 10*time.Second, 10*time.Millisecond)
}

func TestSharedHome_AChatsOwnEntryOpensNothing(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	opening(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "lead", v1alpha1.Spec{Labels: map[string]string{LabelBotUID: "isolated"}})
	chat := unisolatedSpec(openBot)
	chat.HomeOf = "lead"

	_, _, err := p.Create(t.Context(), "chat", chat)

	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Delete(t.Context(), "chat") })
	waitPhase(t, p, "chat", v1alpha1.PhaseFailed)
}

// A chat whose Bot's record is gone is no Bot's run, whatever the PC's entries answer of no identity.
func TestSharedHome_AChatOfAFolderThatIsGoneRunsNoneOpen(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	opening(&cfg)
	cfg.Unisolates = func(string) bool { return true }
	p := newTestProvider(t, cfg)
	spec := unisolatedSpec(openBot)
	require.True(t, p.opened(spec), "control")

	spec.HomeOf = "gone"

	assert.False(t, p.opened(spec))
}
