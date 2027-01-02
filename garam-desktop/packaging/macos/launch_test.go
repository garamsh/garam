package macos_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const noSystem = `echo "garam-linux-holder: garam's Linux is not on this PC" >&2; exit 1`

const built = "1.2.3-dev.4"

// launch is launch.sh over a disk image whose app and holder are the
// shell lines appDoes and holderDoes.
type launch struct {
	root, appDoes, holderDoes string
	// says is what the app answers to --version.
	says string
	env  map[string]string
}

func launching(t *testing.T) *launch {
	t.Helper()
	root := t.TempDir()
	l := &launch{root: root, appDoes: "exec sleep 20", holderDoes: noSystem, says: "garam-desktop version " + built}
	l.env = map[string]string{
		"PATH":                 filepath.Join(root, "bin") + ":" + os.Getenv("PATH"),
		"RUNNER_TEMP":          filepath.Join(root, "temp"),
		"GITHUB_ACTIONS":       "true",
		"MOUNTED":              filepath.Join(root, "garam.app"),
		"STARTS":               filepath.Join(root, "starts"),
		"GARAM_LAUNCH_SECONDS": "1",
		"GARAM_HOLDER_SECONDS": "2",
	}
	require.NoError(t, os.Mkdir(filepath.Join(root, "temp"), 0o700))
	l.write(t, "bin/hdiutil", `case $1 in attach) cp -R "$MOUNTED" "$5/garam.app" ;; detach) rm -rf "$2/garam.app" ;; esac`)
	l.write(t, "bin/security", `case $1 in list-keychains) echo "$KEYCHAINS" ;; find-identity) echo "$IDENTITIES" ;; esac`)
	return l
}

func (l *launch) write(t *testing.T, name, body string) {
	t.Helper()
	path := filepath.Join(l.root, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // a fake that is run
}

// run answers what the script said and which programs it started.
func (l *launch) run(t *testing.T) (said, started string, err error) {
	t.Helper()
	l.write(t, "garam.app/Contents/MacOS/garam-desktop", `if test "${1-}" = --version; then echo '`+l.says+`'; exit; fi`+"\n"+`echo app >>"$STARTS"`+"\n"+l.appDoes)
	l.write(t, "garam.app/"+holder+"/Contents/MacOS/garam-linux-holder", `echo holder >>"$STARTS"`+"\n"+l.holderDoes)
	command := exec.Command("sh", "launch.sh", filepath.Join(l.root, "garam.dmg"), built)
	command.Env = []string{}
	for k, v := range l.env {
		command.Env = append(command.Env, k+"="+v)
	}
	out, err := command.CombinedOutput()
	starts, readErr := os.ReadFile(l.env["STARTS"])
	if !os.IsNotExist(readErr) {
		require.NoError(t, readErr)
	}
	return string(out), strings.Join(strings.Fields(string(starts)), " "), err
}

func TestLaunch_StartsTheAppTwiceAndItsHolderTwice(t *testing.T) {
	l := launching(t)
	said, started, err := l.run(t)
	require.NoError(t, err, said)
	assert.Equal(t, "app app holder holder", started)
	left, err := os.ReadDir(l.env["RUNNER_TEMP"])
	require.NoError(t, err)
	assert.Empty(t, left)
}

// Whatever the signing used is gone before anything that was signed runs.
func TestLaunch_RunsNothingWhereTheSigningIsNotGone(t *testing.T) {
	for name, leave := range map[string]func(*testing.T, *launch){
		"not a runner":      func(_ *testing.T, l *launch) { delete(l.env, "GITHUB_ACTIONS") },
		"a secret":          func(_ *testing.T, l *launch) { l.env["GARAM_MAC_SIGNING_P12_PASSWORD"] = "x" },
		"a profile":         func(_ *testing.T, l *launch) { l.env["GARAM_MAC_PROFILE_LINUX_BASE64"] = "x" },
		"its folder":        func(t *testing.T, l *launch) { l.write(t, "temp/signing.abc/identities", "x") },
		"the certificate":   func(t *testing.T, l *launch) { l.write(t, "temp/x/developer-id.p12", "x") },
		"the app's profile": func(t *testing.T, l *launch) { l.write(t, "temp/x/app.provisionprofile", "x") },
		"its holder's":      func(t *testing.T, l *launch) { l.write(t, "temp/x/linux.provisionprofile", "x") },
		"a keychain's file": func(t *testing.T, l *launch) { l.write(t, "temp/x/other.keychain-db", "x") },
		"a listed keychain": func(_ *testing.T, l *launch) { l.env["KEYCHAINS"] = `"/x/signing.keychain-db"` },
		"an identity": func(_ *testing.T, l *launch) {
			l.env["IDENTITIES"] = `1) AB "Developer ID Application: Example Holder (TEAM123456)"`
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := launching(t)
			leave(t, l)
			said, started, err := l.run(t)
			require.Error(t, err, said)
			assert.Empty(t, started)
			assert.NotContains(t, said, "TEAM123456")
		})
	}
}

