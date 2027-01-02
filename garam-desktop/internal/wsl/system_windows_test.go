package wsl_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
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

	// A time limit ends a run, whatever wsl.exe starts of its own.
	short, stopShort := context.WithTimeout(ctx, 3*time.Second)
	began := time.Now()
	_, err = exe.Run(short, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sleep", "40")
	stopShort()
	require.Error(t, err)
	assert.Less(t, time.Since(began), 15*time.Second, "a limit does not end a run")

	// The account that the bots run as cannot write the mark.
	_, err = exe.Run(ctx, nil, "--distribution", name, "--user", "garam", "--exec", "/bin/sh", "-c", "echo x >>/etc/garam/mark.json")
	require.Error(t, err)

	sum := programsAreRunFromTheImage(ctx, t, exe, d, name)
	aHolderRunsAndEndsIt(ctx, t, exe, d, name, sum)
	wallsAreSeenToBeOpen(ctx, t, exe, d, name, sum)

	// One of the same system that garam did not make, under a name garam gives.
	_, err = exe.Run(ctx, system(), "--import", foreign, filepath.Join(folder, "foreign"), "-", "--version", "2")
	require.NoError(t, err)
	noWindowsProgramRuns(ctx, t, exe, name, foreign)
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
func programsAreRunFromTheImage(ctx context.Context, t *testing.T, exe wsl.Exe, d wsl.Distributions, name string) string {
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

	// The app is to tell what the PC has and start them, and then the
	// daemon answers.
	told, err := exe.Run(ctx, strings.NewReader(startDaemon), "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-s")
	require.NoError(t, err)
	t.Log(string(told))

	// A new start of the distribution mounts it again.
	_, err = exe.Run(ctx, nil, "--terminate", name)
	require.NoError(t, err)
	_, err = as("garam", "test ! -e /usr/lib/garam/programs/garam-bot")
	require.NoError(t, err)
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
	_, err = as("garam", "/usr/bin/garam-bot --version")
	require.NoError(t, err)
	return sum
}

// startDaemon tells what the PC has, as garam's Linux on a Mac is told it,
// and starts the daemon and the gateway.
const startDaemon = `tell() {
	while :; do
		times=$(python3 -I -c 'import time; print(time.clock_gettime(time.CLOCK_BOOTTIME) + 25, time.time() + 25)')
		told="\"until\":${times% *},\"wall\":${times#* }"
		printf '{%s,"networks":["192.168.0.4/24"]}\n' "$told" >/run/garam-pc/.addresses
		printf '{%s,"total":17179869184,"available":8589934592}\n' "$told" >/run/garam-pc/.memory
		printf '{%s,"free":68719476736}\n' "$told" >/run/garam-pc/.disk
		chown garam:garam /run/garam-pc/.addresses /run/garam-pc/.memory /run/garam-pc/.disk
		mv /run/garam-pc/.addresses /run/garam-pc/pc-addresses
		mv /run/garam-pc/.memory /run/garam-pc/pc-memory
		mv /run/garam-pc/.disk /run/garam-pc/pc-disk
		sleep 5
	done
}
tell >/dev/null 2>&1 &
teller=$!
sleep 1
systemctl --user -M garam@ --no-block restart garam-egress garam-bot-daemon
tries=0
until curl -s -o /dev/null --max-time 2 --unix-socket /run/user/1000/garam-bot/api.sock http://garam/; do
	tries=$((tries + 1))
	if [ "$tries" -ge 90 ]; then
		journalctl -b --no-pager -n 60 _SYSTEMD_USER_UNIT=garam-bot-daemon.service
		kill $teller
		exit 1
	fi
	sleep 1
done
kill $teller
systemctl --user -M garam@ --no-pager is-active garam-egress garam-bot-daemon
`

// noWindowsProgramRuns tries to have a program of Windows make a folder of
// the PC from name, by itself and by each address of a way to Windows that
// name holds. Beside it runs other, a distribution that has Windows programs
// on, in which the same try makes the folder.
func noWindowsProgramRuns(ctx context.Context, t *testing.T, exe wsl.Exe, name, other string) {
	t.Helper()
	program, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	require.NoError(t, err)
	root := func(distribution, script string, stdin io.Reader) string {
		out, err := exe.Run(ctx, stdin, "--distribution", distribution, "--user", "root", "--exec", "/bin/sh", "-c", script)
		require.NoError(t, err)
		return string(out)
	}
	root(other, `sed -i '/^\[interop\]/,/^$/s/^enabled=.*/enabled=true/' /etc/wsl.conf`, nil)
	_, err = exe.Run(ctx, nil, "--terminate", other)
	require.NoError(t, err)
	keep, stop := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_, _ = exe.Run(keep, nil, "--distribution", other, "--exec", "/bin/sleep", "300")
	}()
	defer func() { stop(); <-stopped }()

	folder := `C:\Users\Public\garam-probe-` + name
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(folder)) })
	const place = "cat >/tmp/probe.exe; chmod 0755 /tmp/probe.exe"
	try := `cd /tmp; timeout 20 ./probe.exe /c mkdir '` + folder + `' 2>&1; echo plain $?; ` +
		`for s in /run/WSL/*_interop; do WSL_INTEROP=$s timeout 20 ./probe.exe /c mkdir '` + folder + `' 2>&1; echo $s $?; done; true`
	root(other, place, bytes.NewReader(program))
	t.Log(root(other, try, nil))
	require.DirExists(t, folder, "the try makes a folder where Windows programs are on")
	require.NoError(t, os.RemoveAll(folder))

	root(name, place, bytes.NewReader(program))
	for _, as := range []string{"root", "garam"} {
		out, err := exe.Run(ctx, nil, "--distribution", name, "--user", as, "--exec", "/bin/sh", "-c", try)
		require.NoError(t, err)
		t.Logf("a Windows program as %s:\n%s", as, out)
		assert.NoDirExists(t, folder, "a program of Windows ran as %s", as)
	}
	root(name, "rm /tmp/probe.exe", nil)
}

