package accounts

import (
	"encoding/json"
	"os"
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
