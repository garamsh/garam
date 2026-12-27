package disk_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

func writing(id, page, text string) document.Writing {
	return document.Writing{ID: id, Page: page, Version: 3, Draft: json.RawMessage(`{"runs":"` + text + `"}`)}
}

// kept opens a Cowork whose clock the test moves, with alice signed in.
func kept(t *testing.T) (*disk.Unsent, string, *time.Time) {
	t.Helper()
	now := time.Now()
	root := filepath.Join(t.TempDir(), "cowork")
	ring := &pagetest.Keyring{}
	rings.Store(root, ring)
	s, err := disk.Open(t.Context(), root, ring, func() time.Time { return now })
	require.NoError(t, err)
	u := s.Unsent()
	require.NoError(t, u.KeepFor("alice"))
	return u, root, &now
}

func keep(t *testing.T, u *disk.Unsent, space string, w document.Writing) document.Keeping {
	t.Helper()
	got, err := u.KeepWriting(space, "alice", w)
	require.NoError(t, err)
	return got
}

func pagesOf(t *testing.T, u *disk.Unsent, space string) []string {
	t.Helper()
	found, err := u.WritingPages(space, "alice")
	require.NoError(t, err)
	out := []string{}
	for _, p := range found {
		out = append(out, p.Page)
	}
	return out
}

func TestWriting_IsReadBackAfterReopeningAndSealedOnDisk(t *testing.T) {
	u, root, _ := kept(t)
	require.Equal(t, document.Kept, keep(t, u, "acme", writing("r1", "p", "a secret plan")))

	require.NoError(t, filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		assert.NotContains(t, string(data), "a secret plan", path)
		return err
	}))
	found, err := reopen(t, root).Unsent().Writings("acme", "alice", "p")
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, writing("r1", "p", "a secret plan"), found[0])
}

func TestWriting_IsTheSignedInAccountsAloneInAnOrganization(t *testing.T) {
	u, _, _ := kept(t)
	keep(t, u, "acme", writing("r1", "p", "a"))
	keep(t, u, "", writing("r2", "q", "a"))

	got, err := u.KeepWriting("acme", "bora", writing("r3", "p", "b"))
	require.NoError(t, err)
	assert.Equal(t, document.KeptNot, got)
	theirs, err := u.Writings("acme", "bora", "p")
	require.NoError(t, err)
	assert.Empty(t, theirs)
	require.NoError(t, u.DiscardWriting("acme", "bora", "p"))
	require.NoError(t, u.DropWriting("acme", "bora", "r1"))
	assert.Equal(t, []string{"p"}, pagesOf(t, u, "acme"))

	require.NoError(t, u.ForgetOrganizations())
	assert.Equal(t, document.KeptNot, keep(t, u, "acme", writing("r1", "p", "a")))
	assert.Equal(t, []string{"q"}, pagesOf(t, u, ""))
	require.NoError(t, u.KeepFor("alice"))
	assert.Empty(t, pagesOf(t, u, "acme"))
}

func TestWriting_OfAnotherAccountIsForgottenAsOneIsSignedIn(t *testing.T) {
	u, _, _ := kept(t)
	keep(t, u, "acme", writing("r1", "p", "a"))

	require.NoError(t, u.KeepFor("bora"))
	require.NoError(t, u.KeepFor("alice"))

	assert.Empty(t, pagesOf(t, u, "acme"))
}

func TestWriting_IsKeptSevenDaysFromItsLastChange(t *testing.T) {
	u, _, now := kept(t)
	keep(t, u, "acme", writing("r1", "p", "a"))

	*now = now.Add(7 * 24 * time.Hour)
	assert.Equal(t, []string{"p"}, pagesOf(t, u, "acme"))
	*now = now.Add(time.Millisecond)
	assert.Empty(t, pagesOf(t, u, "acme"))
}

func TestWriting_PastASizeIsNotKeptAndDeletesNoOther(t *testing.T) {
	u, _, _ := kept(t)
	large := strings.Repeat("x", 1<<20)
	assert.Equal(t, document.Full, keep(t, u, "acme", writing("big", "p", large)))

	most := large[:1<<20-100]
	for i := range 10 {
		space := []string{"", "acme"}[i%2]
		require.Equal(t, document.Kept, keep(t, u, space, writing(fmt.Sprint("r", i), "p", most)))
	}
	assert.Equal(t, document.Full, keep(t, u, "acme", writing("r10", "q", most)))
	assert.Equal(t, document.Full, keep(t, u, "", writing("r10", "q", most)))
	assert.Equal(t, document.Kept, keep(t, u, "acme", writing("r1", "p", most)))
	found, err := u.Writings("acme", "alice", "p")
	require.NoError(t, err)
	assert.Len(t, found, 5)
}

func TestWriting_GoesOnASecondRefusalAMinuteOn(t *testing.T) {
	u, _, now := kept(t)
	keep(t, u, "acme", writing("r1", "p", "a"))
	keep(t, u, "acme", writing("r2", "q", "a"))
	access := func(writes bool) bool {
		deleted, err := u.WritingAccess("acme", "alice", "p", writes)
		require.NoError(t, err)
		return deleted
	}
	refuse := func() bool { return access(false) }

	assert.False(t, refuse())
	assert.Equal(t, []string{"q"}, pagesOf(t, u, "acme"))
	*now = now.Add(time.Minute - time.Millisecond)
	assert.False(t, refuse())
	assert.False(t, access(true))
	assert.ElementsMatch(t, []string{"p", "q"}, pagesOf(t, u, "acme"))

	refuse()
	*now = now.Add(time.Minute)
	assert.True(t, refuse())
	assert.False(t, access(true))
	assert.Equal(t, []string{"q"}, pagesOf(t, u, "acme"))
}

func TestWriting_IsDroppedAndDiscardedAndListedNewestFirst(t *testing.T) {
	u, _, now := kept(t)
	keep(t, u, "acme", writing("r1", "p", "a"))
	*now = now.Add(time.Second)
	keep(t, u, "acme", writing("r2", "q", "a"))
	keep(t, u, "acme", writing("r3", "q", "b"))
	assert.Equal(t, []string{"q", "p"}, pagesOf(t, u, "acme"))

	require.NoError(t, u.DropWriting("acme", "alice", "r1"))
	assert.Equal(t, []string{"q"}, pagesOf(t, u, "acme"))
	require.NoError(t, u.DiscardWriting("acme", "alice", "q"))
	assert.Empty(t, pagesOf(t, u, "acme"))
}
