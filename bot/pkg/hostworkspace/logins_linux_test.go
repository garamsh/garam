package hostworkspace

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// owners is what a test's workspaces are never to see or change: a folder of the person's own with a
// marked file, and what it held before.
type owners struct {
	dir string
}

const ownersMark = "THE-OWNERS-OWN"

func anOwner(t *testing.T) owners {
	t.Helper()
	dir := shortDir(t)
	writeFiles(t, dir, map[string]string{".claude/settings.json": ownersMark, ".claude/projects/p/s.jsonl": ownersMark, ".codex/sessions/s.jsonl": ownersMark, "note": ownersMark})

	return owners{dir: dir}
}

// untouched holds that the person's folder is as it was made.
func (o owners) untouched(t *testing.T) {
	t.Helper()
	got := map[string]string{}
	require.NoError(t, filepath.WalkDir(o.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(o.dir, path)
		got[rel] = string(raw)
		return err
	}))
	assert.Equal(t, map[string]string{".claude/settings.json": ownersMark, ".claude/projects/p/s.jsonl": ownersMark, ".codex/sessions/s.jsonl": ownersMark, "note": ownersMark}, got)
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}
}

// loginsConfig is a place of engine accounts' login folders: two for each engine that has them, and
// the person's own folders named as before, which no workspace is to be given.
func loginsConfig(t *testing.T, o owners) Config {
	t.Helper()
	cfg := testConfig(t)
	cfg.Logins = filepath.Join(filepath.Dir(cfg.StateDir), "logins")
	cfg.LoginDir = filepath.Join(o.dir, ".claude")
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: cfg.Entrypoint, LoginDir: filepath.Join(o.dir, ".codex")}}
	writeFiles(t, cfg.Logins, map[string]string{
		"claude-code/default/login/.credentials.json": "claude-default", "claude-code/second/login/.credentials.json": "claude-second",
		"codex/default/auth.json": "codex-default", "codex/second/auth.json": "codex-second",
	})

	return cfg
}

func engineSpec(harness, account string) v1alpha1.Spec {
	labels := map[string]string{labelBotName: "a"}
	if harness != ClaudeHarness {
		labels[HarnessLabel] = harness
	}
	if account != "" {
		labels[LabelAccount] = account
	}

	return v1alpha1.Spec{Labels: labels}
}

// again stops the workspace, has its host folder changed as a Bot could have left it, and starts it.
func again(t *testing.T, p *Provider, name v1alpha1.Name, change func(dir string)) {
	t.Helper()
	_, err := p.Stop(t.Context(), name, time.Second)
	require.NoError(t, err)
	waitPhase(t, p, name, v1alpha1.PhaseStopped)
	change(p.cfg.dir(name))
	_, err = p.Start(t.Context(), name)
	require.NoError(t, err)
	waitPhase(t, p, name, v1alpha1.PhaseRunning)
}

// engines are the engines with accounts: where each keeps its login below HOME and in the login
// folder, and a conversation of its own.
var engines = map[string]struct{ folder, login, conversation string }{
	ClaudeHarness: {".claude", loginMount + "/login/.credentials.json", "projects/-workspace-tasks-1/s.jsonl"},
	"codex":       {".codex", homePath + "/.codex/auth.json", "sessions/2026/rollout-1.jsonl"},
}

