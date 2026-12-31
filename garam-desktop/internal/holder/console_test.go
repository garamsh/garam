package holder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A Linux may write at its console without end.
func TestConsole_KeepsTheLastAlone(t *testing.T) {
	c, err := NewConsole()
	require.NoError(t, err)
	for range 100 {
		_, err = c.in.WriteString(strings.Repeat("x", 4<<10))
		require.NoError(t, err)
	}
	_, err = c.in.WriteString("the end")
	require.NoError(t, err)
	require.NoError(t, c.Close())
	assert.Len(t, c.Last(), keeps)
	assert.True(t, strings.HasSuffix(c.Last(), "xthe end"))
}

func TestLog_GrowsToNoMoreThanTwiceItsSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "holder.log")
	read := func(path string) string {
		t.Helper()
		content, err := os.ReadFile(path) //nolint:gosec // the test's own
		require.NoError(t, err)
		return string(content)
	}
	require.NoError(t, os.WriteFile(path, []byte("before\n"), 0o600))
	l, err := OpenLog(path)
	require.NoError(t, err)
	l.size = 20
	for _, line := range []string{"one two\n", "three\n", "four\n", "five six seven\n"} {
		n, err := l.Write([]byte(line))
		require.NoError(t, err)
		assert.Len(t, line, n)
	}
	require.NoError(t, l.Close())
	assert.Equal(t, "three\nfour\n", read(path+".old"))
	assert.Equal(t, "five six seven\n", read(path))
	_, err = l.Write([]byte("more"))
	require.Error(t, err)
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 2)
}
