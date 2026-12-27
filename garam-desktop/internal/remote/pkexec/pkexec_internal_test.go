package pkexec

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
)

func asAPerson() int { return 1000 }

// standIn is a program in pkexec's place which notes what it was run
// with and then does then.
func standIn(t *testing.T, then string) (Confirmer, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	program := filepath.Join(dir, "pkexec")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\necho \"$@\" >"+ran+"\n"+then+"\n"), 0o700)) //nolint:gosec // the test's own program
	return Confirmer{pkexec: program, nothing: "/usr/bin/true", uid: asAPerson}, ran
}

func TestConfirm_PassesOnceTheAdministratorsProgramRan(t *testing.T) {
	c, ran := standIn(t, "exit 0")

	require.NoError(t, c.Confirm(t.Context(), remote.Act{Kind: remote.ActTurnOn}))

	got, err := os.ReadFile(ran) //nolint:gosec // the test's own file
	require.NoError(t, err)
	assert.Equal(t, "--disable-internal-agent /usr/bin/true\n", string(got))
}

// pkexec ends with 126 for a question that was closed and with 127 for a
// person not allowed or a session nobody can be asked in.
func TestConfirm_RefusesWhateverElsePkexecAnswers(t *testing.T) {
	for status, want := range map[int]error{1: remote.ErrNotConfirmed, 126: remote.ErrNotConfirmed, 127: remote.ErrNotAsked} {
		c, _ := standIn(t, "exit "+strconv.Itoa(status))

		err := c.Confirm(t.Context(), remote.Act{Kind: remote.ActTurnOn})

		assert.ErrorIs(t, err, want, "status %d", status)
	}
}

func TestConfirm_RefusesAnAppRunAsTheAdministratorWithoutAsking(t *testing.T) {
	c, ran := standIn(t, "exit 0")
	c.uid = func() int { return 0 }

	err := c.Confirm(t.Context(), remote.Act{Kind: remote.ActTurnOn})

	assert.ErrorIs(t, err, remote.ErrAsAdministrator)
	assert.NoFileExists(t, ran)
}

func TestConfirm_RefusesWhereThereIsNoPkexec(t *testing.T) {
	c := Confirmer{pkexec: filepath.Join(t.TempDir(), "none"), nothing: "/usr/bin/true", uid: asAPerson}

	err := c.Confirm(t.Context(), remote.Act{Kind: remote.ActTurnOn})

	assert.ErrorIs(t, err, remote.ErrCannotConfirm)
}

func TestConfirm_EndsWithTheStepThatAsked(t *testing.T) {
	c, _ := standIn(t, "sleep 60")
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	err := c.Confirm(ctx, remote.Act{Kind: remote.ActTurnOn})

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