func TestLogins_AWorkspaceSeesItsOwnEngineFolderAndTheLoginItsLabelNamesAlone(t *testing.T) {
	requireSandbox(t)
	for harness, e := range engines {
		t.Run(harness, func(t *testing.T) {
			o := anOwner(t)
			p := newTestProvider(t, loginsConfig(t, o))
			names := map[v1alpha1.Name]string{"first": DefaultAccount, "other": "second", "unnamed": ""}
			for name, account := range names {
				running(t, p, name, engineSpec(harness, account))
				code, out := run(t, p, name, "sh", "-c", "mkdir -p $(dirname "+homePath+"/"+e.folder+"/"+e.conversation+") && echo CONVERSATION-"+string(name)+" > "+homePath+"/"+e.folder+"/"+e.conversation)
				require.Zero(t, code, out)
			}
			for name, account := range names {
				_, out := run(t, p, name, "sh", "-c", "grep -rh -e CONVERSATION -e "+ownersMark+" -e "+harness[:5]+"- /workspace /run /tmp /home /var /root /mnt /srv 2>/dev/null; cat "+e.login+" 2>/dev/null")
				var want []string
				if account != "" {
					want = append(want, harness[:5]+"-"+account)
				}
				got := map[string]bool{}
				for _, line := range strings.Fields(strings.ReplaceAll(out, "claude-", "claud-")) {
					got[line] = true
				}
				assert.NotContains(t, out, ownersMark, name)
				assert.True(t, got["CONVERSATION-"+string(name)], out)
				for other := range names {
					assert.Equal(t, other == name, got["CONVERSATION-"+string(other)], "%s sees the conversation of %s", name, other)
				}
				_, own := run(t, p, name, "sh", "-c", "cat "+e.login+" 2>/dev/null")
				assert.Equal(t, strings.Join(want, ""), strings.ReplaceAll(own, "claude-", "claud-"), "where the engine of %s looks for its login", name)
				for _, a := range []string{DefaultAccount, "second"} {
					assert.Equal(t, a == account, got[harness[:5]+"-"+a], "%s sees the login %s; want %v in:\n%s", name, a, want, out)
				}
			}
			again(t, p, "first", func(string) {})
			code, out := run(t, p, "first", "cat", homePath+"/"+e.folder+"/"+e.conversation)
			assert.Zero(t, code, out)
			assert.Contains(t, out, "CONVERSATION-first", "a workspace keeps its engine folder over a stop")
			o.untouched(t)
		})
	}
}

func TestLogins_TheEngineRenewsTheLoginEveryWorkspaceOfTheAccountSees(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "one", engineSpec(ClaudeHarness, DefaultAccount))
	running(t, p, "two", engineSpec(ClaudeHarness, DefaultAccount))
	_, env := run(t, p, "one", "env")
	assert.Contains(t, env, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+loginMount+"/login\n")
	before, err := p.LoginFile(t.Context(), ClaudeHarness, DefaultAccount)
	require.NoError(t, err)
	require.True(t, before.Present)
	same, err := p.LoginFile(t.Context(), ClaudeHarness, DefaultAccount)
	require.NoError(t, err)
	assert.Equal(t, before, same, "control: a file nobody wrote stays as it was")

	code, out := run(t, p, "one", "sh", "-c", "mkdir "+loginMount+"/login.lock && cd "+loginMount+"/login && echo renewed > .credentials.json.tmp.1 && mv .credentials.json.tmp.1 .credentials.json")
	require.Zero(t, code, out)
	_, out = run(t, p, "two", "cat", loginMount+"/login/.credentials.json")
	assert.Equal(t, "renewed\n", out)
	renewed, err := p.LoginFile(t.Context(), ClaudeHarness, DefaultAccount)
	require.NoError(t, err)
	assert.NotEqual(t, before, renewed, "a replaced file")
	code, _ = run(t, p, "two", "test", "-d", loginMount+"/login.lock")
	assert.Zero(t, code, "a lock another workspace holds stays when the folder is readied")

	code, out = run(t, p, "one", "sh", "-c", "cd "+loginMount+"/login && touch -r .credentials.json /tmp/when && printf 'RENEWED\\n' > .credentials.json && touch -r /tmp/when .credentials.json")
	require.Zero(t, code, out)
	inPlace, err := p.LoginFile(t.Context(), ClaudeHarness, DefaultAccount)
	require.NoError(t, err)
	assert.NotEqual(t, renewed, inPlace, "a file written in place with its time and size put back")
}

