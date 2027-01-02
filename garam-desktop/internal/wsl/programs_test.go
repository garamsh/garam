//go:build linux

package wsl_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// shell runs what is run in a distribution by this system's sh, with its
// folders under root and stand-ins for what mounts.
type shell struct {
	*fake
	root string
	t    *testing.T
}

func (s shell) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	script := args[len(args)-1]
	if args[0] != "--distribution" || strings.Contains(script, "mark.json") {
		return s.fake.Run(ctx, stdin, args...)
	}
	assert.NotContains(s.t, script, `"`, "wsl.exe would read it")
	const path = "PATH=/usr/sbin:/usr/bin:/sbin:/bin; "
	assert.True(s.t, strings.HasPrefix(script, path), "the system's programs and no other")
	script = strings.TrimPrefix(script, path)
	script = strings.ReplaceAll(script, "/proc/1/mounts", s.root+"/walls")
	script = strings.ReplaceAll(script, "/var/lib/garam-programs", s.root+"/programs")
	script = strings.ReplaceAll(script, "/usr/lib/garam/programs", s.root+"/mount")
	script = strings.ReplaceAll(script, "/run/garam-programs.lock", s.root+"/lock")
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script) //nolint:gosec // the package's own script
	cmd.Stdin = stdin
	interop, _ := os.ReadFile(filepath.Join(s.root, "interop")) //nolint:gosec // in the test's folder
	cmd.Env = []string{"PATH=" + s.root + "/bin:/usr/bin:/bin", "ROOT=" + s.root, "WSL_INTEROP=" + string(interop)}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, &wsl.Error{Args: args, Said: string(out), Err: err}
	}
	return out, nil
}

// programs is a distribution of garam's and what its root has mounted.
func programs(t *testing.T) (wsl.Distributions, string, string) {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "bin"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "dev"), 0o700))
	// A device is a copy of its file, and dev.back the file's name. mounted
	// holds a line of device and file for each mount, the top one last.
	for name, body := range map[string]string{
		"id":         `case $1 in -u) echo 1000 ;; -G) echo 1000 ;; esac`,
		"uname":      "echo 6.18.58.1-microsoft-standard-WSL2",
		"mountpoint": `test -s "$ROOT/mounted"`,
		"findmnt":    `cut -d " " -f 1 "$ROOT/mounted"`,
		"mount": `test "$4" = "ro,nosuid,nodev" || exit 1; test ! -e "$ROOT/slow" || sleep 0.5
f=$(cat "$5.back"); echo "$5 $f" >>"$ROOT/mounted"; echo "$f" >>"$ROOT/mounts"`,
		"umount": `sed -i '$d' "$ROOT/mounted"`,
		"sync":   `test ! -e "$ROOT/full"`,
		"losetup": `case $1 in
-n) if test "$3" = BACK-FILE; then grep "^$4 " "$ROOT/mounted" | tail -n 1 | cut -d " " -f 2
	else for b in "$ROOT"/dev/*.back; do test ! -e "$b" || echo "${b%.back} $(cat "$b")"; done; fi ;;
--find) n=0; while test -e "$ROOT/dev/loop$n"; do n=$((n + 1)); done; d=$ROOT/dev/loop$n
	if test -e "$ROOT/swapped"; then cp "$ROOT/swapped" $d; else cp "$4" $d; fi; echo "$4" >$d.back; echo $d ;;
-d) rm -f "$2" "$2.back" ;;
esac`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // a stand-in that has to run
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "walls"), []byte("/dev/sdd / ext4 rw 0 0\n"), 0o600))
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	d.WSL = shell{fake: f, root: root, t: t}
	return d, name, root
}

func sum(content string) string {
	s := sha256.Sum256([]byte(content))
	return hex.EncodeToString(s[:])
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // in the test's folder
	require.NoError(t, err)
	return string(b)
}

// onTop is the files that are mounted, one over another.
func onTop(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	for line := range strings.Lines(read(t, filepath.Join(root, "mounted"))) {
		files = append(files, strings.Fields(line)[1])
	}
	return files
}

// devices is the loop devices that are left.
func devices(t *testing.T, root string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(root, "dev", "*"))
	require.NoError(t, err)
	return found
}

