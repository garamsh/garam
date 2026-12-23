package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// keeper is a RecordKeeper whose folders' records a test names, and which remembers its copies.
type keeper struct {
	mu      sync.Mutex
	records map[string][]hostworkspace.Record
	aside   map[string]error
	copyErr error
	// asideAll is why no folder is set aside.
	asideAll error
	unread   int
	copies   []string
	// workspaces are those there are.
	workspaces map[workspace.Name]workspace.Workspace
}

func (k *keeper) Get(_ context.Context, name workspace.Name) (workspace.Workspace, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	ws, ok := k.workspaces[name]
	if !ok {
		return ws, workspace.ErrNotFound
	}
	return ws, nil
}

func (k *keeper) SetAside(_ context.Context, account, _, aside string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := cmp.Or(k.aside[account], k.asideAll); err != nil {
		return err
	}
	return os.MkdirAll(aside, 0o700)
}

func (k *keeper) Records(_ context.Context, _, folder string) ([]hostworkspace.Record, int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.records[folder], k.unread, nil
}

func (k *keeper) CopyRecords(_ context.Context, name workspace.Name, _, folder string, paths []string) (int, int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.copies = append(k.copies, fmt.Sprintf("%s %s %v", name, filepath.Base(folder), paths))
	return len(paths), 0, k.copyErr
}

func (k *keeper) set(change func()) {
	k.mu.Lock()
	defer k.mu.Unlock()
	change()
}

func (k *keeper) copied() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.copies)
}

// movePlace is a place of before: the Bots ada and kai with a message each, one whose name Claude Code
// spells as another's, and the person's own folder.
type movePlace struct {
	state, own, whole string
	k, isolated       *keeper
	mu                sync.Mutex
	shown             error
}

func newMovePlace(t *testing.T) *movePlace {
	t.Helper()
	dir := t.TempDir()
	p := &movePlace{state: filepath.Join(dir, "state"), own: filepath.Join(dir, "own"), whole: filepath.Join(dir, "state", "claude-accounts")}
	require.NoError(t, os.Mkdir(p.own, 0o700))
	p.isolated = &keeper{}
	p.k = &keeper{aside: map[string]error{}, records: map[string][]hostworkspace.Record{p.own: {
		record("a1"), record("k1"), record("x.1"), record("gone"), {Path: "projects/-workspace", Workdir: "-workspace"},
	}}}
	for name, messages := range map[string][]string{"ada": {"a1", "x.1"}, "kai": {"k1", "x-1"}} {
		records := bot.NewMessageRecords(filepath.Join(MessagesDir(p.state), name))
		for _, id := range messages {
			require.NoError(t, records.Create(id, time.Now()))
		}
	}
	return p
}

func record(id string) hostworkspace.Record {
	name := hostworkspace.RecordWorkdir(hostworkspace.ClaudeHarness, "/workspace/tasks/"+id)
	return hostworkspace.Record{Path: "projects/" + name, Workdir: name}
}

func (p *movePlace) setShown(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown = err
}

