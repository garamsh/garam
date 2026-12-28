package personaltask_test

import (
	"bufio"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

// A program killed while it holds the lock holds nothing after.
func TestStore_AKilledProgramLetsItsLockGo(t *testing.T) {
	if root := os.Getenv("GARAM_HOLD_LOCK"); root != "" {
		vault, err := page.Open(t.Context(), root, &pagetest.Keyring{})
		require.NoError(t, err)
		_, err = vault.Lock(t.Context(), "tasks")
		require.NoError(t, err)
		_, _ = os.Stdout.WriteString("held\n")
		select {}
	}
	f := newFolder(t)
	holder := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStore_AKilledProgramLetsItsLockGo$")
	holder.Env = append(os.Environ(), "GARAM_HOLD_LOCK="+f.root)
	out, err := holder.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, holder.Start())
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "held\n", line)
	require.NoError(t, holder.Process.Kill())
	require.Error(t, holder.Wait())

	release, err := f.vault.Lock(t.Context(), "tasks")
	require.NoError(t, err)
	require.NoError(t, release())
}