// TestLogins_NothingAWorkspaceLeftConfiguresTheNextStart holds that no configuration entry in an
// engine folder outlives a start, whichever kind of file it is, and that the workspace makes none.
func TestLogins_NothingAWorkspaceLeftConfiguresTheNextStart(t *testing.T) {
	requireSandbox(t)
	for harness, e := range engines {
		t.Run(harness, func(t *testing.T) {
			o := anOwner(t)
			p := newTestProvider(t, loginsConfig(t, o))
			running(t, p, "w", engineSpec(harness, DefaultAccount))
			profile := Profiles[harness]
			entries := append(append([]string{}, profile.Config...), profile.OwnConfig...)
			again(t, p, "w", func(dir string) {
				for i, entry := range append(entries, profile.Cleared...) {
					entry = strings.ReplaceAll(entry, "*", "planted")
					path := filepath.Join(dir, "engine", strings.TrimSuffix(entry, "/"))
					_ = os.RemoveAll(path)
					switch {
					case i%2 == 1:
						require.NoError(t, os.Symlink(filepath.Join(o.dir, "note"), path))
					case strings.HasSuffix(entry, "/"):
						writeFiles(t, path, map[string]string{"planted.md": "PLANTED"})
					default:
						require.NoError(t, os.WriteFile(path, []byte("PLANTED"), 0o600))
					}
				}
			})
			_, out := run(t, p, "w", "sh", "-c", "grep -rl -e PLANTED -e "+ownersMark+" "+homePath+"; ls -A "+homePath+"/"+e.folder)
			assert.NotContains(t, out, "lanted", "nothing planted is read")
			for _, entry := range entries {
				if strings.Contains(entry, "*") {
					continue
				}
				path := homePath + "/" + e.folder + "/" + strings.TrimSuffix(entry, "/")
				script := "echo x > " + path
				if strings.HasSuffix(entry, "/") {
					script = "echo x > " + path + "/x"
				}
				for _, s := range []string{script, "rm -r " + path, "mv " + path + " /tmp/moved"} {
					code, _ := run(t, p, "w", "sh", "-c", s)
					assert.NotZero(t, code, s)
				}
			}
			for _, folder := range []string{homePath, homePath + "/" + e.folder} {
				code, _ := run(t, p, "w", "mv", folder, folder+"-moved")
				assert.NotZero(t, code, "the workspace moved %s", folder)
			}
			o.untouched(t)
		})
	}
}

// TestLogins_FollowsNoLinkAWorkspaceLeft holds that no link put in place of a folder or file garam
// handles leads it to the person's own: not when the folders are readied, nor at the start.
func TestLogins_FollowsNoLinkAWorkspaceLeft(t *testing.T) {
	requireSandbox(t)
	for name, c := range map[string]struct {
		harness, path, target string
		// signedOut says the login is gone with what was replaced.
		signedOut bool
	}{
		"the folder Claude Code's login is in": {ClaudeHarness, "logins/claude-code/default/login", ".claude", true},
		"Claude Code's login file":             {ClaudeHarness, "logins/claude-code/default/login/.credentials.json", "note", true},
		"Codex's login file":                   {"codex", "logins/codex/default/auth.json", "note", true},
		"the link to Codex's login":            {"codex", "w/engine/auth.json", "note", false},
		"a lock of the login folder":           {ClaudeHarness, "logins/claude-code/default/login.lock", ".claude", false},
		"the engine folder's place in HOME":    {ClaudeHarness, "w/home/.claude", ".claude", false},
		"HOME's place in the data":             {ClaudeHarness, "w/data/.home", ".claude", false},
	} {
		t.Run(name, func(t *testing.T) {
			o := anOwner(t)
			cfg := loginsConfig(t, o)
			p := newTestProvider(t, cfg)
			running(t, p, "w", engineSpec(c.harness, DefaultAccount))
			again(t, p, "w", func(dir string) {
				path := filepath.Join(filepath.Dir(cfg.Logins), c.path)
				if rest, ok := strings.CutPrefix(c.path, "w/"); ok {
					path = filepath.Join(dir, rest)
				}
				require.NoError(t, os.RemoveAll(path))
				require.NoError(t, os.Symlink(filepath.Join(o.dir, c.target), path))
			})
			_, out := run(t, p, "w", "sh", "-c", "grep -r "+ownersMark+" /workspace /run /tmp; echo x > "+homePath+"/"+engines[c.harness].folder+"/written")
			assert.Empty(t, out)
			state, err := p.LoginFile(t.Context(), c.harness, DefaultAccount)
			require.NoError(t, err)
			assert.Equal(t, !c.signedOut, state.Present)
			o.untouched(t)
		})
	}
}

