package participant_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// bots keeps what was declared, refuses a held name, and fails with
// fail where set.
type bots struct {
	held     map[string]bool
	declared []participant.Declaration
	fail     error
	// foreign is the names held by a Bot of another definition.
	foreign map[string]bool
	// set is each change of engine, in order.
	set []harnessSet
	// models is each change of model, in order, as name:model.
	models []string
	// removed is each Bot removed, in order.
	removed []string
	// waiting, where set, is told when SetHarness or SetModel has begun,
	// and release holds it there until closed: the daemon waiting for a
	// task.
	waiting chan struct{}
	release chan struct{}
	// unready are the kinds the daemon cannot run; the others are ready.
	unready map[participant.WorkspaceKind]bool
	// moved is each change of kind, in no order, and failed the bots
	// whose change fails.
	mu     sync.Mutex
	moved  []kindSet
	failed map[string]error
}

// wait stands for the daemon waiting for the Bot's task.
func (b *bots) wait() {
	if b.waiting == nil {
		return
	}
	select {
	case b.waiting <- struct{}{}:
	default:
	}
	<-b.release

}

// kindMicroVM stands for the second kind of workspace the app will hold
// when a microVM comes back as a provider (#3007): with the host
// sandbox alone, no test could move a bot or the default between kinds.
const kindMicroVM participant.WorkspaceKind = "microvm"

func init() { participant.WorkspaceKinds = append(participant.WorkspaceKinds, kindMicroVM) }

// kindSet is one SetKind.
type kindSet struct {
	name string
	kind participant.WorkspaceKind
}

func (b *bots) Kinds(context.Context) ([]participant.KindStatus, error) {
	if b.fail != nil {
		return nil, b.fail
	}
	var all []participant.KindStatus
	for _, k := range participant.WorkspaceKinds {
		all = append(all, participant.KindStatus{Kind: k, Ready: !b.unready[k]})
	}
	return all, nil
}

func (b *bots) SetKind(_ context.Context, name string, kind participant.WorkspaceKind) error {
	b.wait()
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.failed[name]; err != nil {
		return err
	}
	b.moved = append(b.moved, kindSet{name: name, kind: kind})
	return b.fail
}

// harnessSet is one SetHarness.
type harnessSet struct {
	name, harness string
	hosts         []string
}

func (b *bots) SetHarness(_ context.Context, name, harness string, hosts []string) error {
	if b.fail != nil {
		return b.fail
	}
	b.wait()
	b.set = append(b.set, harnessSet{name: name, harness: harness, hosts: hosts})
	return nil
}

func (b *bots) SetModel(_ context.Context, name, model string) error {
	if b.fail != nil {
		return b.fail
	}
	b.wait()
	b.models = append(b.models, name+":"+model)
	return nil
}

func (b *bots) Remove(_ context.Context, name string) error {
	b.removed = append(b.removed, name)
	delete(b.held, name)
	return b.fail
}

func (b *bots) Holds(_ context.Context, d participant.Declaration) (bool, error) {
	return !b.foreign[d.Name], b.fail
}

func (b *bots) Declare(_ context.Context, d participant.Declaration) error {
	switch {
	case b.fail != nil:
		return b.fail
	case b.held[d.Name]:
		return participant.ErrTaken
	}
	b.held[d.Name] = true
	b.declared = append(b.declared, d)
	return nil
}

func serviceOver(t *testing.T, daemon *bots, options ...participant.Option) participant.Service {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	s := participant.NewService(sqlite.New(db), daemon, options...)
	require.NoError(t, s.EnsureOwner(t.Context(), "Ada"))
	require.NoError(t, s.EnsureOwner(t.Context(), "Ada"))
	return s
}

