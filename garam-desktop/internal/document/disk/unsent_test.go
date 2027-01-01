package disk_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnsent_IsKeptApartForEachSpaceAndReadBackAfterReopening(t *testing.T) {
	s, root := open(t)
	u := s.Unsent()
	require.NoError(t, u.KeepDraft("", "d1", "p", json.RawMessage(`{"id":"d1"}`)))
	require.NoError(t, u.KeepDraft("acme", "d1", "p", json.RawMessage(`{"id":"d1","title":"theirs"}`)))
	require.NoError(t, u.KeepReply("acme", "task p/1 a question", "on my way"))

	again := reopen(t, root).Unsent()

	own, err := again.Drafts("", "p")
	require.NoError(t, err)
	assert.Equal(t, []json.RawMessage{json.RawMessage(`{"id":"d1"}`)}, own)
	reply, err := again.Reply("acme", "task p/1 a question")
	require.NoError(t, err)
	assert.Equal(t, "on my way", reply)
	none, err := again.Reply("", "task p/1 a question")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestUnsent_IsSealedOnDisk(t *testing.T) {
	s, root := open(t)
	require.NoError(t, s.Unsent().KeepReply("acme", "k", "a secret plan"))

	require.NoError(t, filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		assert.NotContains(t, string(data), "a secret plan", path)
		return err
	}))
}

func TestUnsent_ForgettingOrganizationsKeepsThePersonsOwn(t *testing.T) {
	s, _ := open(t)
	u := s.Unsent()
	require.NoError(t, u.KeepDraft("", "d1", "p", json.RawMessage(`{}`)))
	require.NoError(t, u.KeepDraft("acme", "d2", "p", json.RawMessage(`{}`)))
	require.NoError(t, u.KeepReply("", "a/b c", "mine"))
	require.NoError(t, u.KeepReply("acme", "a/b c", "theirs"))

	require.NoError(t, u.ForgetOrganizations())

	own, err := u.Drafts("", "p")
	require.NoError(t, err)
	assert.Len(t, own, 1)
	theirs, err := u.Drafts("acme", "p")
	require.NoError(t, err)
	assert.Empty(t, theirs)
	mine, err := u.Reply("", "a/b c")
	require.NoError(t, err)
	assert.Equal(t, "mine", mine)
	gone, err := u.Reply("acme", "a/b c")
	require.NoError(t, err)
	assert.Empty(t, gone)
}

func TestUnsent_DropForgetsOne(t *testing.T) {
	s, _ := open(t)
	u := s.Unsent()
	require.NoError(t, u.KeepDraft("", "d1", "p", json.RawMessage(`{}`)))
	require.NoError(t, u.KeepReply("", "k", "text"))

	require.NoError(t, u.DropDraft("", "d1"))
	require.NoError(t, u.DropReply("", "k"))

	drafts, err := u.Drafts("", "p")
	require.NoError(t, err)
	assert.Empty(t, drafts)
	reply, err := u.Reply("", "k")
	require.NoError(t, err)
	assert.Empty(t, reply)
}

func TestUnsent_CardsAreKeptForEachSpaceAndForgottenWithItsOrganization(t *testing.T) {
	s, root := open(t)
	require.NoError(t, s.Unsent().KeepCard("acme", "m1", "p1"))
	require.NoError(t, s.Unsent().KeepCard("acme", "m1", "p1"))
	require.NoError(t, s.Unsent().KeepCard("acme", "m1", "p2"))

	again := reopen(t, root).Unsent()
	cards, err := again.Cards("acme")
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"m1": {"p1", "p2"}}, cards)
	other, err := again.Cards("zeta")
	require.NoError(t, err)
	assert.Empty(t, other)

	require.NoError(t, again.ForgetOrganizations())
	cards, err = again.Cards("acme")
	require.NoError(t, err)
	assert.Empty(t, cards)
}

func TestUnsent_AnotherAccountFindsNothingOfTheOrganizations(t *testing.T) {
	s, root := open(t)
	u := s.Unsent()
	require.NoError(t, u.KeepFor("sam"))
	require.NoError(t, u.KeepDraft("", "d1", "p", json.RawMessage(`{}`)))
	require.NoError(t, u.KeepDraft("acme", "d2", "p", json.RawMessage(`{}`)))
	require.NoError(t, u.KeepCard("acme", "m1", "p1"))

	// Sam again, as after a sign-in over a lapsed session.
	require.NoError(t, reopen(t, root).Unsent().KeepFor("sam"))
	kept, err := u.Cards("acme")
	require.NoError(t, err)
	assert.Len(t, kept, 1)

	require.NoError(t, reopen(t, root).Unsent().KeepFor("ada"))

	cards, err := u.Cards("acme")
	require.NoError(t, err)
	assert.Empty(t, cards)
	theirs, err := u.Drafts("acme", "p")
	require.NoError(t, err)
	assert.Empty(t, theirs)
	own, err := u.Drafts("", "p")
	require.NoError(t, err)
	assert.Len(t, own, 1)
}

func TestUnsent_OrganizationsRecordThatDoesNotOpenIsThrownAwayAndOwnKept(t *testing.T) {
	s, root := open(t)
	u := s.Unsent()
	require.NoError(t, u.KeepFor("sam"))
	require.NoError(t, u.KeepReply("", "k", "mine"))
	require.NoError(t, u.KeepReply("acme", "k", "theirs"))
	record := filepath.Join(root, "unsent-organizations.blob.cw")
	require.FileExists(t, record)
	require.NoError(t, os.WriteFile(record, []byte("not sealed by this key"), 0o600))
	_, err := u.Reply("acme", "k")
	require.Error(t, err)

	require.NoError(t, u.KeepFor("sam"))

	gone, err := u.Reply("acme", "k")
	require.NoError(t, err)
	assert.Empty(t, gone)
	mine, err := u.Reply("", "k")
	require.NoError(t, err)
	assert.Equal(t, "mine", mine)
}

// A record that cannot be read as the account is known is no damaged one:
// it is there once it can be read, for its own account alone.
func TestUnsent_OrganizationsRecordThatCannotBeReadNowIsKept(t *testing.T) {
	for next, want := range map[string]string{"sam": "theirs", "ada": ""} {
		t.Run(next, func(t *testing.T) {
			s, root := open(t)
			require.NoError(t, s.Unsent().KeepFor("sam"))
			require.NoError(t, s.Unsent().KeepReply("acme", "k", "theirs"))
			record := filepath.Join(root, "unsent-organizations.blob.cw")
			aside := filepath.Join(t.TempDir(), "record")
			require.NoError(t, os.Rename(record, aside))
			// A directory in its place fails the read and not the seal.
			require.NoError(t, os.Mkdir(record, 0o700))

			u := s.Unsent()
			require.Error(t, u.KeepFor(next))
			_, err := u.Reply("acme", "k")
			require.Error(t, err)
			require.Error(t, u.KeepReply("acme", "k", "over it"))

			require.NoError(t, os.Remove(record))
			require.NoError(t, os.Rename(aside, record))
			got, err := u.Reply("acme", "k")
			require.NoError(t, err)
			assert.Equal(t, want, got)
			// It is that account's from then on.
			require.NoError(t, u.KeepReply("acme", "k", "mine"))
			require.NoError(t, reopen(t, root).Unsent().KeepFor(next))
			got, err = u.Reply("acme", "k")
			require.NoError(t, err)
			assert.Equal(t, "mine", got)
		})
	}
}
