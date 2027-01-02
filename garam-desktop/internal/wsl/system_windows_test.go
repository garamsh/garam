package wsl_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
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

	require.NoError(t, d.Walls(ctx, name))
	noWindowsProgramRuns(ctx, t, exe, name)

	// The account that the bots run as cannot write the mark.
	_, err = exe.Run(ctx, nil, "--distribution", name, "--user", "garam", "--exec", "/bin/sh", "-c", "echo x >>/etc/garam/mark.json")
	require.Error(t, err)

	programsAreRunFromTheImage(ctx, t, exe, d, name)
	wallsAreSeenToBeOpen(ctx, t, exe, d, name)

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
	_, err = other.RemoveBroken(ctx, name)
	require.ErrorIs(t, err, wsl.ErrNotOurs)
	losses, err := d.RemoveBroken(ctx, name)
	require.NoError(t, err)
	assert.Equal(t, []wsl.Loss{wsl.LostWork, wsl.LostSignIns}, losses)
	made, err = d.Made(ctx)
	require.NoError(t, err)
	assert.Empty(t, made)
	assert.NoDirExists(t, at[0])
}

// programsAreRunFromTheImage puts garam's programs of this commit in name,
// mounts them and starts the daemon and the gateway from them.
func programsAreRunFromTheImage(ctx context.Context, t *testing.T, exe wsl.Exe, d wsl.Distributions, name string) {
	t.Helper()
	image, err := os.ReadFile(os.Getenv("GARAM_TEST_WSL_PROGRAMS"))
	require.NoError(t, err, "GARAM_TEST_WSL_PROGRAMS names no image")
	digest := sha256.Sum256(image)
	sum := hex.EncodeToString(digest[:])
	as := func(user, script string) (string, error) {
		out, err := exe.Run(ctx, nil, "--distribution", name, "--user", user, "--exec", "/bin/sh", "-c", script)
		return string(out), err
	}

	require.ErrorIs(t, d.AttachPrograms(ctx, name, sum), wsl.ErrPrograms)
	require.NoError(t, d.PutPrograms(ctx, name, bytes.NewReader(image), sum))
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
	require.NoError(t, d.AttachPrograms(ctx, name, sum))

	// The mount is there for what systemd starts, and not for one run alone.
	out, err := as("root", "grep -c /usr/lib/garam/programs /proc/1/mounts")
	require.NoError(t, err)
	assert.Equal(t, "1", strings.TrimSpace(out))
	_, err = as("garam", "/usr/bin/garam-bot --version")
	require.NoError(t, err)
	for _, script := range []string{
		"cat /var/lib/garam-programs/" + sum + ".img >/dev/null",
		"echo x >>/var/lib/garam-programs/" + sum + ".img",
		"touch /usr/lib/garam/programs/x",
		"umount /usr/lib/garam/programs",
	} {
		_, err = as("garam", script)
		assert.Error(t, err, script)
	}
	_, err = as("root", "touch /usr/lib/garam/programs/x")
	assert.Error(t, err, "it is mounted read-only")

	// What starts them is the app's to do. This says what comes of it.
	out, err = as("root", "systemctl --user -M garam@ restart garam-egress garam-bot-daemon 2>&1; sleep 5; "+
		"systemctl --user -M garam@ --no-pager status garam-egress garam-bot-daemon 2>&1; true")
	require.NoError(t, err)
	t.Log(out)

	// A new start of the distribution mounts it again.
	_, err = exe.Run(ctx, nil, "--terminate", name)
	require.NoError(t, err)
	_, err = as("garam", "test ! -e /usr/lib/garam/programs/garam-bot")
	require.NoError(t, err)
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
	_, err = as("garam", "/usr/bin/garam-bot --version")
	require.NoError(t, err)
}

// noWindowsProgramRuns puts a program of Windows in name and tries to have
// it run, by itself and by each address of a way to Windows that name holds.
func noWindowsProgramRuns(ctx context.Context, t *testing.T, exe wsl.Exe, name string) {
	t.Helper()
	program, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	require.NoError(t, err)
	_, err = exe.Run(ctx, bytes.NewReader(program), "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c",
		"cat >/tmp/probe.exe; chmod 0755 /tmp/probe.exe")
	require.NoError(t, err)
	for _, as := range []string{"root", "garam"} {
		out, err := exe.Run(ctx, nil, "--distribution", name, "--user", as, "--exec", "/bin/sh", "-c",
			"cd /tmp; ls -l /run/WSL; timeout 20 ./probe.exe /c ver 2>&1; echo plain $?; "+
				"for s in /run/WSL/*_interop; do WSL_INTEROP=$s timeout 20 ./probe.exe /c ver 2>&1; echo $s $?; done; true")
		require.NoError(t, err)
		t.Logf("a Windows program as %s:\n%s", as, out)
		assert.NotContains(t, string(out), "Microsoft Windows", "a program of Windows ran as %s", as)
	}
	_, err = exe.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c", "rm /tmp/probe.exe")
	require.NoError(t, err)
}

// wallsAreSeenToBeOpen lets the PC into name, by a drive and then by Windows
// programs, and closes it again.
func wallsAreSeenToBeOpen(ctx context.Context, t *testing.T, exe wsl.Exe, d wsl.Distributions, name string) {
	t.Helper()
	root := func(script string) {
		_, err := exe.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c", script)
		require.NoError(t, err)
	}
	stop := func() {
		_, err := exe.Run(ctx, nil, "--terminate", name)
		require.NoError(t, err)
	}
	require.NoError(t, d.Walls(ctx, name))
	root("mkdir -p /mnt/c; mount -t drvfs C: /mnt/c")
	require.ErrorIs(t, d.Walls(ctx, name), wsl.ErrOpen)
	root("umount /mnt/c")
	require.NoError(t, d.Walls(ctx, name))
	const section = `sed -i '/^\[interop\]/,/^$/s/^enabled=.*/enabled=`
	root(section + `true/' /etc/wsl.conf`)
	stop()
	require.ErrorIs(t, d.Walls(ctx, name), wsl.ErrOpen)
	root(section + `false/' /etc/wsl.conf`)
	stop()
	require.NoError(t, d.Walls(ctx, name))
}