func TestCreateBot_MakesTheIdentifier(t *testing.T) {
	long := strings.Repeat("a", 62) + " b"
	tests := []struct{ name, display, want string }{
		{"words", " Mira  the Lead! ", "mira-the-lead"},
		{"digit first", "7th", "bot-7th"},
		{"no letter", "미라", "bot"},
		{"the owner's", "Owner", "owner-2"},
		{"too long", long, strings.Repeat("a", 62)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := serviceOver(t, &bots{held: map[string]bool{}})
			got, err := s.CreateBot(t.Context(), participant.NewBot{Name: tt.display})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.ID)
			assert.NoError(t, got.GRN().Validate())
		})
	}
}

func TestCreateBot_SuffixesAHeldIdentifierAndDeclaresTheSOUL(t *testing.T) {
	daemon := &bots{held: map[string]bool{"mira-2": true}}
	s := serviceOver(t, daemon)

	first, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", SOUL: "You lead."})
	require.NoError(t, err)
	second, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	assert.Equal(t, "mira", first.ID)
	assert.Equal(t, "mira-3", second.ID)
	// The owner's SOUL and the app's note are declared apart.
	assert.Equal(t, "You lead.", daemon.declared[0].Soul)
	assert.Equal(t, participant.MemoryNote, daemon.declared[0].Instructions)
	assert.Empty(t, daemon.declared[1].Soul)
	assert.Equal(t, participant.MemoryNote, daemon.declared[1].Instructions)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []participant.Participant{
		first, second, {ID: participant.OwnerID, Kind: participant.KindPerson, Name: "Ada"},
	}, all)
}

func TestCreateBot_LeavesNoParticipantWithoutABot(t *testing.T) {
	down := errors.New("down")
	s := serviceOver(t, &bots{fail: down})

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	assert.ErrorIs(t, err, down)
	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "  "})
	assert.ErrorIs(t, err, participant.ErrNoName)

	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// stuck is a repository that cannot remove.
type stuck struct {
	participant.Repository
	err error
}

func (s stuck) Remove(context.Context, string) error { return s.err }

func TestCreateBot_StopsWhenAParticipantCannotBeRemoved(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	locked := errors.New("locked")
	daemon := &bots{held: map[string]bool{"mira": true}}
	s := participant.NewService(stuck{sqlite.New(db), locked}, daemon)

	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})

	assert.ErrorIs(t, err, locked)
	assert.NotErrorIs(t, err, participant.ErrTaken)
	assert.Empty(t, daemon.declared)
}

func TestCreateBot_FillsTheRoleHarnessAndHostNotGiven(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "Noor", Role: "researcher", Harness: "codex", Internet: []string{"api.openai.com"}})
	require.NoError(t, err)

	assert.Equal(t, "assistant", daemon.declared[0].Role)
	assert.Equal(t, "researcher", daemon.declared[1].Role)

	assert.Equal(t, "claude-code", daemon.declared[0].Harness)
	assert.Equal(t, []string{"api.anthropic.com"}, daemon.declared[0].Internet)
	assert.Equal(t, "codex", daemon.declared[1].Harness)
	assert.Equal(t, []string{"api.openai.com"}, daemon.declared[1].Internet)
}

func TestCreateBot_RefusesAnEngineTheCatalogDoesNotHold(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{
		Name: "Mira", Harness: "gravity", Internet: []string{"example.com"},
	})

	assert.ErrorIs(t, err, engine.ErrUnknown)
	assert.Empty(t, daemon.declared)
}

func TestCreateBot_RefusesABotOnAnEngineWithNoHostsWhenGivenNone(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Harness: "pi"})
	require.ErrorIs(t, err, participant.ErrNoHosts)
	assert.Empty(t, daemon.declared, "a bot that could reach no model is not declared")

	bot, err := s.CreateBot(t.Context(), participant.NewBot{
		Name: "Mira", Harness: "pi", Internet: []string{"openrouter.ai"},
	})
	require.NoError(t, err)
	assert.Equal(t, "pi", bot.Harness)
	assert.Equal(t, "pi", daemon.declared[0].Harness, "the Bot is declared on the engine chosen")
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "pi", all[0].Harness, "the hub keeps the engine with the bot")
}

