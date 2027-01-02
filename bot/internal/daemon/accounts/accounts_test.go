package accounts

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var t0 = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

// aPlace makes a store of the accounts of login folders, with a clock the test moves.
func aPlace(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := t0
	root := t.TempDir()
	return Open(func() time.Time { return now }).WithLogins(filepath.Join(root, "accounts"), filepath.Join(root, "logins")), &now
}

func ids(list []Account) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func TestSetOrder_NamesEveryAccountOnceAndChoiceFollowsIt(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Create("")
	require.NoError(t, err)

	require.Error(t, s.SetOrder("claude-code", []string{a.ID}))
	require.Error(t, s.SetOrder("claude-code", []string{a.ID, a.ID}))
	require.Error(t, s.SetOrder("claude-code", []string{a.ID, "nope"}))
	c, err := s.Choose("claude-code", nil, false, "")
	require.NoError(t, err)
	assert.Equal(t, DefaultID, c.ID)

	require.NoError(t, s.SetOrder("claude-code", []string{a.ID, DefaultID}))
	list, _ := s.List("claude-code")
	assert.Equal(t, []string{a.ID, DefaultID}, ids(list))
	c, _ = s.Choose("claude-code", nil, false, "")
	assert.Equal(t, a.ID, c.ID)
}

func TestChoose_SkipsARestingAccountUntilItsResetAndAnExpiredOneAlways(t *testing.T) {
	s, now := aPlace(t)
	a, _ := s.Create("")
	require.NoError(t, s.SetAuto(new(false), nil, false))
	require.NoError(t, s.Rest("claude-code", DefaultID, t0.Add(2*time.Hour)))

	c, err := s.Choose("claude-code", nil, false, "")
	require.NoError(t, err)
	assert.Empty(t, c.ID, "it waits until the person has it go on elsewhere")
	assert.Equal(t, t0.Add(2*time.Hour), *c.ResumesAt)
	require.NoError(t, s.SetAuto(new(true), new(true), false))
	c, err = s.Choose("claude-code", nil, false, "")
	require.NoError(t, err)
	assert.Equal(t, a.ID, c.ID, "the next account takes over")

	require.NoError(t, s.Rest("claude-code", a.ID, t0.Add(time.Hour)))
	c, _ = s.Choose("claude-code", nil, false, "")
	assert.Empty(t, c.ID)
	require.NotNil(t, c.ResumesAt)
	assert.Equal(t, t0.Add(time.Hour), *c.ResumesAt, "the first reset is when it resumes")

	*now = t0.Add(time.Hour + time.Second)
	c, _ = s.Choose("claude-code", nil, false, "")
	assert.Equal(t, a.ID, c.ID, "a reset account is ready again")

	require.NoError(t, s.Expire("claude-code", a.ID))
	c, _ = s.Choose("claude-code", nil, false, "")
	assert.Empty(t, c.ID)
	assert.Equal(t, t0.Add(2*time.Hour), *c.ResumesAt, "an expired account is never waited for")
}

func TestChoose_UsesABotsOwnListAndSkipsWhatItDoesNotName(t *testing.T) {
	s, _ := aPlace(t)
	a, _ := s.Create("")
	c, _ := s.Choose("claude-code", []string{a.ID}, false, "")
	assert.Equal(t, a.ID, c.ID)
	c, _ = s.Choose("claude-code", []string{"gone", a.ID}, false, "")
	assert.Equal(t, a.ID, c.ID, "an account that does not exist is skipped")
	c, _ = s.Choose("claude-code", []string{a.ID, DefaultID}, false, "")
	assert.Equal(t, DefaultID, c.ID, "a list that names the account in use follows it, whatever its order")
	require.NoError(t, s.SetAuto(new(true), new(true), false))
	require.NoError(t, s.Rest("claude-code", a.ID, t0.Add(time.Hour)))
	c, _ = s.Choose("claude-code", []string{a.ID}, false, "")
	assert.Empty(t, c.ID, "the default is not the Bot's to use")
}

