package place_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestEngineAccounts_ListOrderRenameAndRemoveOverTheReferenceDaemon(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	harness := reference.AccountHarness

	listed, err := client.EngineAccounts(t.Context(), harness)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, "default", listed[0].ID)

	ordered, err := client.OrderEngineAccounts(t.Context(), harness, []string{"second", "default"})
	require.NoError(t, err)
	assert.Equal(t, "second", ordered[0].ID)

	renamed, err := client.RenameEngineAccount(t.Context(), harness, "second", "Work")
	require.NoError(t, err)
	assert.Equal(t, "Work", renamed[0].Label)

	removed, err := client.RemoveEngineAccount(t.Context(), harness, "second")
	require.NoError(t, err)
	require.Len(t, removed, 1)
	assert.Equal(t, "default", removed[0].ID)
}

func TestEngineAccounts_RefuseWhatThePlaceRefuses(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	harness := reference.AccountHarness

	_, err := client.EngineAccounts(t.Context(), "opencode")
	require.ErrorIs(t, err, place.ErrNoAccounts)

	_, err = client.RemoveEngineAccount(t.Context(), harness, "default")
	require.Error(t, err)

	_, err = client.RenameEngineAccount(t.Context(), harness, "second", "")
	require.Error(t, err)

	_, err = client.OrderEngineAccounts(t.Context(), harness, []string{"default"})
	require.Error(t, err)
}

func TestUseEngineAccount_ChoosesOneAndRefusesOneThatNeedsASignIn(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	harness := reference.AccountHarness

	used, err := client.UseEngineAccount(t.Context(), harness, "default")
	require.NoError(t, err)
	assert.True(t, used[0].InUse)
	assert.False(t, used[1].InUse)

	_, err = client.UseEngineAccount(t.Context(), harness, "second")
	require.Error(t, err)
}

func TestAccountAuto_IsWhatWasSetForEachEngine(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)

	read, err := client.AccountAuto(t.Context())
	require.NoError(t, err)
	assert.Equal(t, place.AccountSwitching{Claude: new(true)}, read)

	require.NoError(t, client.SetAccountAuto(t.Context(), "codex", true))
	require.NoError(t, client.SetAccountAuto(t.Context(), "claude-code", false))
	require.NoError(t, client.SettleAccountAuto(t.Context(), true))

	read, err = client.AccountAuto(t.Context())
	require.NoError(t, err)
	assert.Equal(t, place.AccountSwitching{Claude: new(false), Codex: true}, read, "what is set is not settled again")
}

func TestLeftRecords_ReadsTheReferencePlaces(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)

	records, err := client.LeftRecords(t.Context(), reference.AccountHarness)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, 3, records[0].Unknown)

	_, err = client.LeftRecords(t.Context(), "opencode")
	require.ErrorIs(t, err, place.ErrNoAccounts)
}

// The daemon says developerMode while any bot's isolation is off
// (PLACE-2), and which on each bot (OBJ-12).
func TestDaemon_NamesTheBotsWhoseIsolationIsOff(t *testing.T) {
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	next := daemon.Handler()
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/place"):
			answer := httptest.NewRecorder()
			next.ServeHTTP(answer, r)
			var held map[string]any
			assert.NoError(t, json.Unmarshal(answer.Body.Bytes(), &held))
			held["developerMode"] = true
			w.Header().Set("Content-Type", "application/json")
			assert.NoError(t, json.NewEncoder(w).Encode(held))
		case strings.HasSuffix(r.URL.Path, "/objects/Bot"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"unisolated":true,"object":{"kind":"Bot","metadata":{"name":"noah"}}},{"object":{"kind":"Bot","metadata":{"name":"mira"}}}]}`))
		default:
			next.ServeHTTP(w, r)
		}
	}))

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"noah"}, status.Unisolated)
	assert.True(t, status.Unsandboxed("noah"))
	assert.False(t, status.Unsandboxed("mira"))
	assert.True(t, place.DaemonStatus{DeveloperMode: true}.Unsandboxed("mira"), "the developer mode that runs them all so")
}

// The last Bot without isolation may be isolated between the read of the
// place and of its Bots: none named is then not every Bot.
func TestDaemon_AskedAsTheLastBotIsIsolatedAgainNamesNoBot(t *testing.T) {
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	next := daemon.Handler()
	var reads atomic.Int32
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/place") {
			next.ServeHTTP(w, r)
			return
		}
		answer := httptest.NewRecorder()
		next.ServeHTTP(answer, r)
		var held map[string]any
		assert.NoError(t, json.Unmarshal(answer.Body.Bytes(), &held))
		held["developerMode"] = reads.Add(1) == 1
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(held))
	}))

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.False(t, status.Unsandboxed("mira"))
}

func TestEngineAccounts_ABotsOwnLoginIsNoAccountOfThePC(t *testing.T) {
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	next := daemon.Handler()
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/accounts") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"default"},{"id":"0a1b","botIdentity":"uid-a"}]}`))
	}))

	listed, err := place.New(nil).EngineAccounts(t.Context(), reference.AccountHarness)

	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "default", listed[0].ID)

	own, err := place.New(nil).OwnAccounts(t.Context(), reference.AccountHarness)

	require.NoError(t, err)
	require.Len(t, own, 1)
	assert.Equal(t, "0a1b", own[0].ID)
}

// A Bot's answer changes with its identity and with each switch of its
// isolation, and is empty where it never switched.
func TestIsolation_SaysWhichBotAndSwitchItIs(t *testing.T) {
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	next := daemon.Handler()
	entries := map[string]string{
		"open":     `{"identity":"one","unisolated":true,"object":{"kind":"Bot","metadata":{"name":"open"}}}`,
		"never":    `{"identity":"one","object":{"kind":"Bot","metadata":{"name":"never"}}}`,
		"switched": `{"identity":"one","isolationChangedAt":"2026-01-02T03:04:05.5Z","object":{"kind":"Bot","metadata":{"name":"switched"}}}`,
	}
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entry, ok := entries[path.Base(r.URL.Path)]
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(entry))
	}))
	client := place.New(nil)

	for name, want := range map[string]string{"never": "", "switched": "one/2026-01-02T03:04:05.5Z", "gone": ""} {
		got, err := client.Isolation(t.Context(), name)
		require.NoError(t, err, name)
		assert.Equal(t, want, got, name)
	}
	_, err := client.Isolation(t.Context(), "open")
	require.ErrorIs(t, err, place.ErrSwitchUnstated, "not read as never switched")
}