// The page sends no hosts where the owner named none, so an engine the
// catalog gives none cannot make a bot.
func TestCreateBot_EveryEngineMakesABotWithNoHostsNamed(t *testing.T) {
	// An engine with no hosts is one the app offers no bot on, by the
	// same fact.
	for _, one := range listedEngines(t) {
		t.Run(one.ID, func(t *testing.T) {
			daemon := &bots{held: map[string]bool{}}
			s := serviceOver(t, daemon)

			_, err := s.CreateBot(t.Context(),
				participant.NewBot{Name: "Mira", Harness: one.ID})

			if len(one.Hosts) == 0 {
				assert.ErrorIs(t, err, participant.ErrNoHosts)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, daemon.declared[0].Internet)
		})
	}
}

// The app offers no bot on an engine with no hosts, so which have none
// is said here: the daemon runs no pi, and antigravity's login is in a
// keyring no workspace sees (garam#2635).
func TestEngines_OnlyPiAndAntigravityNameNoHosts(t *testing.T) {
	var none []string
	for _, one := range listedEngines(t) {
		if len(one.Hosts) == 0 {
			none = append(none, one.ID)
		}
	}
	assert.ElementsMatch(t, []string{"antigravity", "pi"}, none)
}

type noCommands struct{}

func (noCommands) Find(string) bool { return false }

func (noCommands) Missing(string) ([]string, bool) { return nil, false }

func (noCommands) Elsewhere([]string) bool { return false }

func (noCommands) Advice([]string) engine.Advice { return engine.AdviceNone }

func TestRetire_RemovesTheBotAndKeepsTheParticipant(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	bot, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Scout"})
	require.NoError(t, err)

	require.NoError(t, s.Retire(t.Context(), bot.ID))

	assert.Equal(t, []string{bot.ID}, daemon.removed, "its Bot was removed")
	all, err := s.List(t.Context())
	require.NoError(t, err)
	ids := []string{}
	for _, p := range all {
		ids = append(ids, p.ID)
	}
	assert.Contains(t, ids, bot.ID, "the participant stays as the record of what it did")
	assert.ErrorIs(t, s.Retire(t.Context(), participant.OwnerID), participant.ErrNotBot, "a person is none to retire")
	assert.ErrorIs(t, s.Retire(t.Context(), "nobody"), participant.ErrUnknown)
}

func TestCreateBot_TakesTheIdentifierItIsGivenOrNone(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})

	first, err := s.CreateBot(t.Context(), participant.NewBot{ID: "mira-k1", Name: "Mira"})
	require.NoError(t, err)
	_, err = s.CreateBot(t.Context(), participant.NewBot{ID: "mira-k1", Name: "Mira"})

	assert.ErrorIs(t, err, participant.ErrTaken)
	assert.Equal(t, "mira-k1", first.ID)
}

func TestRename_ChangesTheNameAloneAndOfABotAlone(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})
	bot, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	require.NoError(t, s.Rename(t.Context(), bot.ID, " Reviewer "))
	assert.ErrorIs(t, s.Rename(t.Context(), participant.OwnerID, "Reviewer"), participant.ErrNotBot)

	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Contains(t, all, participant.Participant{ID: bot.ID, Kind: participant.KindBot, Name: "Reviewer",
		Role: bot.Role, Harness: bot.Harness})
}

// A bot made to require a sandbox is declared so, from the first
// declaration of it.
func TestCreateBot_DeclaresWhetherTheBotRequiresASandbox(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	for _, sandboxed := range []bool{true, false} {
		_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Sandboxed: sandboxed})
		require.NoError(t, err)
	}

	require.Len(t, daemon.declared, 2)
	assert.True(t, daemon.declared[0].Sandboxed)
	assert.False(t, daemon.declared[1].Sandboxed)
}

func listedEngines(t *testing.T) []engine.Engine {
	t.Helper()
	all, err := engine.NewService(noCommands{}, nil).List(t.Context())
	require.NoError(t, err)
	return all
}
