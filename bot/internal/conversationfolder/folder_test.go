package conversationfolder_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

func TestOf_ShowsNothingOfTheNameAndFitsASocketsPath(t *testing.T) {
	folder := conversationfolder.Of("conversation-of-mina")

	assert.Regexp(t, `^conversations/[0-9a-f]{64}$`, folder)
	assert.NotEqual(t, folder, conversationfolder.Of("conversation-of-jun"))
	// Adam's launcher takes a path of 103 bytes at most.
	assert.LessOrEqual(t, len(filepath.Join("/body", folder, "launcher.sock")), 103)
}

func TestCurrent_IsWhatWasSetAndNothingOfAnotherForm(t *testing.T) {
	body, folder := t.TempDir(), conversationfolder.Of("a")
	open, err := conversationfolder.Current(body)
	require.NoError(t, err)
	require.Empty(t, open)

	require.ErrorIs(t, conversationfolder.SetCurrent(body, "conversations/a"), conversationfolder.ErrName)
	require.NoError(t, conversationfolder.SetCurrent(body, folder))
	open, err = conversationfolder.Current(body)
	require.NoError(t, err)
	assert.Equal(t, folder, open)

	for _, wrong := range []string{folder + "\n", folder + "/x", "/" + folder, strings.ToUpper(folder), folder[:len(folder)-1]} {
		require.NoError(t, os.WriteFile(filepath.Join(body, conversationfolder.Hold, "current"), []byte(wrong), 0o600))
		_, err := conversationfolder.Current(body)
		assert.ErrorIs(t, err, conversationfolder.ErrName, wrong)
	}
}

func TestCheck_FollowsNoLink(t *testing.T) {
	body, real, link := t.TempDir(), conversationfolder.Of("real"), conversationfolder.Of("link")
	require.NoError(t, os.MkdirAll(filepath.Join(body, real), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(body, real), filepath.Join(body, link)))

	path, err := conversationfolder.Check(body, real)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(body, real), path)
	_, err = conversationfolder.Check(body, link)
	require.Error(t, err)

	linked := t.TempDir()
	require.NoError(t, os.Symlink(filepath.Join(body, conversationfolder.Parent), filepath.Join(linked, conversationfolder.Parent)))
	_, err = conversationfolder.Check(linked, real)
	assert.Error(t, err, "the folder of the conversations is a link")
}
