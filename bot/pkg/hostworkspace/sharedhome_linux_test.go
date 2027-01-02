package hostworkspace

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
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

// Deleting a chat forgets its messages and then removes its workspace for good. What each engine
// keeps of the chat is in the chat's own folders and goes; what the chat made in the home stays.
func TestSharedHome_RemovingAChatLeavesNoEngineRecordOfItAndKeepsWhatItMadeInTheHome(t *testing.T) {
	requireSandbox(t)
	const said = "SAID-IN-THE-CHAT"
	for harness, records := range map[string][]string{
		ClaudeHarness: {
			".home/.claude/projects/-workspace-conversations-c1/s1.jsonl",
			".home/.claude/history.jsonl",
			".claude/conversations/s1.jsonl",
			".claude-adapter/s1.json",
		},
		"codex":    {".home/.codex/sessions/2027/rollout-1.jsonl", ".home/.codex/history.jsonl", ".home/.codex/state_5.sqlite"},
		"opencode": {".home/.local/share/opencode/" + openCodeDatabase, ".home/.local/share/opencode/tool-output/tool_1"},
	} {
		t.Run(harness, func(t *testing.T) {
			cfg := loginsConfig(t, anOwner(t))
			cfg.Engines["opencode"] = Engine{Entrypoint: cfg.Entrypoint}
			p := newTestProvider(t, cfg)
			running(t, p, "lead", engineSpec(harness, ""))
			chat := engineSpec(harness, "")
			chat.HomeOf = "lead"
			running(t, p, "chat", chat)
			for _, record := range records {
				at := "/workspace/" + record
				inside(t, p, "chat", "mkdir -p $(dirname "+at+") && echo "+said+" > "+at)
			}
			inside(t, p, "chat", "mkdir -p /workspace/conversations/c1 && echo made > /workspace/conversations/c1/made")
			stop(t, p, "chat")

			require.NoError(t, p.ForgetRuns(t.Context(), "chat", nil, []string{"c1"}))
			require.NoError(t, p.RemoveFolder(t.Context(), "chat", Removal{Permanent: true, Conversations: true}))

			require.NoError(t, filepath.WalkDir(p.cfg.StateDir, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || !entry.Type().IsRegular() {
					return err
				}
				body, err := os.ReadFile(path)
				assert.NotContains(t, string(body), said, path)

				return err
			}))
			assert.Equal(t, "made\n", inside(t, p, "lead", "cat /workspace/conversations/c1/made"))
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
		assert.Equal(t, v1alpha1.Name("gi-lead"), homeOfChat(t, p))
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

// homeOfChat is the home the record of the workspace "chat" names.
func homeOfChat(t *testing.T, p *Provider) v1alpha1.Name {
	t.Helper()
	home, err := p.cfg.homeOf("chat")
	require.NoError(t, err)

	return home
}

// named is the spec of a Bot's workspace, whose runs make its repository ready.
func named(uid string) v1alpha1.Spec {
	return v1alpha1.Spec{Resources: resources, Labels: map[string]string{LabelBotName: "bot", LabelBotUID: uid}}
}

// keptFromTheChat fails where the chat can write what its Bot's git runs.
func keptFromTheChat(t *testing.T, p *Provider) {
	t.Helper()
	inside(t, p, "chat", "! { echo '[x]' >> /workspace/repo/.git/config; } 2>/dev/null && "+
		"! { touch /workspace/repo/.git/hooks/post-checkout; } 2>/dev/null")
}

func TestSharedHome_AChatStartingFirstAfterARunWithNoSandboxWritesNoConfiguration(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	on := opening(&cfg)
	p := newTestProvider(t, cfg)
	lead := named(openBot)
	running(t, p, "lead", lead)
	stop(t, p, "lead")
	open := named(openBot)
	open.Labels[LabelUnisolated] = "true"
	_, _, err := p.Create(t.Context(), "lead", open)
	require.NoError(t, err)
	startAndStop(t, p, "lead")
	on.Store(false)
	require.NoFileExists(t, filepath.Join(p.cfg.dir("lead"), workReadyFile), "control")

	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead"})
	_, _, err = p.Create(t.Context(), "lead", lead)
	require.NoError(t, err)
	_, err = p.Start(t.Context(), "lead")
	require.NoError(t, err)
	waitPhase(t, p, "lead", v1alpha1.PhaseRunning)

	keptFromTheChat(t, p)
}

func TestSharedHome_AChatStartingWhereThereIsNoRepositoryWritesNoConfiguration(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "lead", named("uid"))
	stop(t, p, "lead")
	require.NoError(t, os.RemoveAll(filepath.Join(p.layout("lead", false).data, workFolder)))
	require.NoError(t, os.Remove(filepath.Join(p.cfg.dir("lead"), workReadyFile)))

	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead"})

	keptFromTheChat(t, p)
	_, err := p.Start(t.Context(), "lead")
	require.NoError(t, err)
	waitPhase(t, p, "lead", v1alpha1.PhaseRunning)
	keptFromTheChat(t, p)
}

// What a chat began beside a configuration that was not the provider's may write the next one too.
func TestSharedHome_NoConfigurationIsTakenAsKeptWhileAChatRunsThatBeganBeforeIt(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "lead", named("uid"))
	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead"})
	stop(t, p, "lead")
	marker := filepath.Join(p.cfg.dir("lead"), workReadyFile)
	require.NoError(t, os.Remove(marker))

	_, err := p.Start(t.Context(), "lead")
	require.NoError(t, err)
	waitPhase(t, p, "lead", v1alpha1.PhaseRunning)

	assert.NoFileExists(t, marker)
	stop(t, p, "chat")
	stop(t, p, "lead")
	startAndStop(t, p, "lead")
	assert.FileExists(t, marker, "control: nothing runs")
}

// A chat that starts while its Bot runs leaves the repository in that run's hands.
func TestSharedHome_AChatReadiesNoRepositoryThatARunHasInHand(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "lead", named("uid"))
	require.NoError(t, os.Remove(filepath.Join(p.cfg.dir("lead"), workReadyFile)))
	config := filepath.Join(p.layout("lead", false).data, gitFolder, "config")
	before, err := os.Stat(config)
	require.NoError(t, err)

	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead", Labels: map[string]string{LabelBotName: "bot"}})

	after, err := os.Stat(config)
	require.NoError(t, err)
	assert.True(t, os.SameFile(before, after))
}