func TestLaunch_FailsAnAppThatDoesNotStayUp(t *testing.T) {
	for name, does := range map[string]string{
		"at its first start": "exit 9",
		"when started again": `test "$(grep -c app "$STARTS")" -lt 2 && exec sleep 20; exit 9`,
	} {
		t.Run(name, func(t *testing.T) {
			l := launching(t)
			l.appDoes = does
			said, started, err := l.run(t)
			require.Error(t, err, said)
			assert.Contains(t, said, "ended with status 9")
			assert.NotContains(t, started, "holder")
		})
	}
}

func TestLaunch_FailsAHolderThatDoesNotGetPastTheKey(t *testing.T) {
	for name, does := range map[string]string{
		"the keychain refuses":     `echo "garam-linux-holder: read the key of the logins: the keychain answers -34018" >&2; exit 1`,
		"it is ended as it starts": "kill -9 $$",
		"it ends without a word":   "exit 0",
		"the second time":          `test "$(grep -c holder "$STARTS")" -lt 2 || exit 1; ` + noSystem,
		"it does not end":          "exec sleep 20",
	} {
		t.Run(name, func(t *testing.T) {
			l := launching(t)
			l.holderDoes = does
			said, _, err := l.run(t)
			require.Error(t, err, said)
			assert.Contains(t, said, "the program that holds garam's Linux")
			if name == "it does not end" {
				assert.Contains(t, said, "did not end")
			}
		})
	}
}

func TestLaunch_SaysTheVersionAndFailsAnAppOfAnother(t *testing.T) {
	l := launching(t)

	said, _, err := l.run(t)

	require.NoError(t, err, said)
	assert.Contains(t, said, "launch: the app says: garam-desktop version "+built)

	l = launching(t)
	l.says = "garam-desktop version 1.2.3"

	said, started, err := l.run(t)

	require.Error(t, err, said)
	assert.Contains(t, said, "the app was to say version "+built)
	assert.Empty(t, started)
}

// The workflow runs it last and gives it the version alone.
func TestLaunch_TheWorkflowRunsItWithNoSecretAfterTheLastUpload(t *testing.T) {
	content, err := os.ReadFile("../../../.github/workflows/desktop-signing.yml")
	require.NoError(t, err)
	_, after, found := strings.Cut(string(content), "name: desktop-notarized-")
	require.True(t, found)
	step, _, found := strings.Cut(after, "\n  # The one job that may delete")
	require.True(t, found)
	_, step, found = strings.Cut(step, "- name: start the signed app")
	require.True(t, found)
	assert.NotContains(t, step, "secrets.")
	assert.Equal(t, `
        env:
          VERSION: ${{ inputs.version }}
        run: garam-desktop/packaging/macos/launch.sh "$RUNNER_TEMP/garam.dmg" "$VERSION"
`, step)
}
