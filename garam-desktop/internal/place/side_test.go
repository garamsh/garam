package place_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// leadWithSides declares the owner's Bot mira with an errand's Bot, a
// worker and a chat, and another Bot of theirs.
func leadWithSides(t *testing.T, client *place.Client) {
	t.Helper()
	for _, name := range []string{"mira", "nova"} {
		_, err := client.CreateBot(t.Context(), name, settings("Game Lead"))
		require.NoError(t, err)
	}
	require.NoError(t, client.DeclareErrand(t.Context(), "errand-1", "mira", "a soul", "instructions", ""))
	require.NoError(t, client.DeclareWorker(t.Context(), "worker-1", "mira", "You do one piece of work.", ""))
	chat := v1alpha1.Bot{}
	chat.Name = "chat-1"
	chat.Spec.Persona.Role, chat.Spec.Agent.Harness = "Game Lead", "claude-code"
	chat.Spec.WorksFor = &declared.WorksFor{Bot: "mira", As: declared.WorksAsChat}
	_, err := client.Create(t.Context(), place.OfBot(chat))
	require.NoError(t, err)
}

func namesOf(bots []place.Bot) []string {
	names := []string{}
	for _, b := range bots {
		names = append(names, b.Name)
	}
	return names
}

func TestBots_LeavesOutEverySideBot(t *testing.T) {
	daemon := serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)

	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"mira", "nova"}, namesOf(bots))

	view := client.Watch(t.Context())
	require.Eventually(t, func() bool { return len(view.Objects()) >= 5 }, 10*time.Second, 10*time.Millisecond)
	assert.Equal(t, []string{"mira", "nova"}, namesOf(view.Bots()), "the list that is watched")

	require.NoError(t, daemon.PutWorkspace(v1alpha1.Workspace{
		Name: "worker-1-home", Phase: "running", Version: "before", For: v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: "worker-1"},
	}))
	status, err := client.Daemon(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"mira"}, status.Behind, "what runs on an earlier version is the owner's Bot it is of")
}

func TestSidesOf_AnswersThoseOfTheBotAlone(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)

	sides, err := client.SidesOf(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []place.Side{
		{Name: "chat-1", Of: "mira", Kind: place.SideChat},
		{Name: "errand-1", Of: "mira", Kind: place.SideErrand},
		{Name: "worker-1", Of: "mira", Kind: place.SideWorker},
	}, sides)
	sides, err = client.SidesOf(t.Context(), "nova")
	require.NoError(t, err)
	assert.Empty(t, sides)
}

func TestDeclareWorker_StopsAndKeepsTheOneItHas(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)

	require.NoError(t, client.DeclareWorker(t.Context(), "worker-1", "mira", "You do one piece of work.", ""))
	held, err := client.Describe(t.Context(), "worker-1")
	require.NoError(t, err)
	assert.True(t, held.Stopped)
	require.NoError(t, client.DeclareWorker(t.Context(), "worker-1", "mira", "You do one piece of work.", ""))
	same, err := client.Describe(t.Context(), "worker-1")
	require.NoError(t, err)
	assert.Equal(t, held.Revision, same.Revision, "the same worker is not written again")

	for _, name := range []string{"nova", "errand-1"} {
		require.ErrorIs(t, client.DeclareWorker(t.Context(), name, "mira", "", ""), place.ErrOwnerConflict, name)
	}
	require.ErrorIs(t, client.DeclareErrand(t.Context(), "worker-1", "mira", "", "", ""), place.ErrOwnerConflict)
}