func TestRemove_DeletesTheLoginAndTheDefaultStays(t *testing.T) {
	s, _ := aPlace(t)
	a, _ := s.Create("")
	require.NoError(t, s.SetOrder("claude-code", []string{a.ID, DefaultID}))
	assert.ErrorIs(t, s.Remove("claude-code", DefaultID), ErrDefault)
	assert.ErrorIs(t, s.Remove("claude-code", "../x"), ErrNotFound)
	login := filepath.Join(s.logins, "claude-code", a.ID)
	require.NoError(t, os.MkdirAll(login, 0o700))
	require.NoError(t, s.Remove("claude-code", a.ID))
	assert.NoDirExists(t, login)
	list, _ := s.List("claude-code")
	assert.Equal(t, []string{DefaultID}, ids(list))
	assert.ErrorIs(t, s.Remove("claude-code", a.ID), ErrNotFound)
}

func TestList_CarriesNoSecret(t *testing.T) {
	s, _ := aPlace(t)
	_, err := s.Create("Work")
	require.NoError(t, err)
	list, _ := s.List("claude-code")
	assert.NotContains(t, strings.ToLower(strings.Join(func() []string {
		var out []string
		for _, a := range list {
			out = append(out, a.ID, a.Label)
		}
		return out
	}(), " ")), "secret")
}

func TestRest_RefusesAResetThatIsNotInTheFuture(t *testing.T) {
	s, _ := aPlace(t)
	assert.ErrorIs(t, s.Rest("claude-code", DefaultID, t0), ErrInvalid)
	assert.ErrorIs(t, s.Rest("claude-code", "nope", t0.Add(time.Hour)), ErrNotFound)
}

func TestRest_OfNoNamedResetShortensNone(t *testing.T) {
	for name, rest := range map[string]func(*Store, time.Time) error{
		"account": func(s *Store, until time.Time) error { return s.Rest("claude-code", DefaultID, until) },
		"model": func(s *Store, until time.Time) error {
			return s.RestModel("claude-code", DefaultID, "opus", "opus", until)
		},
		// A Bot that names no model met the limit on the engine's own.
		"unnamed": func(s *Store, until time.Time) error { return s.RestModel("claude-code", DefaultID, "opus", "", until) },
	} {
		t.Run(name, func(t *testing.T) {
			s, now := aPlace(t)
			resumes := func() time.Time {
				t.Helper()
				model := "opus"
				if name == "unnamed" {
					model = ""
				}
				c, err := s.Choose("claude-code", nil, false, model)
				require.NoError(t, err)
				require.NotNil(t, c.ResumesAt)
				return *c.ResumesAt
			}
			require.NoError(t, rest(s, time.Time{}))
			assert.Equal(t, t0.Add(DefaultRest), resumes())

			require.NoError(t, rest(s, t0.Add(5*time.Hour)))
			require.NoError(t, rest(s, time.Time{}))
			assert.Equal(t, t0.Add(5*time.Hour), resumes(), "the later one stands")

			*now = t0.Add(4*time.Hour + 30*time.Minute)
			require.NoError(t, rest(s, time.Time{}))
			assert.Equal(t, now.Add(DefaultRest), resumes())
		})
	}
}

func TestOpen_KeepsNoAccountsWithoutLoginFolders(t *testing.T) {
	assert.False(t, Open(nil).Keeps("claude-code"))
	_, err := Open(nil).Create("")
	assert.ErrorIs(t, err, ErrNotFound)
	s, _ := aPlace(t)
	assert.True(t, s.Keeps("claude-code"))
	assert.True(t, s.Keeps("codex"))
	assert.False(t, s.Keeps("opencode"), "its login is in the folder of its conversations (bot ADR 0138)")
}