// The Bot's start holds its account and takes its home's lock, a sign-in waits for the account, and a
// chat's start reads both: in another order the three hold one another.
func TestSharedHome_ABotsStartASignInAndAChatsStartAllEnd(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "lead", named("uid"))
	running(t, p, "chat", v1alpha1.Spec{HomeOf: "lead"})
	stop(t, p, "chat")
	stop(t, p, "lead")
	starting, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	spawn := p.spawn
	p.spawn = func(args []string, dir string) (runnerProcess, error) {
		if dir == p.cfg.runnerDir("lead") {
			once.Do(func() {
				close(starting)
				<-resume
			})
		}

		return spawn(args, dir)
	}
	account := p.accounts.of(harnessOf(named("uid")) + "/")
	done := make(chan error, 3)
	go func() {
		_, err := p.Start(t.Context(), "lead")
		done <- err
	}()
	<-starting
	go func() {
		account.Lock()
		defer account.Unlock()
		done <- nil
	}()
	require.Eventually(t, func() bool {
		if !account.TryRLock() {
			return true
		}
		account.RUnlock()

		return false
	}, 5*time.Second, time.Millisecond, "the sign-in waits")
	go func() {
		_, err := p.Start(t.Context(), "chat")
		done <- err
	}()
	// The chat's start gets as far as it can.
	time.Sleep(200 * time.Millisecond)
	close(resume)

	for range 3 {
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(15 * time.Second):
			// No cleanup ends either: their locks are among these.
			panic("the Bot's start, the sign-in and the chat's start hold one another")
		}
	}
}

