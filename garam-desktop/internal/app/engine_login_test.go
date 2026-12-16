package app_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// fakeLogins answers one login, or an error, for every engine.
type fakeLogins struct {
	login string
	err   error
	read  []string
}

func (f *fakeLogins) Read(_ context.Context, harness string) ([]byte, error) {
	f.read = append(f.read, harness)
	if f.err != nil {
		return nil, f.err
	}
	return []byte(f.login), nil
}

func TestImportEngineLogin_HandsTheLoginToGaramBotThroughPkexec(t *testing.T) {
	runner := &fakeRunner{output: []byte("the codex login was copied to /var/lib/garam-bot-daemon/engines/codex\n")}
	logins := &fakeLogins{login: `{"tokens":{"id_token":"x"}}`}

	got := app.NewDaemonService(runner, logins, app.DaemonFolders{}).ImportEngineLogin(t.Context(), "codex")

	assert.Equal(t, app.DaemonEngineLogin{Outcome: app.EngineLoginImported}, got)
	assert.Equal(t, []string{"pkexec", "garam-bot", "engine-login", "import", "codex"}, runner.ran)
	assert.Equal(t, `{"tokens":{"id_token":"x"}}`, runner.input, "the login goes on the standard input, never as an argument")
}

func TestImportEngineLogin_SaysWhatTheAskCameTo(t *testing.T) {
	cases := map[string]struct {
		logins *fakeLogins
		output string
		err    error
		want   app.DaemonEngineLogin
	}{
		"no login":   {logins: &fakeLogins{err: app.ErrNoEngineLogin}, want: app.DaemonEngineLogin{Outcome: app.EngineLoginNone}},
		"unreadable": {logins: &fakeLogins{err: errors.New("opencode auth export: exit status 1: database locked")}, want: app.DaemonEngineLogin{Outcome: app.EngineLoginFailed, Detail: "opencode auth export: exit status 1: database locked"}},
		"no pkexec":  {logins: &fakeLogins{login: "{}"}, err: exec.ErrNotFound, want: app.DaemonEngineLogin{Outcome: app.EngineLoginNoPkexec}},
		"dismissed":  {logins: &fakeLogins{login: "{}"}, err: exitCode(126), want: app.DaemonEngineLogin{Outcome: app.EngineLoginRefused}},
		"refused":    {logins: &fakeLogins{login: "{}"}, err: exitCode(127), want: app.DaemonEngineLogin{Outcome: app.EngineLoginRefused}},
		"failed": {
			logins: &fakeLogins{login: "{}"}, output: "Error: /tmp/x holds no login of the engine's: auth.json holds no id token\n", err: exitCode(1),
			want: app.DaemonEngineLogin{Outcome: app.EngineLoginFailed, Detail: "Error: /tmp/x holds no login of the engine's: auth.json holds no id token"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{output: []byte(c.output), err: c.err}
			assert.Equal(t, c.want, app.NewDaemonService(runner, c.logins, app.DaemonFolders{}).ImportEngineLogin(t.Context(), "opencode"))
		})
	}
}

func TestImportEngineLogin_AsksNothingForAnEngineWithNoImport(t *testing.T) {
	runner := &fakeRunner{}
	logins := &fakeLogins{login: "{}"}

	got := app.NewDaemonService(runner, logins, app.DaemonFolders{}).ImportEngineLogin(t.Context(), "antigravity")

	assert.Equal(t, app.EngineLoginFailed, got.Outcome)
	assert.Empty(t, runner.ran)
	assert.Empty(t, logins.read)
}

func TestHomeEngineLogins_ReadsCodexWhereItsCommandKeepsIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)

	_, err := app.HomeEngineLogins{}.Read(t.Context(), "codex")
	require.ErrorIs(t, err, app.ErrNoEngineLogin)

	require.NoError(t, os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"tokens":{}}`), 0o600))
	got, err := app.HomeEngineLogins{}.Read(t.Context(), "codex")
	require.NoError(t, err)
	assert.JSONEq(t, `{"tokens":{}}`, string(got))
}

func TestHomeEngineLogins_ReadsWhatOpencodeExports(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	_, err := app.HomeEngineLogins{}.Read(t.Context(), "opencode")
	require.ErrorIs(t, err, app.ErrNoEngineLogin, "no opencode installed")

	opencode := func(script string) {
		require.NoError(t, os.WriteFile(filepath.Join(bin, "opencode"), []byte("#!/bin/sh\n"+script), 0o755))
	}
	opencode(`[ "$1 $2" = "auth export" ] && echo '[]'`)
	_, err = app.HomeEngineLogins{}.Read(t.Context(), "opencode")
	require.ErrorIs(t, err, app.ErrNoEngineLogin, "an export with no credential")

	opencode(`echo 'database locked' >&2; exit 1`)
	_, err = app.HomeEngineLogins{}.Read(t.Context(), "opencode")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database locked")

	opencode(`[ "$1 $2" = "auth export" ] && echo '[{"integration":"openai"}]'`)
	got, err := app.HomeEngineLogins{}.Read(t.Context(), "opencode")
	require.NoError(t, err)
	assert.JSONEq(t, `[{"integration":"openai"}]`, string(got))
}