func TestPrograms_AreKeptAndMountedWhereTheyAreWhatWasChecked(t *testing.T) {
	d, name, root := programs(t)
	first, second, third := sum("first"), sum("second"), sum("third")
	file := func(sum string) string { return filepath.Join(root, "programs", sum+".img") }

	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, first), wsl.ErrPrograms, "none is there")
	require.ErrorIs(t, d.PutPrograms(t.Context(), name, strings.NewReader("other bytes"), first), wsl.ErrPrograms)
	assert.NoFileExists(t, file(first))
	left, err := os.ReadDir(filepath.Join(root, "programs"))
	require.NoError(t, err)
	assert.Empty(t, left)

	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("first"), first))
	info, err := os.Stat(file(first))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	require.NoError(t, d.AttachPrograms(t.Context(), name, first))
	require.NoError(t, d.AttachPrograms(t.Context(), name, first))
	assert.Equal(t, file(first)+"\n", read(t, filepath.Join(root, "mounts")), "once")

	// The next keeps the one before, and takes its place where it is mounted.
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("second"), second, first))
	assert.FileExists(t, file(first))
	require.NoError(t, d.AttachPrograms(t.Context(), name, second))
	assert.Equal(t, []string{file(second)}, onTop(t, root))
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("third"), third, second))
	assert.NoFileExists(t, file(first))

	// What was changed since is not mounted, and neither is a link. The
	// device is what is hashed, and none stays.
	require.NoError(t, os.Remove(filepath.Join(root, "mounted")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "swapped"), []byte("another"), 0o600))
	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, third), wsl.ErrPrograms)
	require.NoError(t, os.Remove(filepath.Join(root, "swapped")))
	assert.Empty(t, devices(t, root))
	require.NoError(t, os.WriteFile(file(third), []byte("changed"), 0o600))
	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, third), wsl.ErrPrograms)
	elsewhere := filepath.Join(root, "elsewhere")
	require.NoError(t, os.WriteFile(elsewhere, []byte("third"), 0o600))
	require.NoError(t, os.Remove(file(third)))
	require.NoError(t, os.Symlink(elsewhere, file(third)))
	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, third), wsl.ErrPrograms)
	assert.NoFileExists(t, filepath.Join(root, "mounted"))
}

// A run that was ended between the device and the mount leaves a device of
// an image that is not the one mounted.
func TestPrograms_AreMountedByWhatIsMountedAndNotByADeviceThatIsLeft(t *testing.T) {
	d, name, root := programs(t)
	first, second := sum("first"), sum("second")
	file := func(sum string) string { return filepath.Join(root, "programs", sum+".img") }
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("first"), first))
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("second"), second, first))
	require.NoError(t, d.AttachPrograms(t.Context(), name, first))
	left := filepath.Join(root, "dev", "loop7")
	require.NoError(t, os.WriteFile(left, []byte("second"), 0o600))
	require.NoError(t, os.WriteFile(left+".back", []byte(file(second)+"\n"), 0o600))

	require.NoError(t, d.AttachPrograms(t.Context(), name, second))
	assert.Equal(t, []string{file(second)}, onTop(t, root))
	assert.NoFileExists(t, left)

	// One mounted over another: the one on top is what runs.
	require.NoError(t, os.WriteFile(filepath.Join(root, "mounted"),
		[]byte("a "+file(second)+"\nb "+file(first)+"\n"), 0o600))
	require.NoError(t, d.AttachPrograms(t.Context(), name, second))
	assert.Equal(t, []string{file(second)}, onTop(t, root))
}

func TestPrograms_AreMountedByOneRunAtATime(t *testing.T) {
	d, name, root := programs(t)
	first := sum("first")
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("first"), first))
	require.NoError(t, os.WriteFile(filepath.Join(root, "slow"), nil, 0o600))
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- d.AttachPrograms(t.Context(), name, first) }()
	}
	require.NoError(t, <-done)
	require.NoError(t, <-done)
	assert.Len(t, onTop(t, root), 1)
}

func TestPrograms_LeaveNothingOfOneThatDidNotComeAndKeepTheMountedOne(t *testing.T) {
	d, name, root := programs(t)
	first, second, third := sum("first"), sum("second"), sum("third")
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("first"), first))
	require.NoError(t, d.AttachPrograms(t.Context(), name, first))

	// A disk with no room.
	require.NoError(t, os.WriteFile(filepath.Join(root, "full"), nil, 0o600))
	require.Error(t, d.PutPrograms(t.Context(), name, strings.NewReader("second"), second))
	left, err := os.ReadDir(filepath.Join(root, "programs"))
	require.NoError(t, err)
	require.Len(t, left, 1)
	assert.Equal(t, first+".img", left[0].Name())
	require.NoError(t, os.Remove(filepath.Join(root, "full")))

	// No caller named the mounted one to keep.
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("second"), second))
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("third"), third))
	assert.FileExists(t, filepath.Join(root, "programs", first+".img"))
	assert.NoFileExists(t, filepath.Join(root, "programs", second+".img"))
}

func TestPrograms_ArePutInNoDistributionOfAnother(t *testing.T) {
	d, name, _ := programs(t)
	other := d
	other.Folder = filepath.Join(t.TempDir(), "linux")
	for _, err := range []error{
		other.PutPrograms(t.Context(), name, bytes.NewReader(nil), sum("")),
		other.AttachPrograms(t.Context(), name, sum("")),
		d.AttachPrograms(t.Context(), "Ubuntu", sum("")),
	} {
		require.ErrorIs(t, err, wsl.ErrNotOurs)
	}
	assert.Error(t, d.AttachPrograms(t.Context(), name, "x; rm -rf /"))
	assert.Error(t, d.PutPrograms(t.Context(), name, nil, sum(""), "x; rm -rf /"))
	assert.False(t, errors.Is(d.AttachPrograms(t.Context(), name, "y"), wsl.ErrPrograms))
}
