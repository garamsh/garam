package wsl_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// systemOfTheBuild is the system.tar.zst of garam's Linux, which the
// linux-system workflow builds and hands to its Windows runner. The test
// registers distributions in the account it runs in.
func systemOfTheBuild(t *testing.T) func() io.Reader {
	t.Helper()
	file := os.Getenv("GARAM_TEST_WSL_SYSTEM")
	if file == "" {
		t.Skip("GARAM_TEST_WSL_SYSTEM names no system")
	}
	return func() io.Reader {
		f, err := os.Open(file)
		require.NoError(t, err)
		t.Cleanup(func() { _ = f.Close() })
		z, err := zstd.NewReader(f)
		require.NoError(t, err)
		t.Cleanup(z.Close)
		return z
	}
}

func TestOnWindows_DistributionsAreMadeMarkedAndOnlyOursRemoved(t *testing.T) {
	system := systemOfTheBuild(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	exe, err := wsl.System()
	require.NoError(t, err)
	// Not t.TempDir: a disk file is held until its distribution is gone.
	folder, err := os.MkdirTemp("", "garam-wsl-*")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(folder)) })
	d := wsl.Distributions{WSL: exe, Folder: filepath.Join(folder, "linux")}
	const foreign = "garam-linux-20000101T000000Z"
	t.Cleanup(func() {
		for _, name := range []string{"garam-linux-" + snapshot, foreign} {
			_, _ = exe.Run(context.Background(), nil, "--unregister", name)
		}
	})

	made, err := d.Made(ctx)
	require.NoError(t, err)
	require.Empty(t, made)

	name, err := d.Import(ctx, snapshot, system())
	require.NoError(t, err)
	made, err = d.Made(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{name}, made)

	// What a start of it finds of the PC, as root and as the account.
	for _, as := range []string{"root", "garam"} {
		out, err := exe.Run(ctx, nil, "--distribution", name, "--user", as, "--exec", "/bin/sh", "-c",
			"id; uname -r; cat /proc/self/mounts; ls -l /proc/sys/fs/binfmt_misc /run/WSL /mnt; cat /proc/sys/fs/binfmt_misc/WSLInterop* /sys/kernel/security/lsm; env; true")
		require.NoError(t, err)
		t.Logf("as %s:\n%s", as, out)
	}

	// The account that the bots run as cannot write the mark.
	_, err = exe.Run(ctx, nil, "--distribution", name, "--user", "garam", "--exec", "/bin/sh", "-c", "echo x >>/etc/garam/mark.json")
	require.Error(t, err)

	// One of the same system that garam did not make, under a name garam gives.
	_, err = exe.Run(ctx, system(), "--import", foreign, filepath.Join(folder, "foreign"), "-", "--version", "2")
	require.NoError(t, err)
	require.ErrorIs(t, d.Remove(ctx, foreign), wsl.ErrNotOurs)
	other := d
	other.Folder = filepath.Join(folder, "other")
	other.Locations = wsl.Locations
	require.ErrorIs(t, other.Remove(ctx, name), wsl.ErrNotOurs)

	// No group of the PC's other accounts is on the disk's file.
	disks, err := filepath.Glob(filepath.Join(d.Folder, name+"-*", "ext4.vhdx"))
	require.NoError(t, err)
	require.Len(t, disks, 1)
	sd, err := windows.GetNamedSecurityInfo(disks[0], windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	t.Log(sd.String())
	for _, group := range []string{";;;WD)", ";;;BU)", ";;;AU)"} {
		assert.NotContains(t, sd.String(), group)
	}

	// Where Windows records it is what tells a broken one to be ours.
	at, err := wsl.Locations(name)
	require.NoError(t, err)
	require.Len(t, at, 1)
	d.Locations = wsl.Locations
	_, err = exe.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c", "rm /bin/sh")
	require.NoError(t, err)
	require.Error(t, d.Remove(ctx, name))
	require.ErrorIs(t, other.RemoveBroken(ctx, name), wsl.ErrNotOurs)
	require.NoError(t, d.RemoveBroken(ctx, name))
	made, err = d.Made(ctx)
	require.NoError(t, err)
	assert.Empty(t, made)
	assert.NoDirExists(t, at[0])
}