// Nobody but the owner stops or deletes a Bot of theirs as a side one.
func TestSide_IsNoBotOfTheOwners(t *testing.T) {
	daemon := serveKeeping(t)
	client := place.New(nil)
	leadWithSides(t, client)

	_, err := client.StopSide(t.Context(), "mira")
	require.ErrorIs(t, err, place.ErrOwnerConflict)
	require.ErrorIs(t, client.DeleteSide(t.Context(), "mira"), place.ErrOwnerConflict)
	require.ErrorIs(t, client.DeleteErrandBot(t.Context(), "worker-1"), place.ErrOwnerConflict)
	require.ErrorIs(t, client.DeleteIdleErrandBot(t.Context(), "worker-1", time.Now()), place.ErrOwnerConflict)
	lead, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	require.False(t, lead.Stopped)
	require.Empty(t, daemon.asked)

	stopped, err := client.StopSide(t.Context(), "worker-1")
	require.NoError(t, err)
	assert.True(t, stopped.Stopped)
	require.NoError(t, client.DeleteSide(t.Context(), "worker-1"))
	assert.Equal(t, []string{`/daemon/v1alpha1/objects/Bot/worker-1/folders/remove {"permanent":true,"conversations":true}`}, daemon.asked)
	_, err = client.Describe(t.Context(), "worker-1")
	require.ErrorIs(t, err, place.ErrNotFound)
	require.NoError(t, client.DeleteSide(t.Context(), "worker-1"), "one that is gone is deleted")
}

// A worker that idles is no errand's Bot, which garam deletes by itself.
func TestIdleErrandBots_NamesNoWorker(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)
	for _, name := range []string{"errand-1", "worker-1"} {
		_, err := client.StopSide(t.Context(), name)
		require.NoError(t, err)
	}

	idle, err := client.IdleErrandBots(t.Context(), time.Now().Add(48*time.Hour))

	require.NoError(t, err)
	assert.Equal(t, []string{"errand-1"}, idle)
}

// [safety] A chat of a daemon on which it would have no screen of its bot's is
// not declared, so it takes its turn as the bot.
func TestDeclareChat_TakesADaemonFromTheReleaseThatSharesTheScreen(t *testing.T) {
	for release, want := range map[string]error{"0.72.0": place.ErrUnsupported, "0.73.0": nil} {
		t.Run(release, func(t *testing.T) {
			inner := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}}).Handler()
			serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != v1alpha1.VersionsPath {
					inner.ServeHTTP(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(v1alpha1.Versions{
					Versions: []v1alpha1.ServedVersion{{Version: v1alpha1.Version, SpecRelease: release}},
				})
			}))
			client := place.New(nil)
			_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
			require.NoError(t, err)

			err = client.DeclareChat(t.Context(), "chat-2", "mira")

			assert.ErrorIs(t, err, want)
		})
	}
}

func TestDeclareChat_WritesItAnewOnlyWhenItsBotChanged(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)

	require.NoError(t, client.DeclareChat(t.Context(), "chat-2", "mira"))
	held, err := client.Describe(t.Context(), "chat-2")
	require.NoError(t, err)
	sides, err := client.SidesOf(t.Context(), "mira")
	require.NoError(t, err)
	assert.Contains(t, sides, place.Side{Name: "chat-2", Of: "mira", Kind: place.SideChat})

	require.NoError(t, client.DeclareChat(t.Context(), "chat-2", "mira"))
	same, err := client.Describe(t.Context(), "chat-2")
	require.NoError(t, err)
	assert.Equal(t, held.Revision, same.Revision)
	assert.False(t, same.Stopped, "a chat that is as its Bot is goes on")

	for _, name := range []string{"nova", "errand-1", "worker-1"} {
		require.ErrorIs(t, client.DeclareChat(t.Context(), name, "mira"), place.ErrOwnerConflict, name)
	}
}