func (p *movePlace) open(t *testing.T) *LoginMoves {
	t.Helper()
	store := accounts.Open(nil).WithLogins(AccountsDir(p.state), filepath.Join(p.state, "logins"))
	require.NoError(t, store.Adopt(p.whole))
	m, err := NewLoginMoves(LoginMovesOptions{
		StateDir: p.state, Accounts: store, Whole: p.whole, Own: map[string]string{hostworkspace.ClaudeHarness: p.own, "opencode": t.TempDir()},
		Provider: p.k, Isolated: p.isolated, Retry: 10 * time.Millisecond,
		Shown: func(string, string) error {
			p.mu.Lock()
			defer p.mu.Unlock()
			return p.shown
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func (p *movePlace) kept(t *testing.T) keptMoves {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(AccountsDir(p.state), movesFile))
	require.NoError(t, err)
	var kept keptMoves
	require.NoError(t, json.Unmarshal(raw, &kept))
	return kept
}

func ready(t *testing.T, m *LoginMoves, name workspace.Name, botName, account string) {
	t.Helper()
	require.Eventually(t, func() bool { return m.Ready(name, botName, hostworkspace.ClaudeHarness, account) == "" }, 5*time.Second, time.Millisecond)
}

func TestLoginMoves_GivesEachBotTheRecordsOfItsOwnRunsAlone(t *testing.T) {
	p := newMovePlace(t)
	m := p.open(t)
	assert.NotEmpty(t, m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "default"), "it does not run before its records are there")
	ready(t, m, "gb-ada", "ada", "default")
	ready(t, m, "gi-kai", "kai", "default")
	assert.Equal(t, []string{"gb-ada own [projects/-workspace-tasks-a1]"}, p.k.copied())
	assert.Equal(t, []string{"gi-kai own [projects/-workspace-tasks-k1]"}, p.isolated.copied(), "by the provider that keeps the workspace")
	// Of two Bots' one name, of no Bot's message, and of before each task had a folder.
	assert.Equal(t, KeptFolder{Harness: "claude-code", Unknown: 3}, p.kept(t).Folders[p.own])
	require.NoError(t, m.Close())

	// The next start gives it what an older daemon added since; what is there, the provider leaves.
	require.NoError(t, bot.NewMessageRecords(filepath.Join(MessagesDir(p.state), "ada")).Create("a2", time.Now()))
	p.k.set(func() { p.k.records[p.own] = append(p.k.records[p.own], record("a2")) })
	m = p.open(t)
	ready(t, m, "gb-ada", "ada", "default")
	assert.Equal(t, "gb-ada own [projects/-workspace-tasks-a1 projects/-workspace-tasks-a2]", p.k.copied()[1])
}

func TestLoginMoves_WaitsForTheWorkspacesOfBefore(t *testing.T) {
	p := newMovePlace(t)
	p.setShown(fmt.Errorf("%w: process 7", hostworkspace.ErrShown))
	m := p.open(t)
	require.Eventually(t, func() bool {
		return assert.ObjectsAreEqual("the records of its earlier runs wait: a workspace still runs on the folder: process 7",
			m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "default"))
	}, 5*time.Second, time.Millisecond)
	assert.Empty(t, p.k.copied())
	p.setShown(nil)
	ready(t, m, "gb-ada", "ada", "default")
	assert.Len(t, p.k.copied(), 1)
}

func TestLoginMoves_ABotStartsWithoutRecordsThatCannotBeCopiedAndIsGivenThemAtTheNextStart(t *testing.T) {
	for name, fail := range map[string]func(p *movePlace, err error){
		"the copy fails":                 func(p *movePlace, err error) { p.k.set(func() { p.k.copyErr = err }) },
		"what runs there cannot be told": func(p *movePlace, err error) { p.setShown(err) },
	} {
		t.Run(name, func(t *testing.T) {
			p := newMovePlace(t)
			fail(p, errors.New("no space left on device"))
			m := p.open(t)
			ready(t, m, "gb-ada", "ada", "default")
			assert.Equal(t, []string{"ada"}, p.kept(t).Folders[p.own].NotCopied)
			require.NoError(t, m.Close())
			before := len(p.k.copied())
			fail(p, nil)
			m = p.open(t)
			ready(t, m, "gb-ada", "ada", "default")
			assert.Len(t, p.k.copied(), before+1)
			assert.Empty(t, p.kept(t).Folders[p.own].NotCopied)
		})
	}
}

func TestLoginMoves_OnlyTheBotsOfAnAccountThatIsNotSetAsideWait(t *testing.T) {
	p := newMovePlace(t)
	for _, id := range []string{"0a1b", "0c2d"} {
		require.NoError(t, os.MkdirAll(filepath.Join(p.whole, id), 0o700))
	}
	aside := filepath.Join(p.state, "set-aside", "claude-code", "0c2d")
	p.k.records[aside] = []hostworkspace.Record{record("a1")}
	p.k.aside["0a1b"] = hostworkspace.ErrShown
	m := p.open(t)
	ready(t, m, "gb-ada", "ada", "0c2d")
	assert.Contains(t, p.k.copied(), "gb-ada 0c2d [projects/-workspace-tasks-a1]", "a Bot's records of an account it left go with it")
	assert.Contains(t, m.Ready("gb-kai", "kai", hostworkspace.ClaudeHarness, "0a1b"), "still runs on the folder")
	assert.Empty(t, p.isolated.copied())
	held := filepath.Join(p.whole, "0a1b")
	assert.Equal(t, []string{"ada"}, p.kept(t).Folders[held].NotCopied, "what may be there of a Bot that runs without it is said")

	// The held folder is copied from at the workspace's next start, and not while it runs.
	p.k.set(func() {
		delete(p.k.aside, "0a1b")
		p.k.records[filepath.Join(filepath.Dir(aside), "0a1b")] = []hostworkspace.Record{record("a1")}
		p.k.workspaces = map[workspace.Name]workspace.Workspace{"gb-ada": {Status: workspace.Status{Phase: workspace.PhaseRunning}}}
	})
	ready(t, m, "gb-kai", "kai", "0a1b")
	assert.Empty(t, m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "0c2d"))
	assert.NotContains(t, p.k.copied(), "gb-ada 0a1b [projects/-workspace-tasks-a1]")
	p.k.set(func() { p.k.workspaces = nil })
	assert.NotEmpty(t, m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "0c2d"))
	ready(t, m, "gb-ada", "ada", "0c2d")
	assert.Contains(t, p.k.copied(), "gb-ada 0a1b [projects/-workspace-tasks-a1]")
	assert.Empty(t, p.kept(t).Folders[held].NotCopied)
}

