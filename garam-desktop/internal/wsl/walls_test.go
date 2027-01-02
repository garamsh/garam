//go:build linux

package wsl_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// observed is /proc/1/mounts of a distribution of garam's as WSL 2 had it
// on a Windows runner, with the programs where MOUNT is.
const observed = `none /usr/lib/modules/6.18.58.1-microsoft-standard-WSL2 overlay rw 0 0
/dev/sdb /usr/src/linux-headers-6.18.58.1-microsoft-standard-WSL2 ext4 ro 0 0
none /mnt/wsl tmpfs rw 0 0
/dev/sdd / ext4 rw 0 0
none /mnt/wslg tmpfs rw 0 0
/dev/sdd /mnt/wslg/distro ext4 ro 0 0
rootfs /init rootfs ro 0 0
none /dev devtmpfs rw 0 0
sysfs /sys sysfs rw 0 0
proc /proc proc rw 0 0
devpts /dev/pts devpts rw 0 0
binfmt_misc /proc/sys/fs/binfmt_misc binfmt_misc rw 0 0
cgroup2 /sys/fs/cgroup cgroup2 rw 0 0
none /mnt/wslg/versions.txt overlay rw 0 0
none /mnt/wslg/doc overlay rw 0 0
mqueue /dev/mqueue mqueue rw 0 0
tracefs /sys/kernel/tracing tracefs rw 0 0
debugfs /sys/kernel/debug debugfs rw 0 0
hugetlbfs /dev/hugepages hugetlbfs rw 0 0
fusectl /sys/fs/fuse/connections fusectl rw 0 0
configfs /sys/kernel/config configfs rw 0 0
/dev/loop0 MOUNT squashfs ro 0 0
`

// with puts another stand-in in the place of one.
func with(t *testing.T, root, name, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // a stand-in that has to run
}

func TestPrograms_AreNotMountedWhereThePCIsLetIn(t *testing.T) {
	plus := func(line string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			mounts := strings.ReplaceAll(observed, "MOUNT", filepath.Join(root, "mount"))
			if line != "" {
				mounts += line + "\n"
			}
			require.NoError(t, os.WriteFile(filepath.Join(root, "walls"), []byte(mounts), 0o600))
		}
	}
	stand := func(name, body string) func(*testing.T, string) {
		return func(t *testing.T, root string) { with(t, root, name, body) }
	}
	file := func(name, content string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
		}
	}
	for name, let := range map[string]func(*testing.T, string){
		"root":                stand("id", "case $1 in -u) echo 0 ;; -G) echo 1000 ;; esac"),
		"a second group":      stand("id", "case $1 in -u) echo 1000 ;; -G) echo 1000 27 ;; esac"),
		"no account":          stand("id", "exit 1"),
		"another kernel":      stand("uname", "echo 6.18.0-custom"),
		"Windows programs":    file("interop", "/run/WSL/9_interop"),
		"a drive":             plus(`C:\134 /mnt/c 9p rw 0 0`),
		"a drive, drvfs":      plus("drvfs /home/garam/c drvfs rw 0 0"),
		"a drive, virtiofs":   plus("c /mnt/c virtiofs rw 0 0"),
		"a share":             plus("//pc/c$ /mnt/share cifs rw 0 0"),
		"a network folder":    plus("pc:/c /mnt/share nfs rw 0 0"),
		"a fuse folder":       plus("sshfs /mnt/share fuse.sshfs rw 0 0"),
		"another disk":        plus("/dev/sde /mnt/wsl/Ubuntu ext4 rw 0 0"),
		"another image":       plus("/dev/loop1 /mnt/x squashfs ro 0 0"),
		"another overlay":     plus("none /mnt/x overlay rw 0 0"),
		"a line that is none": plus("garbage"),
		"no mounts":           file("walls", ""),
		"mounts not there": func(t *testing.T, root string) {
			require.NoError(t, os.Remove(filepath.Join(root, "walls")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, distribution, root := programs(t)
			first := sum("first")
			require.NoError(t, d.PutPrograms(t.Context(), distribution, strings.NewReader("first"), first))
			plus("")(t, root)
			require.NoError(t, d.AttachPrograms(t.Context(), distribution, first), "as it was seen")

			let(t, root)

			// Also where the image is mounted already, and where not.
			require.ErrorIs(t, d.AttachPrograms(t.Context(), distribution, first), wsl.ErrOpen)
			require.NoError(t, os.Remove(filepath.Join(root, "mounted")))
			require.ErrorIs(t, d.AttachPrograms(t.Context(), distribution, first), wsl.ErrOpen)
			assert.NoFileExists(t, filepath.Join(root, "mounted"))
		})
	}
}

// silent is a wsl.exe that says nothing of what it was to run.
type silent struct {
	*fake
	t *testing.T
}

func (s silent) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	if script := args[len(args)-1]; args[0] != "--distribution" || strings.Contains(script, "mark.json") {
		return s.fake.Run(ctx, stdin, args...)
	}
	_, bounded := ctx.Deadline()
	assert.True(s.t, bounded, "a start waits only so long")
	return nil, errors.New("no answer")
}

func TestPrograms_AreNotMountedWhereTheWallsWereNotRead(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	d.WSL = silent{fake: f, t: t}

	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, sum("")), wsl.ErrOpen)
}
