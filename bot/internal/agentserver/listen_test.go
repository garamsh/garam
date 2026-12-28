package agentserver_test

import (
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
)

func TestListen_ASocketItsOwnAccountAloneOpens(t *testing.T) {
	dir, err := os.MkdirTemp("", "s") // A socket's path has no room for t.TempDir's.
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "agent", "adapter.sock")
	require.NoError(t, os.Mkdir(filepath.Dir(socket), 0o700))
	require.NoError(t, os.WriteFile(socket, []byte("an earlier run's"), 0o600))

	listener, err := agentserver.Listen(t.Context(), socket)

	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, listener.Close()) })
	info, err := os.Lstat(socket)
	require.NoError(t, err)
	assert.Equal(t, fs.ModeSocket|0o600, info.Mode())
	conn, err := net.Dial("unix", socket)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
}

func TestTakeSocket_LeavesNothingInTheEnvironment(t *testing.T) {
	t.Setenv(v1alpha1.SocketVariable, "/run/a.sock")

	socket := agentserver.TakeSocket()

	assert.Equal(t, "/run/a.sock", socket)
	_, set := os.LookupEnv(v1alpha1.SocketVariable)
	assert.False(t, set)
}
