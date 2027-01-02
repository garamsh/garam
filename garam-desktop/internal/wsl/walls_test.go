//go:build linux

package wsl_test

import (
	"context"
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

// inside runs what is run in a distribution by this system's sh, with what
// a distribution has that the test chooses.
type inside struct {
	*fake
	root    string
	interop string
}

func (s inside) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	script := args[len(args)-1]
	if args[0] != "--distribution" || strings.Contains(script, "mark.json") {
		return s.fake.Run(ctx, stdin, args...)
	}
	if strings.Contains(script, `"`) {
		return nil, &wsl.Error{Args: args, Said: "wsl.exe would read the quotation mark"}
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", strings.ReplaceAll(script, "/proc/1/mounts", s.root+"/mounts")) //nolint:gosec // the package's own script
	cmd.Env = []string{"PATH=" + s.root + "/bin:/usr/bin:/bin", "ROOT=" + s.root, "WSL_INTEROP=" + s.interop}
	return cmd.Output()
}

func TestWalls_StartsNoBotWhereThePCIsLetIn(t *testing.T) {
	const ext4, kernel = "/dev/sdd / ext4 rw 0 0\n", "6.18.58.1-microsoft-standard-WSL2"
	for _, tt := range []struct {
		name, user, groups, kernel, interop, mounts string
		open                                        bool
	}{
		{"closed", "1000", "1000", kernel, "", ext4, false},
		{"root", "0", "0", kernel, "", ext4, true},
		{"a second group", "1000", "1000 27", kernel, "", ext4, true},
		{"another kernel", "1000", "1000", "6.18.0-custom", "", ext4, true},
		{"Windows programs", "1000", "1000", kernel, "/run/WSL/9_interop", ext4, true},
		{"a drive", "1000", "1000", kernel, "", ext4 + `C:\134 /mnt/c 9p rw 0 0` + "\n", true},
		{"a drive the new way", "1000", "1000", kernel, "", ext4 + "drvfs /home/garam/c drvfs rw 0 0\n", true},
		{"mounts that cannot be read", "1000", "1000", kernel, "", "garbage\n", true},
		{"no mounts", "1000", "1000", kernel, "", "", true},
	} {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "bin"), 0o700))
		for name, body := range map[string]string{
			"id":    "case $1 in -u) echo " + tt.user + " ;; -G) echo " + tt.groups + " ;; esac",
			"uname": "echo " + tt.kernel,
		} {
			require.NoError(t, os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // a stand-in that has to run
		}
		require.NoError(t, os.WriteFile(filepath.Join(root, "mounts"), []byte(tt.mounts), 0o600))
		f := newFake()
		d := distributions(t, f)
		name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
		require.NoError(t, err)
		d.WSL = inside{fake: f, root: root, interop: tt.interop}

		err = d.Walls(t.Context(), name)

		if tt.open {
			require.ErrorIs(t, err, wsl.ErrOpen, tt.name)
		} else {
			require.NoError(t, err, tt.name)
		}
	}
}

func TestWalls_ChecksNoDistributionOfAnother(t *testing.T) {
	f := newFake()
	assert.ErrorIs(t, distributions(t, f).Walls(t.Context(), "Ubuntu"), wsl.ErrNotOurs)
}