// A daemon that ended between the move and the renaming asks again, and the folder is no longer under
// the old name.
func TestSharedHome_AMoveCutShortStillTellsTheChatsTheNewName(t *testing.T) {
	public, isolated := twoPlaces(t)
	workedIn(t, isolated, "gi-lead", "data/work.txt", time.Now())
	require.NoError(t, os.MkdirAll(public.cfg.dir("chat"), 0o700))
	require.NoError(t, public.cfg.save("chat", record{Spec: v1alpha1.Spec{HomeOf: "gb-lead"}}))

	_, err := isolated.Take(t.Context(), public, "gb-lead", "gi-lead")

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.Name("gi-lead"), homeOfChat(t, public))
}

// A chat whose record cannot be read is not one with data of its own.
func TestSharedHome_AWorkspaceWhoseRecordCannotBeReadStartsOnNoLayout(t *testing.T) {
	p := newTestProvider(t, testConfig(t))
	require.NoError(t, os.MkdirAll(p.cfg.dir("chat"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(p.cfg.dir("chat"), recordFile), []byte("{"), 0o600))

	_, err := p.cfg.homeOf("chat")

	assert.Error(t, err)
	assert.Error(t, p.layout("chat", false).err)
	_, err = p.layOut("chat", v1alpha1.Spec{})
	assert.Error(t, err)
}

func TestSharedHome_AChatsFolderIsListedAsItsOwnAndNotItsBots(t *testing.T) {
	p := newTestProvider(t, testConfig(t))
	for name, spec := range map[v1alpha1.Name]v1alpha1.Spec{"lead": {}, "chat": {HomeOf: "lead"}} {
		require.NoError(t, os.MkdirAll(p.cfg.dir(name), 0o700))
		require.NoError(t, p.cfg.save(name, record{Spec: spec}))
	}

	folders, err := p.Folders(t.Context())

	require.NoError(t, err)
	assert.ElementsMatch(t, []Folder{
		{Name: "lead", Path: filepath.Join(p.cfg.dir("lead"), "data")},
		{Name: "chat", Path: p.cfg.dir("chat")},
	}, folders)
}

func TestSharedHome_AChatStartsUnderTheLockThatKeepsItsBotsData(t *testing.T) {
	p := familyOf(t)
	stop(t, p, "chat")
	home := p.homes.of("lead")
	var held atomic.Bool
	spawn := p.spawn
	p.spawn = func(args []string, dir string) (runnerProcess, error) {
		if dir == p.cfg.runnerDir("chat") {
			free := home.TryLock()
			if free {
				home.Unlock()
			}
			held.Store(!free)
		}

		return spawn(args, dir)
	}

	_, err := p.Start(t.Context(), "chat")

	require.NoError(t, err)
	assert.True(t, held.Load())
}

// A removal cut short leaves parts of the Bot's folder where they were to go from.
func TestSharedHome_NoChatStartsWhileItsBotsFolderIsNotWhole(t *testing.T) {
	p := familyOf(t)
	stop(t, p, "chat")
	stop(t, p, "lead")
	require.NoError(t, os.Mkdir(stagedIn(p.cfg.dir("lead"), ""), 0o700))

	_, err := p.Start(t.Context(), "chat")

	assert.ErrorContains(t, err, "not whole")
}

func TestSharedHome_AChatsRunTakenOverIsOneOfItsBots(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	cfg.Entrypoint, cfg.RunnerVersion = []string{cfg.Helper, "adapter"}, "1.0"
	u, started := &units{}, cfg
	cfg.StartRunner = u.start(t, &started)
	before := newTestProvider(t, cfg)
	running(t, before, "lead", v1alpha1.Spec{Labels: map[string]string{LabelBotUID: "the-bot"}})
	running(t, before, "chat", v1alpha1.Spec{HomeOf: "lead", Labels: map[string]string{LabelBotUID: "the-chat"}})
	require.NoError(t, before.Close())

	p := newTestProvider(t, cfg)

	require.NotNil(t, runOf(p, "chat"))
	assert.Equal(t, "the-bot", runOf(p, "chat").bot)
}