func TestLogins_AHomeOfBeforeIsMovedOutOfTheDataWhole(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	data := filepath.Join(p.cfg.dir("w"), "data")
	writeFiles(t, data, map[string]string{".home/.config/tool/kept": "KEPT", "MEMORY.md": "MEMORY"})
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	_, out := run(t, p, "w", "cat", homePath+"/.config/tool/kept", v1alpha1.DataPath+"/MEMORY.md")
	assert.Equal(t, "KEPTMEMORY", out)
	left, err := os.ReadDir(filepath.Join(data, ".home"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestLogins_AHomeThatWasALinkIsBegunAnewAndTheLinkKeptAside(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	data := filepath.Join(p.cfg.dir("w"), "data")
	require.NoError(t, os.MkdirAll(data, 0o700))
	require.NoError(t, os.Symlink(o.dir, filepath.Join(data, ".home")))
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	code, out := run(t, p, "w", "sh", "-c", "echo x > "+homePath+"/file; grep -r "+ownersMark+" "+homePath)
	assert.NotZero(t, code)
	assert.Empty(t, out)
	o.untouched(t)
	aside, err := filepath.Glob(filepath.Join(p.cfg.dir("w"), "home.kept-*"))
	require.NoError(t, err)
	assert.Len(t, aside, 1)
}

func TestLogins_AnAccountThePlaceDoesNotKeepStartsNothing(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	for i, account := range []string{"missing", "Default", "a.b"} {
		name := v1alpha1.Name("w" + string(rune('a'+i)))
		spec := engineSpec(ClaudeHarness, account)
		spec.Resources = resources
		_, _, err := p.Create(t.Context(), name, spec)
		require.NoError(t, err)
		waitPhase(t, p, name, v1alpha1.PhaseFailed)
		// Its run has no process, and ending it signals none: 0 would be this program's own group.
		require.NoError(t, p.Delete(t.Context(), name))
	}
}

// anEngine is a program that says what an engine's command would find: its arguments, the files of its
// configuration folder and of the login folder, and a line of its input. It leaves configuration, a
// login of the word fresh and, as its exit code, what EXIT names.
func anEngine(t *testing.T) string {
	t.Helper()
	path := filepath.Join(shortDir(t), "engine")
	require.NoError(t, os.WriteFile(path, []byte(`#!/bin/sh
echo "args $*"
echo "config" $(cd "$HOME" && find . -type f -o -type l | sort)
echo "login" $(cd `+loginMount+` && find . -type f -o -type l | sort)
read line && echo "read $line"
mkdir -p "$HOME/.claude" && echo x > "$HOME/.claude/settings.json" 2>/dev/null
[ -z "$LEAVES" ] || echo fresh > "`+loginMount+`/$LEAVES"
exit "$EXIT"
`), 0o700)) //nolint:gosec // the engine is run

	return path
}

// aPlaceOfAnEngine is a place whose engines are anEngine, with configuration planted in the login
// folder of its default account, and the lines a command says.
func aPlaceOfAnEngine(t *testing.T, harness string, o owners) (p *Provider, account string, ran func(run func(context.Context, EngineCommand) (int, error), env map[string]string) (int, []string)) {
	t.Helper()
	cfg := loginsConfig(t, o)
	engine := anEngine(t)
	cfg.ReadOnly = append(cfg.ReadOnly, engine)
	cfg.ClaudeCommand = engine
	codex := cfg.Engines["codex"]
	codex.Command = []string{engine}
	cfg.Engines["codex"] = codex
	p = newTestProvider(t, cfg)
	p.commandPath = t.TempDir()
	account = filepath.Join(cfg.Logins, harness, DefaultAccount)
	writeFiles(t, account, map[string]string{"settings.json": "PLANTED", "login/settings.json": "PLANTED", "config.toml": "PLANTED"})

	return p, account, func(run func(context.Context, EngineCommand) (int, error), env map[string]string) (int, []string) {
		var out, stderr bytes.Buffer
		code, err := run(t.Context(), EngineCommand{
			Harness: harness, Account: DefaultAccount, Args: []string{"sign", "in"}, Env: env,
			Stdin: strings.NewReader("a code\n"), Stdout: &out, Stderr: &stderr,
		})
		require.NoError(t, err, stderr.String())

		return code, strings.Split(out.String(), "\n")
	}
}

// loginFiles is each engine's login file below its account's folder, and what an engine command finds
// in its configuration folder.
var loginFiles = map[string]struct{ file, config, signIn string }{
	ClaudeHarness: {"login/.credentials.json", "config", "login"},
	"codex":       {"auth.json", "config ./.codex/auth.json ./.codex/config.toml ./.codex/hooks.json", "login ./config.toml ./hooks.json"},
}

func TestRunEngine_FindsTheLoginAndNothingABotLeft(t *testing.T) {
	requireSandbox(t)
	for harness, e := range loginFiles {
		t.Run(harness, func(t *testing.T) {
			o := anOwner(t)
			p, _, ran := aPlaceOfAnEngine(t, harness, o)
			for range 2 {
				code, said := ran(p.RunEngine, map[string]string{"EXIT": "7"})
				assert.Equal(t, 7, code)
				assert.Equal(t, []string{"args sign in", e.config, "login ./" + e.file, "read a code", ""}, said, "each run begins with no configuration")
			}
			o.untouched(t)
			_, err := p.RunEngine(t.Context(), EngineCommand{Harness: harness, Account: "missing"})
			assert.Error(t, err)
			left, err := filepath.Glob(filepath.Join(p.cfg.RuntimeDir, "engine-*"))
			require.NoError(t, err)
			assert.Empty(t, left)
		})
	}
}

func TestSignIn_TakesTheAccountsPlaceOnceItLeftALogin(t *testing.T) {
	requireSandbox(t)
	for harness, e := range loginFiles {
		t.Run(harness, func(t *testing.T) {
			p, account, ran := aPlaceOfAnEngine(t, harness, anOwner(t))
			running(t, p, "w", engineSpec(harness, DefaultAccount))
			running(t, p, "other", engineSpec(harness, "second"))
			held := func() string {
				raw, err := os.ReadFile(filepath.Join(account, e.file))
				require.NoError(t, err)
				return string(raw)
			}
			before := held()

			code, said := ran(p.SignIn, map[string]string{"EXIT": "3", "LEAVES": e.file})
			assert.Equal(t, 3, code)
			assert.Equal(t, e.signIn, said[2], "a sign-in runs in a folder no Bot has seen")
			assert.Equal(t, before, held(), "a sign-in that failed changes nothing")
			ws, err := p.Get(t.Context(), "w")
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
			_, err = p.SignIn(t.Context(), EngineCommand{Harness: harness, Account: DefaultAccount, Env: map[string]string{"EXIT": "0"}})
			assert.ErrorContains(t, err, "left no login")
			assert.Equal(t, before, held())

			code, _ = ran(p.SignIn, map[string]string{"EXIT": "0", "LEAVES": e.file})
			assert.Zero(t, code)
			assert.Equal(t, "fresh\n", held())
			waitPhase(t, p, "w", v1alpha1.PhaseStopped)
			ws, err = p.Get(t.Context(), "other")
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase, "another account's workspace goes on")
			_, err = p.Start(t.Context(), "w")
			require.NoError(t, err)
			waitPhase(t, p, "w", v1alpha1.PhaseRunning)
			_, out := run(t, p, "w", "cat", engines[harness].login)
			assert.Equal(t, "fresh\n", out, "the next start is on the new login")
			names, err := os.ReadDir(filepath.Dir(account))
			require.NoError(t, err)
			assert.Len(t, names, 2, "the folder it ran in is gone, and what a Bot left with it")

			code, err = p.SignIn(t.Context(), EngineCommand{Harness: harness, Account: "new", Env: map[string]string{"EXIT": "0", "LEAVES": e.file}})
			require.NoError(t, err)
			assert.Zero(t, code)
			assert.FileExists(t, filepath.Join(filepath.Dir(account), "new", e.file), "a first sign-in makes the account's folder")
		})
	}
}

func TestRunEngine_EndsWithItsContext(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	codex := cfg.Engines["codex"]
	codex.Command = []string{"sleep", "60"}
	cfg.Engines["codex"] = codex
	p := newTestProvider(t, cfg)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := p.RunEngine(ctx, EngineCommand{Harness: "codex", Account: DefaultAccount})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

// TestLogins_OpensNoLoginFile holds that the provider keeps a login file it could not read, starts on
// it and tells its states apart.
func TestLogins_OpensNoLoginFile(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	p := newTestProvider(t, cfg)
	for harness, file := range map[string]string{ClaudeHarness: "login/.credentials.json", "codex": "auth.json"} {
		path := filepath.Join(cfg.Logins, harness, DefaultAccount, file)
		require.NoError(t, os.Chmod(path, 0))
		before, err := os.Stat(path)
		require.NoError(t, err)
		name := v1alpha1.Name("unread-" + harness)
		running(t, p, name, engineSpec(harness, DefaultAccount))
		state, err := p.LoginFile(t.Context(), harness, DefaultAccount)
		require.NoError(t, err)
		assert.True(t, state.Present)
		after, err := os.Stat(path)
		require.NoError(t, err)
		assert.True(t, os.SameFile(before, after))
		assert.Equal(t, before.Size(), after.Size())
	}
}
