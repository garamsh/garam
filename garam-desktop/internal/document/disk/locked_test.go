package disk_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// files are the bytes of every file kept under root.
func files(t *testing.T, root string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	out := map[string]string{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, e.Name()))
		require.NoError(t, err)
		out[e.Name()] = string(data)
	}
	return out
}

// With the keyring locked, nothing is written for a person or a bot and
// nothing is answered as if it were empty; unlocked, the same store
// shows what the disk held (ADR-0385).
func TestStore_WithTheKeyringLockedNothingIsWrittenUntilItIsUnlocked(t *testing.T) {
	ctx := t.Context()
	s := newTasks(t)
	p, err := s.store.CreatePage(ctx, participant.OwnerID, "", "")
	require.NoError(t, err)
	_, err = s.store.Remember(ctx, "bot", document.NodeDraft{Name: "Habit", Body: ptr("tea")})
	require.NoError(t, err)
	require.NoError(t, s.store.Unsent().KeepReply("", "k", "half a reply"))
	before := files(t, s.dir)

	s.ring.Shut = true
	s.open(t, time.Now)
	locked := s.store

	for what, write := range map[string]func() error{
		"a page": func() error {
			_, err := locked.CreatePage(ctx, participant.OwnerID, "", "")
			return err
		},
		"a change": func() error {
			_, err := locked.ChangePage(ctx, participant.OwnerID, p.ID, document.CoworkPageEdit{Body: ptr("over"), Version: p.Version})
			return err
		},
		"a bot's memory": func() error {
			_, err := locked.Remember(ctx, "bot", document.NodeDraft{Name: "Other"})
			return err
		},
		"a task": func() error {
			_, err := s.Give(ctx, participant.OwnerID, document.TaskDraft{Title: "t", Assignee: participant.OwnerID})
			return err
		},
		"a comment": func() error {
			_, err := locked.AddComment(ctx, participant.OwnerID, p.ID, document.CommentDraft{Body: "c"})
			return err
		},
		"held things":     func() error { return locked.KeepHeldTasks(ctx, []byte("[]")) },
		"an unsent reply": func() error { return locked.Unsent().KeepReply("", "k", "over") },
	} {
		assert.ErrorIs(t, write(), page.ErrLocked, what)
	}
	_, err = locked.Pages(ctx, false)
	assert.ErrorIs(t, err, page.ErrLocked)
	// What an account signs out of meanwhile is forgotten at unlock.
	require.NoError(t, locked.Unsent().ForgetOrganizations())
	assert.Equal(t, before, files(t, s.dir))

	s.ring.Shut = false
	require.NoError(t, locked.Unlock(ctx))
	got, err := locked.Page(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, p.Version, got.Version)
	memory, err := locked.Memory(ctx, "bot", "", "")
	require.NoError(t, err)
	require.Len(t, memory, 1)
	reply, err := locked.Unsent().Reply("", "k")
	require.NoError(t, err)
	assert.Equal(t, "half a reply", reply)
}

// An account that signs in while the Cowork is locked is given none of
// another's records once it opens.
func TestStore_AnAccountSignedInWhileLockedReadsNoOthersRecordsAfterwards(t *testing.T) {
	s := newTasks(t)
	require.NoError(t, s.store.Unsent().KeepFor("first"))
	require.NoError(t, s.store.Unsent().KeepReply("acme", "k", "the first one's"))

	s.ring.Shut = true
	s.open(t, time.Now)
	require.NoError(t, s.store.Unsent().KeepFor("second"))
	s.ring.Shut = false
	require.NoError(t, s.store.Unlock(t.Context()))

	reply, err := s.store.Unsent().Reply("acme", "k")
	require.NoError(t, err)
	assert.Empty(t, reply)
}

// While the keychain waits for its owner the store answers that it is
// locked rather than making its readers wait too.
func TestStore_ReadsAreAnsweredWhileTheKeychainWaitsForItsOwner(t *testing.T) {
	s := newTasks(t)
	s.ring.Shut = true
	s.open(t, time.Now)
	asked, answer := make(chan struct{}), make(chan struct{})
	s.ring.Asked = func() {
		close(asked)
		<-answer
	}
	s.ring.Shut = false
	unlocked := make(chan error, 1)
	go func() { unlocked <- s.store.Unlock(t.Context()) }()
	<-asked

	read := make(chan error, 1)
	go func() {
		_, err := s.store.Pages(t.Context(), false)
		read <- err
	}()
	select {
	case err := <-read:
		assert.ErrorIs(t, err, page.ErrLocked)
	case <-time.After(5 * time.Second):
		assert.Fail(t, "the read waits for the keychain")
	}

	close(answer)
	require.NoError(t, <-unlocked)
	_, err := s.store.Pages(t.Context(), false)
	assert.NoError(t, err)
}

// A sign-out while locked is remembered only while the app runs. The
// next account is still given none of the one that left, as it is told
// to the store each time it is read.
func TestStore_ASignOutWhileLockedThenAQuitShowsTheNextAccountNothing(t *testing.T) {
	s := newTasks(t)
	require.NoError(t, s.store.Unsent().KeepFor("first"))
	require.NoError(t, s.store.Unsent().KeepReply("acme", "k", "the first one's"))

	s.ring.Shut = true
	s.open(t, time.Now)
	require.NoError(t, s.store.Unsent().ForgetOrganizations())
	s.ring.Shut = false
	s.open(t, time.Now)
	require.NoError(t, s.store.Unsent().KeepFor("second"))

	reply, err := s.store.Unsent().Reply("acme", "k")
	require.NoError(t, err)
	assert.Empty(t, reply)
}
