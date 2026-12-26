//go:build !windows

package disk

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/cowork"
)

// The environment of the run of this test binary that is killed.
const (
	killRoot = "GARAM_TEST_KILL_ROOT"
	killAt   = "GARAM_TEST_KILL_AT"
)

func fixedKey(t *testing.T) *pagetest.Keyring {
	t.Helper()
	ring := &pagetest.Keyring{}
	require.NoError(t, ring.Set(t.Context(), page.KeyRef, secret.Value(strings.Repeat("11", 32))))
	return ring
}

func contentOf(t *testing.T, s *Store, id string) string {
	t.Helper()
	content, err := s.PageFile(t.Context(), id)
	require.NoError(t, err)
	r, err := content.Open(t.Context())
	require.NoError(t, err)
	data, err := io.ReadAll(r)
	require.NoError(t, err)
	return string(data)
}

func upload1(t *testing.T, s *Store, start document.CoworkUploadStart, data string) document.CoworkFile {
	t.Helper()
	up, err := s.StartUpload(t.Context(), start)
	require.NoError(t, err)
	for n := range cowork.PieceCount(start.Size) {
		from := n * cowork.PieceSize
		require.NoError(t, s.PutPart(t.Context(), up.ID, n, strings.NewReader(data[from:min(len(data), from+cowork.PieceSize)])))
	}
	file, err := s.FinishUpload(t.Context(), "owner", up.ID)
	require.NoError(t, err)
	return file
}

// TestKilled replaces the file of the only page and is killed, with no
// chance to tidy, as a write of the name at killAt begins.
func TestKilled(t *testing.T) {
	root := os.Getenv(killRoot)
	if root == "" {
		t.Skip("run by TestFiles_AKillWhileSealingLeavesTheOldFile")
	}
	s, err := Open(t.Context(), root, fixedKey(t), time.Now)
	require.NoError(t, err)
	pages, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	s.vault.Fault = func(op, name string) error {
		if op == "write" && strings.HasSuffix(name, os.Getenv(killAt)) {
			require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGKILL))
			select {}
		}
		return nil
	}
	data := strings.Repeat("n", cowork.PieceSize+1)
	upload1(t, s, document.CoworkUploadStart{
		Name: "new.txt", Size: int64(len(data)), Page: pages[0].ID, Version: pages[0].Version,
	}, data)
	t.Fatal("was not killed")
}

func TestFiles_AKillWhileSealingLeavesTheOldFile(t *testing.T) {
	for name, at := range map[string]string{
		"sealing the second piece": ".1.cw",
		"writing the page":         "-page",
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "cowork")
			s, err := Open(t.Context(), root, fixedKey(t), time.Now)
			require.NoError(t, err)
			old := upload1(t, s, document.CoworkUploadStart{Name: "old.txt", Size: 3}, "old")
			if at == "-page" {
				at = old.Page + ".cw"
			}

			run := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestKilled$")
			run.Env = append(os.Environ(), killRoot+"="+root, killAt+"="+at)
			out, err := run.CombinedOutput()
			var died *exec.ExitError
			require.ErrorAs(t, err, &died, "%s", out)
			require.Equal(t, syscall.SIGKILL, died.Sys().(syscall.WaitStatus).Signal(), "%s", out)
			left, err := filepath.Glob(filepath.Join(root, "*.f*.[0-9]*.cw"))
			require.NoError(t, err)
			require.Greater(t, len(left), 1, "the new file was partway")

			again, err := Open(t.Context(), root, fixedKey(t), time.Now)
			require.NoError(t, err)

			assert.Equal(t, "old", contentOf(t, again, old.Page))
			left, err = filepath.Glob(filepath.Join(root, "*.f*.[0-9]*.cw"))
			require.NoError(t, err)
			assert.Len(t, left, 1, "what no page names is swept at the start")
		})
	}
}