// wallsAreSeenToBeOpen lets the PC into name, by a drive and then by Windows
// programs, and closes it again.
func wallsAreSeenToBeOpen(ctx context.Context, t *testing.T, exe wsl.Exe, d wsl.Distributions, name, sum string) {
	t.Helper()
	root := func(script string) {
		_, err := exe.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c", script)
		require.NoError(t, err)
	}
	stop := func() {
		_, err := exe.Run(ctx, nil, "--terminate", name)
		require.NoError(t, err)
	}
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
	root("mkdir -p /mnt/c; mount -t drvfs C: /mnt/c")
	require.ErrorIs(t, d.AttachPrograms(ctx, name, sum), wsl.ErrOpen)
	root("umount /mnt/c")
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
	root("mkdir -p /mnt/x; mount --bind /etc /mnt/x")
	require.ErrorIs(t, d.AttachPrograms(ctx, name, sum), wsl.ErrOpen)
	root("umount /mnt/x")
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
	const section = `sed -i '/^\[interop\]/,/^$/s/^enabled=.*/enabled=`
	root(section + `true/' /etc/wsl.conf`)
	stop()
	require.ErrorIs(t, d.AttachPrograms(ctx, name, sum), wsl.ErrOpen)
	root(section + `false/' /etc/wsl.conf`)
	stop()
	require.NoError(t, d.AttachPrograms(ctx, name, sum))
}

// aHolderRunsAndEndsIt has a holder start name, which runs already, reach
// its daemon over the bridge and end it in order.
func aHolderRunsAndEndsIt(ctx context.Context, t *testing.T, exe wsl.Exe, d wsl.Distributions, name, sum string) {
	t.Helper()
	// A file that nothing else holds: WSL keeps a distribution's own disk.
	work := filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.WriteFile(work, nil, 0o600))
	dir, err := os.MkdirTemp("", "garam-bridge-*")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	var said locked
	h := &holder.Holder{
		Folder: bridge.Folder(dir), Work: work, Log: slog.New(slog.NewTextHandler(&said, nil)),
		Told: bridge.Told{
			Addresses: func(context.Context) ([]netip.Prefix, error) {
				return []netip.Prefix{netip.MustParsePrefix("192.168.0.4/24")}, nil
			},
			Memory: func(context.Context) (bridge.Memory, error) {
				return bridge.Memory{Total: 16 << 30, Available: 8 << 30}, nil
			},
			Disk: func(context.Context) (bridge.Disk, error) { return bridge.Disk{Free: 64 << 30}, nil },
		},
	}
	h.WithoutLoginsDisk()
	running, quit := context.WithCancel(ctx)
	defer quit()
	ran := make(chan error, 1)
	go func() { ran <- h.Run(running, wsl.NewMachine(d, exe, name, sum)) }()

	answered := func() bool { return holder.Answers(ctx, h.Folder) }
	if !assert.Eventually(t, answered, 3*time.Minute, time.Second, "the daemon does not answer over the bridge") {
		t.Log(said.String())
		quit()
		t.Log(<-ran)
		t.FailNow()
	}
	// A unit that takes a while to stop, and says so once it has: a
	// distribution that is cut rather than ended leaves nothing said.
	const slow = `cat >/etc/systemd/user/garam-slow.service <<'UNIT'
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/true
ExecStop=/bin/sh -c "sleep 20; echo whole >/home/garam/ended-in-order; sync"
TimeoutStopSec=60
UNIT
rm -f /home/garam/ended-in-order
systemctl --user -M garam@ daemon-reload
systemctl --user -M garam@ start garam-slow.service
`
	_, err = exe.Run(ctx, strings.NewReader(slow), "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-s")
	require.NoError(t, err)
	asked := time.Now()
	quit()
	require.NoError(t, <-ran)
	assert.Greater(t, time.Since(asked), 20*time.Second, "the distribution was cut")
	t.Log(said.String())
	t.Log("ended in", time.Since(asked))
	assert.NotContains(t, said.String(), "did not turn off", "the distribution did not end in order")
	out, err := exe.Run(ctx, nil, "--list", "--quiet", "--running")
	if err == nil {
		assert.NotContains(t, string(out), name)
	}
	disks, err := filepath.Glob(filepath.Join(d.Folder, name+"-*", "ext4.vhdx"))
	require.NoError(t, err)
	require.Len(t, disks, 1)
	path, err := windows.UTF16PtrFromString(disks[0])
	require.NoError(t, err)
	disk, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	t.Log("the disk of a distribution that has ended, opened alone:", err)
	if err == nil {
		require.NoError(t, windows.CloseHandle(disk))
	}
	_, err = exe.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/usr/bin/test", "-s", "/home/garam/ended-in-order")
	require.NoError(t, err, "what was to end in order was cut")
	_, err = exe.Run(ctx, nil, "--terminate", name)
	require.NoError(t, err)
}

// locked is a log that is written while it is read.
type locked struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *locked) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *locked) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
