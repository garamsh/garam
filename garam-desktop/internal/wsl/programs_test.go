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
	script = strings.ReplaceAll(script, "/var/lib/garam-programs", s.root+"/programs")
	script = strings.ReplaceAll(script, "/usr/lib/garam/programs", s.root+"/mount")
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script) //nolint:gosec // the package's own script
	cmd.Stdin = stdin
	cmd.Env = []string{"PATH=" + s.root + "/bin:/usr/bin:/bin", "ROOT=" + s.root}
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
	// mounted holds the file that is mounted.
	for name, body := range map[string]string{
		"mountpoint": `test -f "$ROOT/mounted"`,
		// The device is a copy of the file, or of what the test puts in its
		// place.
		"mount":  `test "$4 $5" = "ro,nosuid,nodev $ROOT/loop" || exit 1; cat "$ROOT/backing" >"$ROOT/mounted"; cat "$ROOT/backing" >>"$ROOT/mounts"`,
		"umount": `rm "$ROOT/mounted"`,
		"losetup": `case $1 in
-j) grep -qxF "$2" "$ROOT/mounted" && echo "/dev/loop0: $2"; true ;;
--find) echo "$4" >"$ROOT/backing"; if test -e "$ROOT/swapped"; then cp "$ROOT/swapped" "$ROOT/loop"; else cp "$4" "$ROOT/loop"; fi; echo "$ROOT/loop" ;;
-d) rm "$ROOT/loop" ;;
esac`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // a stand-in that has to run
	}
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
	assert.Equal(t, file(second)+"\n", read(t, filepath.Join(root, "mounted")))
	require.NoError(t, d.PutPrograms(t.Context(), name, strings.NewReader("third"), third, second))
	assert.NoFileExists(t, file(first))

	// What was changed since is not mounted, and neither is a link. The
	// device is what is hashed, and none stays.
	require.NoError(t, os.Remove(filepath.Join(root, "mounted")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "swapped"), []byte("another"), 0o600))
	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, third), wsl.ErrPrograms)
	require.NoError(t, os.Remove(filepath.Join(root, "swapped")))
	assert.NoFileExists(t, filepath.Join(root, "loop"))
	require.NoError(t, os.WriteFile(file(third), []byte("changed"), 0o600))
	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, third), wsl.ErrPrograms)
	elsewhere := filepath.Join(root, "elsewhere")
	require.NoError(t, os.WriteFile(elsewhere, []byte("third"), 0o600))
	require.NoError(t, os.Remove(file(third)))
	require.NoError(t, os.Symlink(elsewhere, file(third)))
	require.ErrorIs(t, d.AttachPrograms(t.Context(), name, third), wsl.ErrPrograms)
	assert.NoFileExists(t, filepath.Join(root, "mounted"))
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