func TestCreate_NamesAnAccountByARandomIdAndMakesItNoLoginFolder(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Create("Work")
	require.NoError(t, err)
	b, err := s.Create("")
	require.NoError(t, err)
	assert.Regexp(t, `^[0-9a-f]{12}$`, a.ID, "a random id with no dot")
	assert.Equal(t, "Work", a.Label)
	assert.Equal(t, "Account "+b.ID[:4], b.Label)
	assert.NoDirExists(t, s.logins, "its sign-in makes it")
}

func TestList_OpensNoLogin(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Create("")
	require.NoError(t, err)
	for _, id := range []string{DefaultID, a.ID} {
		dir := filepath.Join(s.logins, "claude-code", id)
		require.NoError(t, os.MkdirAll(dir, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "login"), []byte("{"), 0o000))
	}
	list, err := s.List("claude-code")
	require.NoError(t, err)
	assert.Len(t, list, 2, "an unreadable login changes nothing, because none is opened")
}

// TestNoDaemonPackageNamesACredentialFile fails if the code of the daemon, the providers or the
// Claude adapter names a file Claude Code keeps a login in, so none can open one (bot ADR 0077). It
// is a name check, so it cannot see a path built at run time: TestList_OpensNoLogin is its
// behavioural twin, which runs the store over a folder that cannot be read. The host sandbox's
// profiles name the file, to keep it when they clear its folder and to see that it changed (bot ADR
// 0109), and that package's TestLogins_OpensNoLoginFile is their twin. Its list of secrets names
// the login files to remove them before a workspace goes to the trash (bot ADR 0116), and that
// package's TestKeep_OpensNoLoginFileItRemoves is its twin. The question of whose a Console login is names
// the file it makes in its sandbox's own /tmp, that path alone (bot ADR 0137 decision 4). The check
// of what a HOME holds that is no work lists the names engines keep there, to leave their entries
// off the files it names: it sees a name and a size and opens none. That one line alone.
func TestNoDaemonPackageNamesACredentialFile(t *testing.T) {
	roots := []string{"../../../internal/daemon", "../../../internal/claudeadapter", "../../../pkg/hostworkspace", "../../../pkg/containerworkspace", "../../../cmd/garam-bot"}
	banned := []string{"oauth-token", ".credentials.json", "CLAUDE_CODE_OAUTH_TOKEN", ".claude.json"}
	checked := 0
	for _, root := range roots {
		require.NoError(t, filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			if filepath.Base(root) == "daemon" && strings.HasSuffix(path, "/loginrun/engines.go") {
				raw = bytes.ReplaceAll(raw, []byte(" >/tmp/asked/.credentials.json\n"), nil)
			}
			if filepath.Base(root) == "hostworkspace" && strings.HasSuffix(path, "/guest/unsaved_linux.go") {
				raw = bytes.Replace(raw, []byte(`engineNames  = []string{".cache", ".claude", ".claude.json", ".codex", ".config", ".local", ".npm", ".pki"}`), nil, 1)
			}
			for _, name := range banned {
				host := filepath.Base(root) == "hostworkspace"
				if host && filepath.Base(path) == "profile.go" && name == ".credentials.json" {
					continue
				}
				if host && filepath.Base(path) == "secrets.go" && (name == ".credentials.json" || name == ".claude.json") {
					continue
				}
				assert.NotContains(t, string(raw), name, path)
			}

			return nil
		}))
	}
	assert.Positive(t, checked)
}

func TestRename_NamesTheDefaultAccountToo_ACCT3(t *testing.T) {
	for _, letter := range []string{"a", "가"} {
		records, logins := t.TempDir(), t.TempDir()
		long := strings.Repeat(letter, 128)
		require.NoError(t, Open(nil).WithLogins(records, logins).Rename("codex", DefaultID, long))
		list, err := Open(nil).WithLogins(records, logins).List("codex")
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, long, list[0].Label)
		assert.ErrorIs(t, Open(nil).WithLogins(records, logins).Rename("codex", DefaultID, long+letter), ErrInvalid)
	}
}

