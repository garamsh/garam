package pkexec

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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

func TestConfirm_RunsThePackagesProgramWhereItsActionIsInstalled(t *testing.T) {
	for _, installed := range []struct {
		program, action bool
		want            string
	}{
		{program: true, action: true, want: "garam-confirm"},
		{program: true, want: "true"},
		{action: true, want: "true"},
		{want: "true"},
	} {
		c, ran := standIn(t, "exit 0")
		dir := t.TempDir()
		c.worded, c.action = filepath.Join(dir, "garam-confirm"), filepath.Join(dir, "policy")
		if installed.program {
			require.NoError(t, os.WriteFile(c.worded, nil, 0o600))
		}
		if installed.action {
			require.NoError(t, os.WriteFile(c.action, nil, 0o600))
		}

		require.NoError(t, c.Confirm(t.Context(), remote.Act{Kind: remote.ActTurnOn}))

		got, err := os.ReadFile(ran) //nolint:gosec // the test's own file
		require.NoError(t, err)
		assert.Equal(t, want(dir, installed.want), strings.TrimSpace(string(got)), "%+v", installed)
	}
}

func want(dir, program string) string {
	if program == "true" {
		return "--disable-internal-agent /usr/bin/true"
	}
	return "--disable-internal-agent " + filepath.Join(dir, program)
}

// The action names the program by its path, asks every session for the
// administrator's password and keeps none it was given.
func TestNew_RunsWhatThePackagesActionNames(t *testing.T) {
	policy, err := os.ReadFile("../../../../packaging/polkit/" + filepath.Base(wordedAction))
	require.NoError(t, err)
	var read struct {
		Actions []struct {
			ID       string `xml:"id,attr"`
			Defaults struct {
				Any      string `xml:"allow_any"`
				Inactive string `xml:"allow_inactive"`
				Active   string `xml:"allow_active"`
			} `xml:"defaults"`
			Annotations []struct {
				Key   string `xml:"key,attr"`
				Value string `xml:",chardata"`
			} `xml:"annotate"`
		} `xml:"action"`
	}
	require.NoError(t, xml.Unmarshal(policy, &read))

	require.Len(t, read.Actions, 1)
	action := read.Actions[0]
	assert.Equal(t, "sh.garam.remote.confirm", action.ID)
	assert.Equal(t, "auth_admin", action.Defaults.Any)
	assert.Equal(t, "auth_admin", action.Defaults.Inactive)
	assert.Equal(t, "auth_admin", action.Defaults.Active)
	require.Len(t, action.Annotations, 1)
	assert.Equal(t, "org.freedesktop.policykit.exec.path", action.Annotations[0].Key)
	assert.Equal(t, New().worded, action.Annotations[0].Value)
	nfpm, err := os.ReadFile("../../../../packaging/nfpm.yaml")
	require.NoError(t, err)
	assert.Contains(t, string(nfpm), "dst: "+wordedProgram+"\n")
	assert.Contains(t, string(nfpm), "dst: "+wordedAction+"\n")
}