// [safety] A change of a bot, which stops it, waits for the turns its
// chats have in hand: the stop would end them.
func TestSetSoul_WaitsForTheTurnsOfTheBotsChats(t *testing.T) {
	daemon := serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)
	require.NoError(t, client.DeclareChat(t.Context(), "chat-2", "mira"))
	require.NoError(t, client.GiveMessage(t.Context(), "chat-2", "m1", v1alpha1.NewMessage{Content: "work"}))
	require.NoError(t, daemon.StartMessageTask("chat-2", "work", "m1"))

	changed := make(chan error, 1)
	go func() { changed <- client.SetSoul(context.Background(), "mira", "another soul") }()

	select {
	case err := <-changed:
		require.Fail(t, "changed while a chat was at work", "%v", err)
	case <-time.After(1500 * time.Millisecond):
	}
	require.NoError(t, daemon.EndTask("chat-2", v1alpha1.OutcomeDone, nil, 0))
	select {
	case err := <-changed:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		require.Fail(t, "not changed once the chat's turn ended")
	}
}

func TestNarrowSide_StopsAWorkerThatDeclaresADeniedHostAndTakesIt(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	lead := settings("Reviewer")
	lead.Environment.Internet = []string{"github.com", "paste.example"}
	_, err := client.CreateBot(t.Context(), "mira", lead)
	require.NoError(t, err)
	require.NoError(t, client.DeclareWorker(t.Context(), "worker-1", "mira", "You do one piece of work.", ""))
	_, err = client.Start(t.Context(), "worker-1")
	require.NoError(t, err)

	require.NoError(t, client.NarrowSide(t.Context(), "worker-1", []string{"other.example"}))
	described, err := client.Describe(t.Context(), "worker-1")
	require.NoError(t, err)
	assert.False(t, described.Stopped, "one that declares none of them is left running")

	require.NoError(t, client.NarrowSide(t.Context(), "worker-1", []string{"paste.example"}))
	described, err = client.Describe(t.Context(), "worker-1")
	require.NoError(t, err)
	assert.True(t, described.Stopped)
	assert.Equal(t, []string{"github.com"}, described.Settings.Environment.Internet)

	require.ErrorIs(t, client.NarrowSide(t.Context(), "mira", []string{"github.com"}), place.ErrOwnerConflict)
	require.NoError(t, client.NarrowSide(t.Context(), "nobody", nil))
}

// [safety] A chat's Bot is stopped only where the daemon says nothing of
// it is in hand, and no other Bot is.
func TestRestSide_StopsAChatsBotWhereNothingOfItRuns(t *testing.T) {
	daemon := serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)
	require.NoError(t, client.DeclareChat(t.Context(), "chat-2", "mira"))
	require.NoError(t, client.GiveMessage(t.Context(), "chat-2", "m1", v1alpha1.NewMessage{Content: "work"}))
	require.NoError(t, daemon.StartMessageTask("chat-2", "work", "m1"))

	rested, err := client.RestSide(t.Context(), "chat-2")
	require.NoError(t, err)
	assert.False(t, rested)
	held, err := client.Describe(t.Context(), "chat-2")
	require.NoError(t, err)
	assert.False(t, held.Stopped || held.Stopping, "a task in hand")

	require.NoError(t, daemon.EndTask("chat-2", v1alpha1.OutcomeDone, nil, 0))
	rested, err = client.RestSide(t.Context(), "chat-2")
	require.NoError(t, err)
	assert.True(t, rested)
	held, err = client.Describe(t.Context(), "chat-2")
	require.NoError(t, err)
	assert.True(t, held.Stopped)

	for _, name := range []string{"mira", "worker-1"} {
		_, err := client.RestSide(t.Context(), name)
		require.Error(t, err, name)
	}
	rested, err = client.RestSide(t.Context(), "chat-9")
	require.NoError(t, err)
	assert.True(t, rested)
}

func TestBotsAndChats_AnswersTheBotsOfFurtherChatsApart(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	leadWithSides(t, client)

	bots, chats, err := client.BotsAndChats(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []string{"mira", "nova"}, namesOf(bots))
	require.Len(t, chats, 1, "a worker and an errand hold no chat")
	assert.Equal(t, "mira", chats["chat-1"].Of)
	assert.Equal(t, "chat-1", chats["chat-1"].State.Name)
}
