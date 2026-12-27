package disk

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

func TestWriting_OfAFormatThisBuildDoesNotKnowIsLeftAlone(t *testing.T) {
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	u := s.Unsent()
	later := writingRecord{Page: "p", At: time.Now().UnixMilli(), Format: writingFormat + 1}
	require.NoError(t, u.writeWriting(ownWritingBlob, writings{Records: map[string]writingRecord{"/r": later}}))

	found, err := u.Writings("", "", "p")
	require.NoError(t, err)
	assert.Empty(t, found)
	require.NoError(t, u.KeepFor("alice"))
	left, err := u.readWriting(ownWritingBlob)
	require.NoError(t, err)
	assert.Contains(t, left.Records, "/r")
}

// signedIn opens a Cowork with alice signed in and a record of hers in
// an organization, and answers the file of a blob.
func signedIn(t *testing.T) (*Unsent, func(blob string) string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "cowork")
	s, err := Open(t.Context(), root, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	u := s.Unsent()
	require.NoError(t, u.KeepFor("alice"))
	for _, space := range []string{"", "acme"} {
		got, err := u.KeepWriting(space, "alice", document.Writing{ID: "r", Page: "p", Draft: json.RawMessage(`{}`)})
		require.NoError(t, err)
		require.Equal(t, document.Kept, got)
	}
	file := func(blob string) string {
		found := ""
		require.NoError(t, filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
			if strings.HasPrefix(filepath.Base(path), blob+".blob") {
				found = path
			}
			return err
		}))
		require.NotEmpty(t, found)
		return found
	}
	return u, file
}

func diskFull(u *Unsent) {
	u.vault.Fault = func(op, _ string) error {
		if op == "write" {
			return syscall.ENOSPC
		}
		return nil
	}
}

func TestWriting_StaysWhereTheDiskIsFullAsItsAccountIsKeptFor(t *testing.T) {
	u, _ := signedIn(t)
	require.NoError(t, u.KeepReply("acme", "k", "half"))
	diskFull(u)

	require.Error(t, u.KeepFor("alice"))

	found, err := u.Writings("acme", "alice", "p")
	require.NoError(t, err)
	assert.Len(t, found, 1)
	reply, err := u.Reply("acme", "k")
	require.NoError(t, err)
	assert.Equal(t, "half", reply)
}

func TestWriting_OfAnotherAccountGoesThoughTheDiskIsFull(t *testing.T) {
	u, _ := signedIn(t)
	require.NoError(t, u.KeepReply("acme", "k", "half"))
	diskFull(u)

	require.Error(t, u.KeepFor("bora"))
	reply, err := u.Reply("acme", "k")
	require.NoError(t, err)
	assert.Empty(t, reply)

	all, err := u.readWriting(orgsWritingBlob)
	require.NoError(t, err)
	assert.Empty(t, all.Records)
}

func TestWriting_OfAnotherAccountGoesThoughTheOwnSpaceCannotBeRead(t *testing.T) {
	u, file := signedIn(t)
	own := file(ownWritingBlob)
	require.NoError(t, os.Remove(own))
	require.NoError(t, os.Mkdir(own, 0o700))

	require.Error(t, u.KeepFor("bora"))

	all, err := u.readWriting(orgsWritingBlob)
	require.NoError(t, err)
	assert.Equal(t, "bora", all.Account)
	assert.Empty(t, all.Records)
}

func TestWriting_ThatCannotBeReadThisTimeIsLeft(t *testing.T) {
	u, file := signedIn(t)
	own := file(ownWritingBlob)
	sealed, err := os.ReadFile(own)
	require.NoError(t, err)

	// A directory in its place fails the read and not the seal.
	require.NoError(t, os.Remove(own))
	require.NoError(t, os.Mkdir(own, 0o700))
	_, err = u.Writings("", "", "p")
	require.Error(t, err)
	assert.DirExists(t, own)

	// A later release's key version.
	require.NoError(t, os.Remove(own))
	head, rest, _ := bytes.Cut(sealed, []byte("\n"))
	fields := strings.Fields(string(head))
	fields[len(fields)-2] = "99"
	later := append([]byte(strings.Join(fields, " ")+"\n"), rest...)
	require.NoError(t, os.WriteFile(own, later, 0o600))
	_, err = u.Writings("", "", "p")
	require.ErrorIs(t, err, page.ErrKeyVersion)
	assert.FileExists(t, own)
}

func TestWriting_ThatIsDamagedIsThrownAway(t *testing.T) {
	u, file := signedIn(t)
	own := file(ownWritingBlob)
	require.NoError(t, os.WriteFile(own, []byte("torn"), 0o600))

	found, err := u.Writings("", "", "p")
	require.NoError(t, err)
	assert.Empty(t, found)
	assert.NoFileExists(t, own)
}

func TestWriting_ForgetsARefusalOlderThanWhatItIsOf(t *testing.T) {
	u, _ := signedIn(t)
	old := time.Now().Add(-writingKept - time.Hour).UnixMilli()
	require.NoError(t, u.writeWriting(ownWritingBlob, writings{Refused: map[string]int64{"/p": old, "/q": time.Now().UnixMilli()}}))

	all, err := u.readWriting(ownWritingBlob)
	require.NoError(t, err)
	assert.NotContains(t, all.Refused, "/p")
	assert.Contains(t, all.Refused, "/q")
}
