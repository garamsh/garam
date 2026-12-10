package participant_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var given = participant.Declaration{
	Name: "mira", ID: "d1", Role: "lead", Instructions: "You lead.\n\n" + participant.MemoryNote,
	Harness: "codex", Internet: []string{"api.openai.com"}, Size: "large", SessionFiles: true,
}

// interrupted is a database as an app killed between keeping Mira and
// declaring their Bot leaves it.
func interrupted(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, sqlite.New(db).AddBot(t.Context(), participant.Participant{
		ID: "mira", Kind: participant.KindBot, Name: "Mira", Role: "lead", SOUL: "You lead.",
	}, given))
	return db
}

func ids(t *testing.T, s participant.Service) []string {
	t.Helper()
	all, err := s.List(t.Context())
	require.NoError(t, err)
	got := make([]string, 0, len(all))
	for _, p := range all {
		got = append(got, p.ID)
	}
	return got
}

func TestRepair_DeclaresTheMissingBotOnce(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := participant.NewService(sqlite.New(interrupted(t)), daemon)

	require.NoError(t, s.Repair(t.Context()))
	require.NoError(t, s.Repair(t.Context()))

	assert.Equal(t, []participant.Declaration{given}, daemon.declared)
	assert.Equal(t, []string{"mira"}, ids(t, s))
}

func TestRepair_KeepsTheParticipantWhileTheDaemonIsUnreachable(t *testing.T) {
	down := errors.New("down")
	daemon := &bots{held: map[string]bool{}, fail: down}
	s := participant.NewService(sqlite.New(interrupted(t)), daemon)

	assert.ErrorIs(t, s.Repair(t.Context()), down)
	assert.Equal(t, []string{"mira"}, ids(t, s))

	daemon.fail = nil
	require.NoError(t, s.Repair(t.Context()))
	assert.Equal(t, []participant.Declaration{given}, daemon.declared)
}

func TestRepair_KeepsABotThatWasDeclared(t *testing.T) {
	daemon := &bots{held: map[string]bool{"mira": true}}
	s := participant.NewService(sqlite.New(interrupted(t)), daemon)

	require.NoError(t, s.Repair(t.Context()))

	assert.Empty(t, daemon.declared)
	assert.Equal(t, []string{"mira"}, ids(t, s))
}

func TestRepair_CreatesAgainABotWhoseNameAnotherHolds(t *testing.T) {
	daemon := &bots{held: map[string]bool{"mira": true}, foreign: map[string]bool{"mira": true}}
	s := participant.NewService(sqlite.New(interrupted(t)), daemon)

	require.NoError(t, s.Repair(t.Context()))

	want := given
	want.Name = "mira-2"
	assert.Equal(t, []participant.Declaration{want}, daemon.declared)
	assert.Equal(t, []string{"mira-2"}, ids(t, s))
}

// slow declares only once told to.
type slow struct {
	*bots
	entered, release chan struct{}
}

func (s slow) Declare(ctx context.Context, d participant.Declaration) error {
	s.entered <- struct{}{}
	<-s.release
	return s.bots.Declare(ctx, d)
}

func TestRepair_WaitsForACreationInProgress(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	daemon := slow{&bots{held: map[string]bool{}}, make(chan struct{}, 2), make(chan struct{})}
	// Two services, as two processes of the app have.
	creating := participant.NewService(sqlite.New(db), daemon)
	repairing := participant.NewService(sqlite.New(db), daemon)

	created, repaired := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := creating.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
		created <- err
	}()
	<-daemon.entered
	go func() { repaired <- repairing.Repair(t.Context()) }()
	select {
	case <-daemon.entered:
		t.Fatal("the repair did not wait for the creation")
	case <-repaired:
		t.Fatal("the repair did not wait for the creation")
	case <-time.After(100 * time.Millisecond):
	}
	close(daemon.release)

	require.NoError(t, <-created)
	require.NoError(t, <-repaired)
	assert.Len(t, daemon.declared, 1)
}

func TestRepair_CreatesNoBotTwiceWhenTheOldParticipantStays(t *testing.T) {
	daemon := &bots{held: map[string]bool{"mira": true}, foreign: map[string]bool{"mira": true}}
	s := participant.NewService(stuck{sqlite.New(interrupted(t)), errors.New("referenced")}, daemon)

	assert.Error(t, s.Repair(t.Context()))
	require.NoError(t, s.Repair(t.Context()))

	assert.Len(t, daemon.declared, 1)
	assert.Equal(t, []string{"mira", "mira-2"}, ids(t, s))
}

// forgetful loses the first forgetting of a pending Bot, as an app
// killed once the Bot was declared does.
type forgetful struct {
	participant.Repository
	killed *bool
}

func (f forgetful) Declared(ctx context.Context, id string) error {
	if !*f.killed {
		*f.killed = true
		return errors.New("killed")
	}
	return f.Repository.Declared(ctx, id)
}

func TestRepair_MakesOneBotAcrossRepeatedCrashes(t *testing.T) {
	daemon := &bots{held: map[string]bool{"mira": true}, foreign: map[string]bool{"mira": true}}
	s := participant.NewService(forgetful{sqlite.New(interrupted(t)), new(bool)}, daemon)

	assert.Error(t, s.Repair(t.Context()))
	require.NoError(t, s.Repair(t.Context()))
	require.NoError(t, s.Repair(t.Context()))

	assert.Len(t, daemon.declared, 1)
	assert.Equal(t, []string{"mira-2"}, ids(t, s))
}

func TestRepair_PassesOverEveryNameAnotherHolds(t *testing.T) {
	daemon := &bots{held: map[string]bool{"mira": true}, foreign: map[string]bool{"mira": true, "mira-2": true}}
	daemon.held["mira-2"] = true
	s := participant.NewService(sqlite.New(interrupted(t)), daemon)

	require.NoError(t, s.Repair(t.Context()))

	assert.Equal(t, []string{"mira-3"}, ids(t, s))
	assert.Len(t, daemon.declared, 1)
}

func TestRepair_StopsWaitingForTheLockWithItsContext(t *testing.T) {
	db := interrupted(t)
	unlock, err := sqlite.New(db).Lock(t.Context())
	require.NoError(t, err)
	defer func() { require.NoError(t, unlock()) }()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	s := participant.NewService(sqlite.New(db), &bots{held: map[string]bool{}})

	assert.ErrorIs(t, s.Repair(ctx), context.DeadlineExceeded)
}