func TestEmail_NamesNoAccountTheStoreDoesNotHoldAndTakesOneLineAlone(t *testing.T) {
	s := Open(nil).WithLogins(t.TempDir(), t.TempDir())
	news, err := s.Email("claude-code", "gone", "ada", "me@example.invalid")
	require.NoError(t, err)
	assert.False(t, news)
	list, err := s.List("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 1, "a removed account does not come back")
	own := list[0].Label
	for email, label := range map[string]string{
		"me@example.invalid":            "me@example.invalid",
		"me@example.invalid\nand more":  own,
		"\x1b[31mme@example.invalid":    own,
		strings.Repeat("a", maxLabel+1): own,
	} {
		_, err := s.Email("claude-code", DefaultID, "", "")
		require.NoError(t, err)
		news, err := s.Email("claude-code", DefaultID, "ada", email)
		require.NoError(t, err)
		assert.Equal(t, label != own, news)
		list, err := s.List("claude-code")
		require.NoError(t, err)
		assert.Equal(t, label, list[0].Label)
	}
}

func TestEmail_OfALoginBeforeIsNotShownWhereItCouldNotBeDropped(t *testing.T) {
	const email = "me@example.invalid"
	s := Open(nil).WithLogins(t.TempDir(), t.TempDir())
	label := func() string {
		t.Helper()
		list, err := s.List("codex")
		require.NoError(t, err)
		return list[0].Label
	}
	own := label()
	_, err := s.Email("codex", DefaultID, "ada", email)
	require.NoError(t, err)
	require.Equal(t, email, label())

	// A folder where the file is written first.
	require.NoError(t, os.Mkdir(s.metaPath("codex", DefaultID)+".tmp", 0o700))
	_, err = s.Email("codex", DefaultID, "", "")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), email)
	assert.Equal(t, own, label())

	news, err := s.Email("codex", DefaultID, "ada", email)
	require.NoError(t, err)
	assert.True(t, news)
	assert.Equal(t, email, label(), "the same person signed in again")

	// A store opened again knows of no drop that failed.
	for owner, want := range map[string]string{"ada": email, "": own, "kai": own} {
		s = Open(nil).WithLogins(s.records, s.logins)
		require.Equal(t, email, label())
		require.Equal(t, want == own, s.EmailOf("codex", DefaultID, owner) != nil)
		assert.Equal(t, want, label(), "%q", owner)
	}
}

func TestCreate_TakesALabelOf128Characters_ACCT3(t *testing.T) {
	s := Open(nil).WithLogins(t.TempDir(), t.TempDir())
	long := strings.Repeat("가", 128)
	a, err := s.Create(long)
	require.NoError(t, err)
	assert.Equal(t, long, a.Label)
	_, err = s.Create(long + "가")
	assert.ErrorIs(t, err, ErrInvalid)
}

