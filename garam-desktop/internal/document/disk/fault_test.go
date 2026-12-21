package disk

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

var errCut = errors.New("the run was cut here")

// tree writes an earlier release's tree: a drawer with a nested drawer,
// pages in both, a chat room with its log, a file node, a version and the
// shares file.
func tree(t *testing.T, root string) {
	t.Helper()
	write := func(path, text string) {
		file := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(text), 0o600))
	}
	head := func(id, typ, extra string) string {
		return "---\nid: \"" + id + "\"\ntype: \"" + typ + "\"\neditor: \"owner\"\nversion: 1\nproperties: {}\n" + extra + "---\n"
	}
	drawer := `drawer: {"fields":[],"view":"list","defaultType":"page"}` + "\n"
	write("Outer.md", head("o1", "drawer", drawer))
	write("Outer/Inner.md", head("i1", "drawer", drawer))
	write("Outer/Inner/Deep.md", head("d1", "page", "")+"deep body")
	write("Outer/Side.md", head("s1", "page", "")+"side body")
	write("Room.md", head("r1", "chat_room", ""))
	write("Room", "log line\n")
	write("Blob.md", head("f1", "file", `file: {"mediaType":"text/plain","bytes":4}`+"\n"))
	write("Blob", "data")
	write(".history/s1/1.md", "---\nid: \"s1\"\ntype: \"page\"\neditor: \"owner\"\nversion: 1\nkind: \"edit\"\npath: \"Outer/Side\"\nat: \"2026-12-01T09:00:00Z\"\nproperties: {}\n---\nold side")
	write("../cowork-shares.json", `{"pages":[]}`)
}

func openFaulty(t *testing.T, root string, ring *pagetest.Keyring, fail func(op string, step int) bool) (*Store, int, error) {
	t.Helper()
	steps := 0
	s, err := open(t.Context(), root, ring, time.Now, func(s *Store) {
		s.vault.Fault = func(op, name string) error {
			steps++
			if fail(op, steps) {
				return errCut
			}
			return nil
		}
		s.unlink = func(p string) error {
			steps++
			if fail("unlink", steps) {
				return errCut
			}
			return os.Remove(p)
		}
	})
	return s, steps, err
}

func TestReshape_CutAtAnyStepAndRunAgainLosesNothingAndSealsNothingTwice(t *testing.T) {
	// A run that is not cut says how many steps there are.
	whole := filepath.Join(t.TempDir(), "cowork")
	tree(t, whole)
	_, total, err := openFaulty(t, whole, &pagetest.Keyring{}, func(string, int) bool { return false })
	require.NoError(t, err)
	require.Greater(t, total, 10)

	for cut := 1; cut <= total; cut++ {
		root := filepath.Join(t.TempDir(), "cowork")
		tree(t, root)
		ring := &pagetest.Keyring{}
		_, _, err := openFaulty(t, root, ring, func(_ string, n int) bool { return n == cut })
		require.ErrorIs(t, err, errCut, "step %d", cut)

		s, err := Open(t.Context(), root, ring, time.Now)
		require.NoError(t, err, "step %d", cut)
		for id, want := range map[string]string{"d1": "deep body", "s1": "side body"} {
			n, err := s.Node(t.Context(), id)
			require.NoError(t, err, "step %d: %s", cut, id)
			assert.Equal(t, want, n.Body, "step %d", cut)
		}
		for _, id := range []string{"o1", "i1", "r1", "f1"} {
			_, err := s.Node(t.Context(), id)
			assert.NoError(t, err, "step %d: %s", cut, id)
		}
		log, err := s.vault.Log("r1")
		require.NoError(t, err, "step %d", cut)
		assert.Equal(t, "log line\n", string(log), "step %d", cut)
		file, err := s.vault.File("f1")
		require.NoError(t, err, "step %d", cut)
		assert.Equal(t, "data", string(file), "step %d", cut)
		versions, err := s.vault.Versions("s1")
		require.NoError(t, err)
		assert.Equal(t, []int{1}, versions, "step %d", cut)
		_, err = s.vault.Blob(sharesBlob)
		assert.NoError(t, err, "step %d", cut)

		assert.Len(t, s.pages, 8, "step %d: six pages, the memory and the trash, none twice", cut)
		assert.False(t, hasLegacy(root), "step %d: the earlier tree is gone", cut)
	}
}

func TestReshape_ARerunDoesNotSealAgainAPageThePersonChangedSince(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	tree(t, root)
	ring := &pagetest.Keyring{}
	// Every page is sealed and no earlier file can be removed.
	_, _, err := openFaulty(t, root, ring, func(op string, _ int) bool { return op == "unlink" })
	require.ErrorIs(t, err, errCut)
	require.True(t, hasLegacy(root), "the plaintext stays where its removal failed")

	// The next start finishes the removal; the person then edits a page.
	s, err := Open(t.Context(), root, ring, time.Now)
	require.NoError(t, err)
	body := "changed after the first start"
	_, err = s.ChangeNode(t.Context(), "owner", "s1", document.NodeChange{Body: &body})
	require.NoError(t, err)
	tree(t, root) // the old files are put back, as a restore of a backup would

	again, err := Open(t.Context(), root, ring, time.Now)
	require.NoError(t, err)
	n, err := again.Node(t.Context(), "s1")
	require.NoError(t, err)
	assert.Equal(t, body, n.Body, "the sealed page is not sealed again from the old file")
}

func TestReshape_ANodeWhoseDrawerFileIsGoneIsStillFoundAndSealed(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	tree(t, root)
	require.NoError(t, os.Remove(filepath.Join(root, "Outer.md")))
	require.True(t, hasLegacy(root))

	s, err := Open(t.Context(), root, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	n, err := s.Node(t.Context(), "s1")
	require.NoError(t, err)
	assert.Equal(t, "side body", n.Body)
	left, _ := filepath.Glob(filepath.Join(root, "*", "*"))
	assert.False(t, hasLegacy(root), "left: %v", left)
}

func TestReshape_AFailedRemovalIsReportedAndKeepsWhatItDidNotRemove(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	tree(t, root)
	_, _, err := openFaulty(t, root, &pagetest.Keyring{}, func(op string, _ int) bool { return op == "unlink" })
	require.ErrorIs(t, err, errCut)
	_, statErr := os.Stat(filepath.Join(root, "Outer", "Side.md"))
	assert.NoError(t, statErr)
}

func TestOpen_WithNoKeychainAndOldNotesTheNoticeSaysSoAndNothingIsDeleted(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	tree(t, root)
	s, err := Open(t.Context(), root, &pagetest.Keyring{Down: true}, time.Now)
	require.NoError(t, err)
	assert.Equal(t, "there is no keychain, so old notes cannot be opened", s.Notice())
	assert.True(t, hasLegacy(root))
	_, err = os.Stat(filepath.Join(root, "Outer", "Side.md"))
	assert.NoError(t, err)

	clean, err := Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{Down: true}, time.Now)
	require.NoError(t, err)
	assert.Empty(t, clean.Notice())
}