// A Bot moved to another account asks for its workspace while the one before still ends.
func TestLoginMoves_CopiesNothingWhileTheWorkspaceEndsAndEverythingOnceItEnded(t *testing.T) {
	for name, wait := range map[string]struct {
		phase workspace.Phase
		err   error
		why   string
	}{
		"it ends":                    {workspace.PhaseStopping, nil, "the workspace ends before"},
		"it has not ended after all": {workspace.PhaseStopped, fmt.Errorf("%w: gb-ada", hostworkspace.ErrRuns), "wait: the workspace runs"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newMovePlace(t)
			require.NoError(t, os.MkdirAll(filepath.Join(p.whole, "0a1b"), 0o700))
			p.k.asideAll = hostworkspace.ErrShown
			m := p.open(t)
			ready(t, m, "gb-ada", "ada", "default")
			aside := m.asideOf("0a1b")
			p.k.set(func() {
				p.k.asideAll, p.k.copyErr = nil, wait.err
				p.k.records[aside] = []hostworkspace.Record{record("a1")}
				p.k.workspaces = map[workspace.Name]workspace.Workspace{"gb-ada": {Status: workspace.Status{Phase: wait.phase}}}
			})
			require.Eventually(t, func() bool {
				return strings.Contains(m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "default"), wait.why)
			}, 5*time.Second, time.Millisecond)
			for _, folder := range []string{p.own, aside} {
				assert.Empty(t, p.kept(t).Folders[folder].NotCopied, "it is not kept back, it waits")
			}
			p.k.set(func() {
				p.k.workspaces["gb-ada"] = workspace.Workspace{Status: workspace.Status{Phase: workspace.PhaseStopped}}
				p.k.copyErr = nil
			})
			require.NotEmpty(t, m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "default"))
			ready(t, m, "gb-ada", "ada", "default")
			assert.Contains(t, p.k.copied(), "gb-ada 0a1b [projects/-workspace-tasks-a1]")
			assert.Empty(t, p.kept(t).Folders[aside].NotCopied)
		})
	}
}

func TestLoginMoves_ABotWhoseWorkspaceRanOnAHeldAccountWaitsForIt(t *testing.T) {
	p := newMovePlace(t)
	require.NoError(t, os.MkdirAll(filepath.Join(p.whole, "My_acct"), 0o700))
	for name, label := range map[workspace.Name]string{"gb-ada": "My_acct", "gb-kai": "default"} {
		if p.k.workspaces == nil {
			p.k.workspaces = map[workspace.Name]workspace.Workspace{}
		}
		p.k.workspaces[name] = workspace.Workspace{Spec: workspace.Spec{Labels: map[string]string{hostworkspace.LabelAccount: label}}}
	}
	p.k.asideAll = hostworkspace.ErrShown
	m := p.open(t)
	ready(t, m, "gb-kai", "kai", "default")
	require.Eventually(t, func() bool {
		return strings.Contains(m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "default"), "its earlier account")
	}, 5*time.Second, time.Millisecond)
	p.k.set(func() { p.k.asideAll = nil })
	ready(t, m, "gb-ada", "ada", "default")
}

func TestLoginMoves_ABotMadeAnewWithADeletedBotsNameIsGivenNoneOfItsRecords(t *testing.T) {
	p := newMovePlace(t)
	m := p.open(t)
	// Another Bot's question has the folder read while the deleted Bot is there.
	ready(t, m, "gb-kai", "kai", "default")
	messages := filepath.Join(MessagesDir(p.state), "ada")
	require.NoError(t, os.RemoveAll(messages))
	require.NoError(t, bot.NewMessageRecords(messages).Create("new", time.Now()))
	ready(t, m, "gb-ada-anew", "ada", "default")
	assert.Equal(t, []string{"gb-kai own [projects/-workspace-tasks-k1]"}, p.k.copied())
}

func TestLoginMoves_AWorkspaceMadeAnewIsGivenItsRecordsAgain(t *testing.T) {
	p := newMovePlace(t)
	m := p.open(t)
	ready(t, m, "gb-ada", "ada", "default")
	assert.Empty(t, m.Ready("gb-ada", "ada", hostworkspace.ClaudeHarness, "default"))
	m.Forget("gb-ada")
	ready(t, m, "gb-ada", "ada", "default")
	assert.Len(t, p.k.copied(), 2)
}

func TestLoginMoves_AnAccountsFolderLeftBehindIsCopiedFromAndKept(t *testing.T) {
	p := newMovePlace(t)
	left := filepath.Join(p.whole, "0a1b")
	require.NoError(t, os.MkdirAll(left, 0o700))
	p.k.aside["0a1b"] = fmt.Errorf("%w: it is there again", hostworkspace.ErrLeftBehind)
	p.k.records[left] = []hostworkspace.Record{record("a1")}
	m := p.open(t)
	ready(t, m, "gb-ada", "ada", "0a1b")
	assert.Contains(t, p.k.copied(), "gb-ada 0a1b [projects/-workspace-tasks-a1]")
	assert.Equal(t, KeptFolder{Harness: "claude-code", Account: "0a1b", LeftBehind: true}, p.kept(t).Folders[left])
	require.DirExists(t, left)
}

func TestLoginMoves_KnowsTheEngineThatKeepsItsLoginAmongItsConversations(t *testing.T) {
	m := newMovePlace(t).open(t)
	assert.True(t, m.OwnLogin("opencode"))
	assert.False(t, m.OwnLogin("claude-code"))
	assert.False(t, m.OwnLogin("codex"))
	assert.False(t, m.OwnLogin("antigravity"))
	assert.Empty(t, m.Ready("gb-ada", "ada", "opencode", "default"), "nothing of it is copied")
}