func TestRestModel_RestsTheAccountForTheModelsNamedAloneUntilASignIn(t *testing.T) {
	records, logins := t.TempDir(), t.TempDir()
	now := time.Now()
	s := Open(func() time.Time { return now }).WithLogins(records, logins)
	usable := func(model string) bool {
		t.Helper()
		c, err := s.Choose("claude-code", nil, false, model)
		require.NoError(t, err)
		return c.ID == DefaultID
	}
	rest := func(ran string, d time.Duration) {
		t.Helper()
		require.NoError(t, s.RestModel("claude-code", DefaultID, "opus", ran, now.Add(d)))
	}
	rest("claude-opus-5-6", time.Hour)
	assert.False(t, usable("Opus"))
	assert.False(t, usable("claude-opus-4-1"))
	assert.True(t, usable("claude-sonnet-5-6"))
	assert.True(t, usable(""))

	// A task may meet the limit of a model its Bot does not name.
	rest("", 2*time.Hour)
	assert.False(t, usable(""))
	assert.True(t, usable("claude-sonnet-5-6"))
	s = Open(func() time.Time { return now }).WithLogins(records, logins)
	assert.False(t, usable(""), "a store opened again knows it")

	c, err := s.Choose("claude-code", nil, false, "opus")
	require.NoError(t, err)
	require.NotNil(t, c.ResumesAt)
	assert.WithinDuration(t, now.Add(2*time.Hour), *c.ResumesAt, 0)
	require.NoError(t, s.Rest("claude-code", DefaultID, now.Add(3*time.Hour)))
	c, err = s.Choose("claude-code", nil, false, "opus")
	require.NoError(t, err)
	assert.WithinDuration(t, now.Add(3*time.Hour), *c.ResumesAt, 0, "the later of the two")

	require.NoError(t, s.SignedIn("claude-code", DefaultID))
	assert.True(t, usable("opus"))
	rest("opus", time.Hour)
	now = now.Add(time.Hour)
	assert.True(t, usable("opus"))
	assert.ErrorIs(t, s.RestModel("claude-code", "nobody", "opus", "", now.Add(time.Hour)), ErrNotFound)
	assert.ErrorIs(t, s.RestModel("claude-code", DefaultID, "opus", "", now), ErrInvalid)
}

func TestRest_DoublesARestOfNoNamedEndUpToADayUntilTheAccountAnswers(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store := Open(func() time.Time { return now }).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	account, err := store.Create("Second")
	require.NoError(t, err)
	const harness = "claude-code"
	of := func() Account {
		list, err := store.List(harness)
		require.NoError(t, err)
		i := slices.IndexFunc(list, func(a Account) bool { return a.ID == account.ID })
		return list[i]
	}

	for _, hours := range []time.Duration{1, 2, 4, 8, 16, 24, 24} {
		require.NoError(t, store.Rest(harness, account.ID, time.Time{}))
		require.NoError(t, store.Rest(harness, account.ID, time.Time{}), "a second task that met it meanwhile")
		a := of()
		assert.Equal(t, hours*time.Hour, a.RestUntil.Sub(now))
		assert.True(t, a.RestGuessed)
		now = now.Add(hours*time.Hour + time.Minute)
	}

	require.NoError(t, store.Answered(harness, account.ID, ""))
	require.NoError(t, store.Rest(harness, account.ID, time.Time{}))
	assert.Equal(t, time.Hour, of().RestUntil.Sub(now))

	require.NoError(t, store.Rest(harness, account.ID, now.Add(3*time.Hour)))
	assert.False(t, of().RestGuessed, "the engine named it")
}

func TestRest_StartsOverADayAfterTheLastRestOfNoNamedEndEnded(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store := Open(func() time.Time { return now }).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	account, err := store.Create("Second")
	require.NoError(t, err)
	const harness = "claude-code"
	// met has the account meet a limit of no named end after wait, and answers how long it rests.
	met := func(wait time.Duration) time.Duration {
		now = now.Add(wait)
		require.NoError(t, store.Rest(harness, account.ID, time.Time{}))
		list, err := store.List(harness)
		require.NoError(t, err)
		i := slices.IndexFunc(list, func(a Account) bool { return a.ID == account.ID })
		length := list[i].RestUntil.Sub(now)
		return length
	}

	assert.Equal(t, time.Hour, met(0))
	assert.Equal(t, 2*time.Hour, met(time.Hour+23*time.Hour), "within a day of its end")
	assert.Equal(t, time.Hour, met(2*time.Hour+24*time.Hour+time.Minute))
}

func TestPick_TakesAPaidKeyOnlyWhereItIsAllowed(t *testing.T) {
	key := []Account{{ID: "key", Kind: KindAPIKey, State: StateReady}}

	assert.Empty(t, pick(key, false).ID)
	assert.Equal(t, "key", pick(key, true).ID)
}

