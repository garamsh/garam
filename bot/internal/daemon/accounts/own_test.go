package accounts

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withOwn is a store with a further account of the place and the own login of the Bot of identity "uid-a".
func withOwn(t *testing.T) (s *Store, further, own string) {
	t.Helper()
	s = Open(nil).WithLogins(t.TempDir(), t.TempDir())
	a, err := s.Create("work")
	require.NoError(t, err)
	own, err = s.CreatePendingOwn("uid-a")
	require.NoError(t, err)
	require.NoError(t, s.Complete(claude, own))

	return s, a.ID, own
}

func TestOwnLogin_IsNoOtherBotsToRunOn(t *testing.T) {
	s, further, own := withOwn(t)
	for name, wanted := range map[string][]string{
		"no list":                   nil,
		"a list that names it":      {own},
		"a list that names it last": {further, own},
		"another bot's own login":   OwnLogin("uid-b"),
		"a bot of no identity":      OwnLogin(""),
	} {
		t.Run(name, func(t *testing.T) {
			ordered, err := s.Ordered(claude, wanted, "")
			require.NoError(t, err)
			assert.NotContains(t, ids(ordered), own)
			reach, err := s.Reach(claude, wanted)
			require.NoError(t, err)
			assert.NotContains(t, ids(reach), own)
		})
	}
}

func TestOwnLogin_IsWhatItsBotRunsOnAlone(t *testing.T) {
	s, further, own := withOwn(t)
	require.NoError(t, s.Use(claude, further))

	choice, err := s.Choose(claude, OwnLogin("uid-a"), false, "")

	require.NoError(t, err)
	assert.Equal(t, own, choice.ID)
	on := true
	require.NoError(t, s.SetAuto(&on, nil, false))
	require.NoError(t, s.Rest(claude, own, s.now().Add(DefaultRest)))
	choice, err = s.Choose(claude, OwnLogin("uid-a"), false, "")
	require.NoError(t, err)
	assert.Empty(t, choice.ID, "at a limit it goes on with no account of the place")
}

func TestOwnLogin_IsNeverTheOneInUse(t *testing.T) {
	s := Open(nil).WithLogins(t.TempDir(), t.TempDir())
	own, err := s.CreatePendingOwn("uid-a")
	require.NoError(t, err)
	require.NoError(t, s.Complete(claude, own))
	require.NoError(t, s.SetOrder(claude, []string{DefaultID}))
	require.NoError(t, writeOrder(s, []string{own, DefaultID}))

	use, err := s.InUse(claude)
	require.NoError(t, err)
	assert.Equal(t, DefaultID, use)
	require.NoError(t, s.Settle(claude, []string{own}, own))
	assert.Empty(t, s.switchingLocked().InUse[claude].Account, "nor is it kept as the one")
	use, err = s.InUse(claude)
	require.NoError(t, err)
	assert.Equal(t, DefaultID, use)
	assert.ErrorIs(t, s.Use(claude, own), ErrInvalid)
}

func TestSetOrder_NeedNotNameAnOwnLogin(t *testing.T) {
	s, further, own := withOwn(t)

	require.NoError(t, s.SetOrder(claude, []string{further, DefaultID}))
	require.NoError(t, s.SetOrder(claude, []string{further, own, DefaultID}))
	assert.ErrorIs(t, s.SetOrder(claude, []string{further, own}), ErrInvalid)
}

// writeOrder puts an order in place as a daemon of before this account may have left it.
func writeOrder(s *Store, order []string) error {
	raw, err := json.Marshal(order)
	if err != nil {
		return err
	}

	return os.WriteFile(s.orderPath(claude), raw, 0o600)
}

// listedBefore are the ids an earlier daemon lists from the records: it takes a name ending ".json" and no
// id with a dot.
func listedBefore(t *testing.T, s *Store) []string {
	t.Helper()
	entries, err := os.ReadDir(s.Dir(claude))
	require.NoError(t, err)
	var listed []string
	for _, e := range entries {
		if id, account := strings.CutSuffix(e.Name(), ".json"); account && !strings.Contains(id, ".") {
			listed = append(listed, id)
		}
	}

	return listed
}

func TestOwnLogin_IsListedByNoEarlierDaemon(t *testing.T) {
	s, further, own := withOwn(t)

	assert.Contains(t, listedBefore(t, s), further, "control")
	assert.NotContains(t, listedBefore(t, s), own)

	// Written again, as after a return to this daemon.
	require.NoError(t, s.SignedIn(claude, own))
	require.NoError(t, s.Rest(claude, own, s.now().Add(DefaultRest)))
	assert.NotContains(t, listedBefore(t, s), own)
	assert.Equal(t, "uid-a", s.Owner(claude, own))
}

func TestARecordThatCannotBeRead_IsNoBotsToRunOn(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "cut short": `{"bot":"ui`, "not a record": "[]"} {
		for _, kind := range []string{"a bot's own", "of the place"} {
			t.Run(name+", "+kind, func(t *testing.T) {
				s, further, own := withOwn(t)
				id, wanted := own, OwnLogin("uid-a")
				if kind == "of the place" {
					id, wanted = further, []string{further}
				}
				path := s.metaPath(claude, id)
				require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

				list, err := s.List(claude)
				require.NoError(t, err)
				assert.NotContains(t, ids(list), id)
				ordered, err := s.Ordered(claude, wanted, "")
				require.NoError(t, err)
				assert.NotContains(t, ids(ordered), id)
				assert.False(t, s.Holds(claude, id))
				assert.NotEmpty(t, s.Owner(claude, id), "no run is given its folder")
				held, _, err := s.Known(claude)
				require.NoError(t, err)
				assert.Contains(t, held, id, "its folder is not swept away")
				assert.Error(t, s.SetLogin(claude, id, Login("x")), "nothing is written over it")
				kept, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, content, string(kept))
				require.NoError(t, s.Remove(claude, id))
				assert.NoFileExists(t, path)
			})
		}
	}
}

func TestForsake_LeavesTheLoginToNoBotUntilItIsRemoved(t *testing.T) {
	s, further, own := withOwn(t)
	pending, err := s.CreatePendingOwn("uid-b")
	require.NoError(t, err)

	require.NoError(t, s.Forsake(claude, "uid-a"))
	require.NoError(t, s.Forsake(claude, "uid-b"))

	gone, err := s.Gone(claude)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{own, pending}, gone)
	ordered, err := s.Ordered(claude, OwnLogin("uid-a"), "")
	require.NoError(t, err)
	assert.NotContains(t, ids(ordered), own)
	list, err := s.List(claude)
	require.NoError(t, err)
	assert.Contains(t, ids(list), further)
	assert.NotContains(t, ids(list), own)
	held, _, err := s.Known(claude)
	require.NoError(t, err)
	assert.Subset(t, held, []string{own, pending}, "its folder stays until it is removed, signed in or not")
	for _, id := range gone {
		require.NoError(t, s.Remove(claude, id))
	}
	gone, err = s.Gone(claude)
	require.NoError(t, err)
	assert.Empty(t, gone)
}
