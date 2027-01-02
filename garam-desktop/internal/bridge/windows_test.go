//go:build windows

package bridge

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// kept is a folder of the test's that the accounts of sids may open,
// each as the account that runs it may.
func kept(t *testing.T, others ...string) string {
	t.Helper()
	// A socket's path has little room, which t.TempDir's name would take.
	dir, err := os.MkdirTemp("", "b")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	require.NoError(t, err)
	sddl := "D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)"
	for _, sid := range others {
		sddl += "(A;OICI;FR;;;" + sid + ")"
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	require.NoError(t, err)
	dacl, _, err := sd.DACL()
	require.NoError(t, err)
	require.NoError(t, windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil))
	return dir
}

func TestOnWindows_AFolderThatAnotherAccountOpensIsNotOurs(t *testing.T) {
	require.NoError(t, Ours(kept(t), 0o077))
	for _, everyone := range []string{"WD", "BU", "AU"} {
		dir := kept(t, everyone)
		assert.Error(t, Ours(dir, 0o077), everyone)
		_, err := Listen(t.Context(), filepath.Join(dir, "s"))
		assert.Error(t, err, everyone)
	}
}

func TestOnWindows_TheProcessAtASocketIsReadAndHeldToTheAccount(t *testing.T) {
	path := filepath.Join(kept(t), "s")
	for range 2 {
		// The second takes the place of the first.
		l, err := Listen(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = l.Close() })
		go func() {
			c, err := (&net.Dialer{}).DialContext(t.Context(), "unix", path)
			if assert.NoError(t, err) {
				t.Cleanup(func() { _ = c.Close() })
			}
		}()
		c, err := l.Accept()
		require.NoError(t, err)
		pid, err := peerPID(c)
		require.NoError(t, err)
		assert.Equal(t, uint32(os.Getpid()), pid) //nolint:gosec // a process's number
		uid, err := peerUID(c)
		require.NoError(t, err)
		assert.Equal(t, os.Geteuid(), uid)
		require.NoError(t, c.Close())
	}
	// The process of Windows itself is not the account's.
	assert.Error(t, sameAccount(4))
}

func TestOnWindows_TheLockSaysThatTheLinuxMayRun(t *testing.T) {
	f := Folder(kept(t))
	disk := filepath.Join(t.TempDir(), "ext4.vhdx")
	require.NoError(t, os.WriteFile(disk, []byte("disk"), 0o600))
	assert.False(t, f.Off(), "nothing is known of a folder with no lock")

	release, err := f.Runs(t.Context(), disk)
	require.NoError(t, err)
	assert.False(t, f.Off())
	_, err = f.Runs(t.Context(), disk)
	require.ErrorIs(t, err, ErrRuns)
	alone, err := f.Alone(t.Context())
	require.NoError(t, err)
	pid, there := f.Holder()
	assert.True(t, there)
	assert.Equal(t, os.Getpid(), pid, "what a lock says is read while it is locked")
	require.NoError(t, alone())
	require.NoError(t, release())
	assert.True(t, f.Off())

	// As the machine of WSL has it while it runs.
	held, err := os.Open(disk)
	require.NoError(t, err)
	assert.False(t, f.Off())
	require.NoError(t, held.Close())
	assert.True(t, f.Off())
}