func TestOrdered_ASwitchNeverChangesTheKind_ACCT11(t *testing.T) {
	dir := t.TempDir()
	store := Open(time.Now).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	require.NoError(t, store.SetAuto(new(true), new(true), false))
	for name, kinds := range map[string][2]Kind{
		"from a subscription to a key": {KindSubscription, KindAPIKey},
		"from a key to a subscription": {KindAPIKey, KindSubscription},
		"between another kind":         {"console", "console"},
	} {
		list := []Account{{ID: DefaultID, Kind: kinds[0]}, {ID: "b", Kind: kinds[1]}}
		for _, harness := range []string{"claude-code", "codex"} {
			assert.Len(t, store.orderedLocked(harness, list, nil, ""), 1, "%s of %s", name, harness)
		}
	}
}

// No switch goes on to or from a Console account, whose use costs money,
// though it is a subscription's kind.
func TestOrdered_ASwitchMovesNoBotFromOrToAConsoleAccount_ACCT11(t *testing.T) {
	dir := t.TempDir()
	store := Open(time.Now).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	require.NoError(t, store.SetAuto(new(true), new(true), false))
	for name, console := range map[string][2]bool{
		"to a Console account":   {false, true},
		"from a Console account": {true, false},
		"between two of them":    {true, true},
		"control: neither":       {false, false},
	} {
		list := []Account{
			{ID: DefaultID, Kind: KindSubscription, Console: console[0]},
			{ID: "b", Kind: KindSubscription, Console: console[1]},
		}
		want := 1
		if !console[0] && !console[1] {
			want = 2
		}
		assert.Len(t, store.orderedLocked(claudeHarness, list, nil, ""), want, name)
	}
}

func TestOrdered_ClaudesKeysMoveOnlyWhereThePersonTurnedItOn_ACCT11(t *testing.T) {
	keys := []Account{{ID: DefaultID, Kind: KindAPIKey}, {ID: "b", Kind: KindAPIKey}}
	for name, c := range map[string]struct {
		// old is the file an older daemon left.
		old  string
		set  func(*Store) error
		want int
	}{
		"on in a new place":           {want: 1},
		"turned on before the update": {old: `{"auto":true}`, want: 2},
		"turned on since": {
			set:  func(s *Store) error { return s.SetAuto(new(true), nil, false) },
			want: 2,
		},
		"settled on by the app": {
			old:  `{"inUse":{"claude-code":{"account":"default"}}}`,
			set:  func(s *Store) error { return s.SetAuto(new(true), nil, true) },
			want: 1,
		},
	} {
		dir := t.TempDir()
		records := filepath.Join(dir, "accounts")
		if c.old != "" {
			require.NoError(t, os.MkdirAll(records, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(records, switchingFile), []byte(c.old), 0o600))
		}
		store := Open(time.Now).WithLogins(records, filepath.Join(dir, "logins"))
		if c.set != nil {
			require.NoError(t, c.set(store), name)
		}
		// Another write of the file keeps what the person had chosen.
		require.NoError(t, store.SetAuto(nil, new(true), false), name)

		assert.Len(t, store.orderedLocked("claude-code", keys, nil, ""), c.want, name)
	}
}

func TestOrdered_ALimitOfASubscriptionMovesNoBotToAPaidKey_ACCT11(t *testing.T) {
	dir := t.TempDir()
	store := Open(time.Now).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	require.NoError(t, store.SetAuto(new(true), new(true), false))
	until := time.Now().Add(time.Hour)
	list := []Account{
		{ID: DefaultID, Kind: KindSubscription, State: StateResting, RestUntil: &until},
		{ID: "key", Kind: KindAPIKey, State: StateReady},
	}

	got := pick(store.orderedLocked("claude-code", list, nil, ""), true)

	assert.Empty(t, got.ID)
}
