package hostworkspace

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/engineprograms"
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
	labels := map[string]string{LabelBotName: "a"}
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

// TestSandbox_WithoutLoginFoldersShowsNothingOfThePersonsEngines holds that a place without login
// folders gives a workspace none of the folders an earlier daemon ran its Bots on, though it names them
// and the workspace's spec of then names an account.
func TestSandbox_WithoutLoginFoldersShowsNothingOfThePersonsEngines(t *testing.T) {
	requireSandbox(t)
	// The host's own system paths are bound as they are, and may hold gigabytes: the owner's folders are
	// not below them. Every other entry of the sandbox's root is read.
	passed := strings.Join(append([]string{"/proc", "/sys"}, systemPaths...), " ")
	for _, harness := range []string{ClaudeHarness, "codex", "opencode"} {
		t.Run(harness, func(t *testing.T) {
			o := anOwner(t)
			opencode := filepath.Join(o.dir, ".local", "share", "opencode")
			accounts := filepath.Join(shortDir(t), "claude-accounts")
			writeFiles(t, accounts, map[string]string{"second/.credentials.json": ownersMark})
			cfg := loginsConfig(t, o)
			cfg.Logins, cfg.ClaudeAccounts = "", accounts
			cfg.Engines["opencode"] = Engine{Entrypoint: cfg.Entrypoint}
			p := newTestProvider(t, cfg)
			writeFiles(t, opencode, map[string]string{"auth.json": ownersMark, "opencode.db": ownersMark})
			for name, account := range map[v1alpha1.Name]string{"unnamed": "", "default": DefaultAccount, "second": "second"} {
				running(t, p, name, engineSpec(harness, account))
				code, out := run(t, p, name, "sh", "-c", "echo SEEN > /workspace/control; for entry in /* /.[!.]*; do case \" $1 \" in *\" $entry \"*) ;; *) grep -rhs -e "+ownersMark+" -e SEEN \"$entry\" ;; esac; done; ls "+o.dir+" "+accounts+"; true", "sh", passed)
				require.Zero(t, code, out)
				assert.Contains(t, out, "SEEN", "control: the workspace is read")
				assert.NotContains(t, out, ownersMark, name)
				assert.NotContains(t, out, "second", "the accounts' folder is not there")
				code, _ = run(t, p, name, "sh", "-c", "test -e "+o.dir+" || test -e "+accounts+" || test -e "+homePath+"/"+Profiles[harness].Login)
				assert.NotZero(t, code, "no folder of the person's engine is there")
			}
		})
	}
}

// TestLogins_OpencodeIsGivenNothingOfThePersons holds bot ADR 0138: no mount of a workspace shows the
// person's opencode folder, and no link a Bot leaves where garam lays a folder out leads there.
func TestLogins_OpencodeIsGivenNothingOfThePersons(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	login := Profiles["opencode"].Login
	persons := filepath.Join(o.dir, login)
	files := map[string]string{"opencode.db": ownersMark, "opencode.db-wal": ownersMark, "snapshot/p/config": ownersMark}
	writeFiles(t, persons, files)
	cfg := loginsConfig(t, o)
	cfg.Engines["opencode"] = Engine{Entrypoint: cfg.Entrypoint}
	p := newTestProvider(t, cfg)
	running(t, p, "w", engineSpec("opencode", ""))
	own := homePath + "/" + login
	look := func() string {
		_, out := run(t, p, "w", "sh", "-c", "cat /proc/self/mountinfo; grep -rs "+ownersMark+" /workspace /run /tmp /home; ls "+persons+" 2>&1; echo made > "+own+"/opencode.db && cat "+own+"/opencode.db")
		return out
	}
	for name, link := range map[string]struct{ at, to string }{
		"nothing":                          {},
		"the engine folder's place":        {"home/" + login, login},
		"the folder above it":              {"home/.local/share", ".local/share"},
		"the folder above that":            {"home/.local", ".local"},
		"a folder in the engine's":         {"engine/snapshot", login + "/snapshot"},
		"the database in the engine's":     {"engine/opencode.db", login + "/opencode.db"},
		"HOME's place in the data":         {"data/.home", ""},
		"the engine folder as HOME has it": {"data/.home/" + login, login},
	} {
		t.Run(name, func(t *testing.T) {
			again(t, p, "w", func(dir string) {
				if link.at == "" {
					return
				}
				at := filepath.Join(dir, link.at)
				require.NoError(t, os.RemoveAll(at))
				require.NoError(t, os.MkdirAll(filepath.Dir(at), 0o700))
				require.NoError(t, os.Symlink(filepath.Join(o.dir, link.to), at))
			})
			out := look()
			assert.Contains(t, out, " "+own+" ", "control: the mounts are read, and the workspace has a folder of its own")
			assert.NotContains(t, out, ownersMark)
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, " - ") {
					assert.NotContains(t, line, o.dir)
				}
			}
			for file, want := range files {
				raw, err := os.ReadFile(filepath.Join(persons, file))
				require.NoError(t, err)
				assert.Equal(t, want, string(raw), file)
			}
			require.NoError(t, os.RemoveAll(filepath.Join(p.cfg.dir("w"), "engine", "opencode.db")))
		})
	}

	_, _, err := p.Create(t.Context(), "named", v1alpha1.Spec{Resources: resources, Labels: engineSpec("opencode", DefaultAccount).Labels})
	if err == nil {
		waitPhase(t, p, "named", v1alpha1.PhaseFailed)
	}
}

func TestNew_RefusesAFolderOfThePersonsForAnEngineOfAKeyAlone(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	for harness, refused := range map[string]bool{"codex": false, "opencode": true} {
		cfg.Engines = map[string]Engine{harness: {Entrypoint: cfg.Entrypoint, LoginDir: filepath.Join(shortDir(t), "folder")}}
		p, err := New(cfg)
		assert.Equal(t, refused, err != nil, harness)
		if err == nil {
			_ = p.Close()
		}
	}
}

func TestSandbox_ReachesOpencodesHostsForAModelOfItsOwnAlone(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	cfg.Engines["opencode"] = Engine{Entrypoint: cfg.Entrypoint}
	p := newTestProvider(t, cfg)
	for _, own := range []bool{true, false} {
		spec := engineSpec("opencode", "")
		if own {
			spec.Labels[LabelEngineHosts] = "true"
		}
		assert.Equal(t, own, p.sendsOut(spec))
		s := p.sandbox("w", spec, p.layout("w", own), p.release())
		require.NoError(t, s.err)
		if own {
			assert.Equal(t, Profiles["opencode"].Hosts, s.loginHosts)
		} else {
			assert.Empty(t, s.loginHosts)
		}
	}
}

// A Bot on a model key, a cloud's among them, has no login: none of the hosts a login is for is open to it, and its
// shell finds no login of the person's.
func TestSandbox_ABotOnAKeyReachesNoneOfItsEnginesHostsAndSeesNoLogin(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	for account, open := range map[string]bool{DefaultAccount: true, "": false} {
		spec := engineSpec(ClaudeHarness, account)
		s := p.sandbox("w", spec, p.layout("w", open), p.release())
		require.NoError(t, s.err)
		assert.Equal(t, open, slices.Contains(s.loginHosts, "api.anthropic.com"), "on the account %q", account)
		if !open {
			assert.Empty(t, s.loginHosts)
		}
	}
	running(t, p, "key", engineSpec(ClaudeHarness, ""))
	running(t, p, "login", engineSpec(ClaudeHarness, DefaultAccount))
	find := []string{"sh", "-c", "find / \\( -path /proc -o -path /sys -o -path /dev -o -path /usr -o -path /opt \\) -prune -o -name .credentials.json -print 2>/dev/null"}
	_, out := run(t, p, "key", find...)
	assert.Empty(t, out)
	_, out = run(t, p, "login", find...)
	assert.NotEmpty(t, out, "control: a Bot on the login has it")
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

// TestLogins_NoLinkInTheSharedFolderIsFollowedWhileWorkspacesRun has one workspace put links in the
// login folder that lead to another's own files, by the paths they have there.
func TestLogins_NoLinkInTheSharedFolderIsFollowedWhileWorkspacesRun(t *testing.T) {
	requireSandbox(t)
	for _, harness := range []string{ClaudeHarness, "codex"} {
		t.Run(harness, func(t *testing.T) {
			p := newTestProvider(t, loginsConfig(t, anOwner(t)))
			running(t, p, "one", engineSpec(harness, DefaultAccount))
			running(t, p, "other", engineSpec(harness, DefaultAccount))
			code, out := run(t, p, "other", "sh", "-c", "echo mine > /workspace/note")
			require.Zero(t, code, out)
			login := filepath.Join(loginMount, Profiles[harness].Account.Folder, Profiles[harness].Account.File)
			code, out = run(t, p, "one", "sh", "-c", "ln -sf /workspace/note "+login+" && ln -s /workspace "+loginMount+"/folder")
			require.Zero(t, code, out)
			for _, path := range []string{engines[harness].login, loginMount + "/folder/note"} {
				code, out = run(t, p, "other", "sh", "-c", "cat "+path)
				assert.NotZero(t, code, out)
				code, out = run(t, p, "other", "sh", "-c", "echo another > "+path)
				assert.NotZero(t, code, out)
			}
			_, out = run(t, p, "other", "cat", "/workspace/note")
			assert.Equal(t, "mine\n", out)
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

			code, said := ran(signInOf(p), map[string]string{"EXIT": "3", "LEAVES": e.file})
			assert.Equal(t, 3, code)
			assert.Equal(t, e.signIn, said[2], "a sign-in runs in a folder no Bot has seen")
			assert.Equal(t, before, held(), "a sign-in that failed changes nothing")
			ws, err := p.Get(t.Context(), "w")
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
			_, err = p.SignIn(t.Context(), EngineCommand{Harness: harness, Account: DefaultAccount, Env: map[string]string{"EXIT": "0"}})
			assert.ErrorContains(t, err, "left no login")
			assert.Equal(t, before, held())

			code, _ = ran(signInOf(p), map[string]string{"EXIT": "0", "LEAVES": e.file})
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
			names, err := foldersOf(filepath.Dir(account))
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

// A question of the login before, which a sign-in ends while it holds the account.
func TestRunEngine_StartsNothingOnceItsContextEndedWhileASignInHeldTheAccount(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	codex := cfg.Engines["codex"]
	codex.Command = []string{"sh"}
	cfg.Engines["codex"] = codex
	p := newTestProvider(t, cfg)
	for _, ended := range []bool{false, true} {
		account := p.accounts.of("codex/" + DefaultAccount)
		account.Lock()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var said bytes.Buffer
		asked := make(chan error, 1)
		go func() {
			_, err := p.RunEngine(ctx, EngineCommand{Harness: "codex", Account: DefaultAccount, Args: []string{"-c", "echo ran"}, Stdout: &said})
			asked <- err
		}()
		// Where it is not at the lock yet, it meets the context's end the same.
		time.Sleep(50 * time.Millisecond)
		if ended {
			cancel()
		}
		account.Unlock()
		err := <-asked
		if ended {
			require.ErrorIs(t, err, context.Canceled)
			assert.Empty(t, said.String())
		} else {
			require.NoError(t, err)
			require.Equal(t, "ran\n", said.String(), "control")
		}
	}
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

// shut is a folder that holds a file and whose owner may not write in it, below a folder it may not
// open, as a Bot can leave with chmod.
func shut(t *testing.T, path string) {
	t.Helper()
	writeFiles(t, filepath.Join(path, "in"), map[string]string{"f": "x"})
	require.NoError(t, os.Chmod(filepath.Join(path, "in"), 0o500)) //nolint:gosec // the mode is what is tested
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() {
		_ = os.Chmod(path, 0o700)                      //nolint:gosec // the test's own
		_ = os.Chmod(filepath.Join(path, "in"), 0o700) //nolint:gosec // the test's own
	})
}

func TestLogins_AFolderABotShutStopsNoStartAndNoSignIn(t *testing.T) {
	requireSandbox(t)
	for harness, e := range loginFiles {
		t.Run(harness, func(t *testing.T) {
			p, account, ran := aPlaceOfAnEngine(t, harness, anOwner(t))
			running(t, p, "w", engineSpec(harness, DefaultAccount))
			again(t, p, "w", func(dir string) {
				shut(t, filepath.Join(account, "x"))
				shut(t, filepath.Join(dir, "engine", "rules"))
				if filepath.Dir(e.file) != "." {
					shut(t, filepath.Join(account, filepath.Dir(e.file), "y"))
					require.NoError(t, os.Chmod(filepath.Join(account, filepath.Dir(e.file)), 0))
				}
				require.NoError(t, os.Chmod(filepath.Join(dir, "engine"), 0))
				require.NoError(t, os.Chmod(filepath.Join(dir, "home"), 0))
				require.NoError(t, os.Chmod(account, 0))
			})
			assert.NoDirExists(t, filepath.Join(account, "x"))
			assert.FileExists(t, filepath.Join(account, e.file), "the login stays")

			// A sign-in replaces a folder a Bot shut while it ran, twice, and leaves no old login.
			for range 2 {
				shut(t, filepath.Join(account, "z"))
				code, _ := ran(signInOf(p), map[string]string{"EXIT": "0", "LEAVES": e.file})
				assert.Zero(t, code)
				names, err := foldersOf(filepath.Dir(account))
				require.NoError(t, err)
				assert.Len(t, names, 2, "%v", names)
			}
			// What a sign-in that was killed left is removed by the next.
			shut(t, account+signInSuffix+"1")
			_, _ = ran(signInOf(p), map[string]string{"EXIT": "3"})
			assert.NoDirExists(t, account+signInSuffix+"1")
		})
	}
}

// TestLogins_LeavesTheDateOfALockAnEngineHolds has a lock dated as Claude Code dates one it holds, up to
// a second ahead: dated back, it is taken over while its holder renews the login.
func TestLogins_LeavesTheDateOfALockAnEngineHolds(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	lock := filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount, "login.lock")
	require.NoError(t, os.MkdirAll(lock, 0o700))
	for ahead, kept := range map[time.Duration]bool{2 * time.Second: true, time.Minute: false} {
		dated := time.Now().Add(ahead)
		require.NoError(t, os.Chtimes(lock, dated, dated))
		_, err := p.LoginFile(t.Context(), ClaudeHarness, DefaultAccount)
		require.NoError(t, err)
		info, err := os.Stat(lock)
		require.NoError(t, err)
		assert.Equal(t, kept, info.ModTime().Equal(dated), "%v ahead", ahead)
	}
}

// TestLogins_KeepsAHeldLockAndNothingInIt holds that a start frees no lock another workspace holds
// while it renews the login, and that no name kept for the engine carries a Bot's own data.
func TestLogins_KeepsAHeldLockAndNothingInIt(t *testing.T) {
	requireSandbox(t)
	o := anOwner(t)
	p := newTestProvider(t, loginsConfig(t, o))
	claude, codex := filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount), filepath.Join(p.cfg.Logins, "codex", DefaultAccount)
	locks := []string{"login.lock", "login/.oauth_refresh.lock", "login/.storage-write.lock"}
	for _, lock := range locks {
		writeFiles(t, filepath.Join(claude, lock), map[string]string{"data": "x"})
	}
	writeFiles(t, claude, map[string]string{"login/.credentials.json.tmp.0123abcd": "a renewal", "login/.credentials.json.tmp.notes": "to another", "login/.credentials.json.tmp.0123abce": strings.Repeat("x", 65<<10), "login/.oauth_refresh.lock.owner.tmp.0123abcd/data": "x"})
	ahead := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	writeFiles(t, claude, map[string]string{"login/.storage-write.lock/data": "x"})
	require.NoError(t, os.Remove(filepath.Join(claude, "login.lock", "data")))
	require.NoError(t, os.Chtimes(filepath.Join(claude, "login.lock"), ahead, ahead))
	require.NoError(t, os.Symlink(o.dir, filepath.Join(claude, "login/.credentials.json.tmp.0123abcf")))
	writeFiles(t, codex, map[string]string{".auth-ao1sD1": "a renewal", ".auth-ao1sD2/data": "x", ".auth-long-note": "x", "auth.lock": "to another"})
	require.NoError(t, os.Link(filepath.Join(codex, "auth.json"), filepath.Join(codex, "auth.json.lock")))
	for _, harness := range []string{ClaudeHarness, "codex"} {
		_, err := p.LoginFile(t.Context(), harness, DefaultAccount)
		require.NoError(t, err)
	}
	for _, lock := range locks {
		names, err := os.ReadDir(filepath.Join(claude, lock))
		require.NoError(t, err, lock)
		assert.Empty(t, names, lock)
	}
	for dir, want := range map[string][]string{
		filepath.Join(claude, "login"): {".credentials.json", ".credentials.json.tmp.0123abcd", ".oauth_refresh.lock", ".storage-write.lock"},
		codex:                          {".auth-ao1sD1", "auth.json", "auth.lock"},
	} {
		names, err := os.ReadDir(dir)
		require.NoError(t, err)
		var got []string
		for _, n := range names {
			got = append(got, n.Name())
		}
		assert.Equal(t, want, got)
	}
	info, err := os.Stat(filepath.Join(claude, "login.lock"))
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(-time.Hour), info.ModTime(), time.Minute, "a lock dated ahead would never be taken for one left behind")
	lock, err := os.ReadFile(filepath.Join(codex, "auth.lock"))
	require.NoError(t, err)
	assert.Empty(t, lock)
	login, err := os.ReadFile(filepath.Join(codex, "auth.json"))
	require.NoError(t, err)
	assert.NotEmpty(t, login, "a lock that is the login file by another name is removed and not emptied")
	o.untouched(t)
}

// signInOf is SignIn of a place with one provider.
func signInOf(p *Provider) func(context.Context, EngineCommand) (int, error) {
	return func(ctx context.Context, c EngineCommand) (int, error) { return p.SignIn(ctx, c) }
}

// TestSignIn_StopsTheAccountsWorkspacesOfEveryProviderOfThePlace holds that the login of a sign-in that
// ended well is kept though a workspace of the provider beside it, the one with no network, runs.
func TestSignIn_StopsTheAccountsWorkspacesOfEveryProviderOfThePlace(t *testing.T) {
	requireSandbox(t)
	p, account, _ := aPlaceOfAnEngine(t, ClaudeHarness, anOwner(t))
	cfg := testConfig(t)
	cfg.Logins = p.cfg.Logins
	var told []string
	tell := func(bot string) { told = append(told, bot) }
	p.cfg.LoginStops, cfg.LoginStops = tell, tell
	other := newTestProvider(t, cfg)
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	running(t, other, "beside", engineSpec(ClaudeHarness, DefaultAccount))
	running(t, other, "second", engineSpec(ClaudeHarness, "second"))
	signIn := func(leaves string, exit string) error {
		_, err := p.SignIn(t.Context(), EngineCommand{Harness: ClaudeHarness, Account: DefaultAccount, Env: map[string]string{"EXIT": exit, "LEAVES": leaves}}, other)
		return err
	}
	require.NoError(t, signIn("", "1"))
	waitPhase(t, other, "beside", v1alpha1.PhaseRunning)
	assert.Empty(t, told)
	before, err := os.ReadFile(filepath.Join(account, "login/.credentials.json"))
	require.NoError(t, err)

	require.NoError(t, signIn("login/.credentials.json", "0"))
	waitPhase(t, p, "w", v1alpha1.PhaseStopped)
	waitPhase(t, other, "beside", v1alpha1.PhaseStopped)
	waitPhase(t, other, "second", v1alpha1.PhaseRunning)
	assert.Equal(t, []string{"a", "a"}, told, "each workspace the sign-in stops, and no other")
	after, err := os.ReadFile(filepath.Join(account, "login/.credentials.json"))
	require.NoError(t, err)
	assert.NotEqual(t, string(before), string(after))
}

func TestSignIn_ChangesNoLoginWhileAWorkspaceOfTheAccountGoesOn(t *testing.T) {
	requireSandbox(t)
	p, account, _ := aPlaceOfAnEngine(t, ClaudeHarness, anOwner(t))
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	// A run that is being ended and does not end.
	stuck := &process{done: make(chan struct{})}
	stuck.ending.Store(true)
	p.mu.Lock()
	real := p.live["w"]
	p.live["w"] = stuck
	p.mu.Unlock()
	defer real.kill()
	defer close(stuck.done)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		// The caller gives up once the workspace was asked to stop.
		for ctx.Err() == nil {
			p.mu.Lock()
			rec, err := p.cfg.load("w")
			p.mu.Unlock()
			if err == nil && !rec.Running {
				cancel()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	_, err := p.SignIn(ctx, EngineCommand{Harness: ClaudeHarness, Account: DefaultAccount, Env: map[string]string{"EXIT": "0", "LEAVES": "login/.credentials.json"}})
	assert.ErrorContains(t, err, "did not end")
	raw, err := os.ReadFile(filepath.Join(account, "login/.credentials.json"))
	require.NoError(t, err)
	assert.Equal(t, "claude-default", string(raw))
	names, err := foldersOf(filepath.Dir(account))
	require.NoError(t, err)
	assert.Len(t, names, 2, "the new login is not left beside it")
}

// TestSignIn_OneThatWasEndedWhileItWaitedForTheAccountChangesNothing holds it at the account's lock, as an
// engine that is asked whose the login is does.
func TestSignIn_OneThatWasEndedWhileItWaitedForTheAccountChangesNothing(t *testing.T) {
	requireSandbox(t)
	p, account, _ := aPlaceOfAnEngine(t, ClaudeHarness, anOwner(t))
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	signIn := func(ctx context.Context, placed func(func() error) error) error {
		_, err := p.SignIn(ctx, EngineCommand{Harness: ClaudeHarness, Account: DefaultAccount, Env: map[string]string{"EXIT": "0", "LEAVES": "login/.credentials.json"}, Place: placed})
		return err
	}
	login := func() string {
		raw, err := os.ReadFile(filepath.Join(account, "login/.credentials.json"))
		require.NoError(t, err)
		return string(raw)
	}
	lock := p.accounts.of(ClaudeHarness + "/" + DefaultAccount)
	lock.RLock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- signIn(ctx, nil) }()
	require.Eventually(t, func() bool {
		if lock.TryRLock() {
			lock.RUnlock()
			return false
		}
		return true
	}, 20*time.Second, 5*time.Millisecond, "the engine ended well and the sign-in waits for the account")
	cancel()
	lock.RUnlock()
	require.ErrorIs(t, <-ended, context.Canceled)
	assert.Equal(t, "claude-default", login())
	waitPhase(t, p, "w", v1alpha1.PhaseRunning)

	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	require.ErrorIs(t, signIn(ctx, func(put func() error) error { cancel(); return put() }), context.Canceled, "nor at the last moment")
	assert.Equal(t, "claude-default", login())
	require.NoError(t, signIn(t.Context(), nil))
	assert.NotEqual(t, "claude-default", login())
}

// TestLogins_AStartThatTakesLongHoldsUpNoOtherWorkspace holds a start at the readying of its folders,
// as one Bot's many files do, and moves one such workspace to another account and stops another
// meanwhile.
func TestLogins_AStartThatTakesLongHoldsUpNoOtherWorkspace(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	bwrap, err := exec.LookPath("bwrap")
	require.NoError(t, err)
	hold := filepath.Join(shortDir(t), "hold")
	slow := filepath.Join(shortDir(t), "bwrap")
	script := "#!/bin/sh\ncase \"$*\" in *'--hostname folders '*/slow*) while [ -e " + hold + " ]; do sleep 0.02; done;; esac\nexec " + bwrap + " \"$@\"\n"
	require.NoError(t, os.WriteFile(slow, []byte(script), 0o700)) //nolint:gosec // it is run
	cfg.Bwrap = slow
	p := newTestProvider(t, cfg)
	require.NoError(t, os.WriteFile(hold, nil, 0o600))
	spec := engineSpec(ClaudeHarness, DefaultAccount)
	spec.Resources = resources
	stopped := engineSpec("codex", DefaultAccount)
	stopped.Resources = resources
	made := make(chan error, 2)
	for name, spec := range map[v1alpha1.Name]v1alpha1.Spec{"slow": spec, "slow-stopped": stopped} {
		go func() {
			_, _, err := p.Create(t.Context(), name, spec)
			made <- err
		}()
		require.Eventually(t, func() bool {
			ws, err := p.Get(t.Context(), name)
			return err == nil && ws.Status.Phase == v1alpha1.PhasePending
		}, 5*time.Second, 10*time.Millisecond)
	}
	running(t, p, "b", engineSpec(ClaudeHarness, DefaultAccount))
	running(t, p, "c", engineSpec("codex", DefaultAccount))
	moved, err := p.SwitchAccount(t.Context(), "a", "second")
	require.NoError(t, err)
	assert.Equal(t, 2, moved)
	_, err = p.Stop(t.Context(), "slow-stopped", 0)
	require.NoError(t, err)
	select {
	case err := <-made:
		t.Fatalf("the slow start did not wait: %v", err)
	default:
	}
	require.NoError(t, os.Remove(hold))
	for range 2 {
		require.NoError(t, <-made)
	}
	waitPhase(t, p, "slow", v1alpha1.PhaseStopped)
	waitPhase(t, p, "slow-stopped", v1alpha1.PhaseStopped)
	_, err = p.Start(t.Context(), "slow")
	require.NoError(t, err)
	waitPhase(t, p, "slow", v1alpha1.PhaseRunning)
	_, out := run(t, p, "slow", "cat", engines[ClaudeHarness].login)
	assert.Equal(t, "claude-second", out)
}

func TestNew_RefusesALoginsFolderThatHoldsOrLiesInAnother(t *testing.T) {
	requireSandbox(t)
	base := loginsConfig(t, anOwner(t))
	base.ClaudeAccounts = filepath.Join(filepath.Dir(base.StateDir), "claude-accounts")
	link := filepath.Join(shortDir(t), "link")
	require.NoError(t, os.MkdirAll(base.ClaudeAccounts, 0o700))
	require.NoError(t, os.Symlink(base.ClaudeAccounts, link))
	for _, logins := range []string{
		base.StateDir, filepath.Join(base.StateDir, "logins"), filepath.Dir(base.StateDir), base.RuntimeDir,
		base.LoginDir, filepath.Join(base.LoginDir, "logins"), base.ClaudeAccounts, link, base.Engines["codex"].LoginDir,
	} {
		cfg := base
		cfg.Logins = logins
		p, err := New(cfg)
		if !assert.ErrorContains(t, err, "the logins folder", logins) {
			_ = p.Close()
		}
	}
	p, err := New(base)
	require.NoError(t, err)
	require.NoError(t, p.Close())
}

func TestLogins_NothingButTheLoginStaysOnceNoWorkspaceOfTheAccountRuns(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	p := newTestProvider(t, cfg)
	cfg.Place = "other"
	other := newTestProvider(t, cfg)
	codex := filepath.Join(p.cfg.Logins, "codex", DefaultAccount)
	plant := func() { writeFiles(t, codex, map[string]string{".auth-ao1sD1": "to another", "auth.lock": ""}) }
	names := func() []string {
		all, err := os.ReadDir(codex)
		require.NoError(t, err)
		var got []string
		for _, n := range all {
			got = append(got, n.Name())
		}
		return got
	}
	plant()
	running(t, p, "a", engineSpec("codex", DefaultAccount))
	assert.Equal(t, []string{"auth.json"}, names())

	plant()
	running(t, other, "b", engineSpec("codex", DefaultAccount))
	assert.Equal(t, []string{".auth-ao1sD1", "auth.json", "auth.lock"}, names(), "a runs, at the place's other provider")

	for name, provider := range map[v1alpha1.Name]*Provider{"a": p, "b": other} {
		_, err := provider.Stop(t.Context(), name, 0)
		require.NoError(t, err)
		waitPhase(t, provider, name, v1alpha1.PhaseStopped)
	}
	_, err := p.Start(t.Context(), "a")
	require.NoError(t, err)
	waitPhase(t, p, "a", v1alpha1.PhaseRunning)
	assert.Equal(t, []string{"auth.json"}, names())
}

func TestClose_AStartThatMakesItsFoldersReadyStartsNothingAfterIt(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	bwrap, err := exec.LookPath("bwrap")
	require.NoError(t, err)
	hold, slow := filepath.Join(shortDir(t), "hold"), filepath.Join(shortDir(t), "bwrap")
	script := "#!/bin/sh\ncase \"$*\" in *'--hostname folders '*/slow*) while [ -e " + hold + " ]; do sleep 0.02; done;; esac\nexec " + bwrap + " \"$@\"\n"
	require.NoError(t, os.WriteFile(slow, []byte(script), 0o700)) //nolint:gosec // it is run
	cfg.Bwrap = slow
	p := newTestProvider(t, cfg)
	require.NoError(t, os.WriteFile(hold, nil, 0o600))
	spec := engineSpec(ClaudeHarness, DefaultAccount)
	spec.Resources = resources
	made := make(chan error, 1)
	go func() {
		_, _, err := p.Create(t.Context(), "slow", spec)
		made <- err
	}()
	require.Eventually(t, func() bool {
		ws, err := p.Get(t.Context(), "slow")
		return err == nil && ws.Status.Phase == v1alpha1.PhasePending
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, p.Close())
	require.NoError(t, os.Remove(hold))
	require.ErrorContains(t, <-made, "closed")
	p.mu.Lock()
	defer p.mu.Unlock()
	assert.Nil(t, p.live["slow"])
}

// foldersOf are the names of the folders in dir, which leaves out the notes of what runs on a login.
func foldersOf(dir string) ([]string, error) {
	all, err := os.ReadDir(dir)
	var names []string
	for _, entry := range all {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	return names, err
}

// TestLogins_AHostThatFollowsLinksInALoginFolderIsRefused has a bubblewrap that drops the mount's
// flag, which is what a kernel older than Linux 5.10 leaves of it.
func TestLogins_AHostThatFollowsLinksInALoginFolderIsRefused(t *testing.T) {
	requireSandbox(t)
	real, err := lookBwrap("")
	require.NoError(t, err)
	self, err := os.Executable()
	require.NoError(t, err)
	dropping := filepath.Join(t.TempDir(), "bwrap")
	require.NoError(t, os.WriteFile(dropping, []byte("#!/bin/sh\nexec '"+self+"' follow-links '"+real+"' \"$@\"\n"), 0o700)) //nolint:gosec // a program

	cfg := loginsConfig(t, anOwner(t))
	cfg.Bwrap = dropping
	_, err = New(cfg)
	require.ErrorIs(t, err, ErrFollowsLinks)
	require.ErrorContains(t, err, "the kernel would follow a link")
	left, err := filepath.Glob(filepath.Join(cfg.RuntimeDir, "links-*"))
	require.NoError(t, err)
	assert.Empty(t, left)

	cfg.Bwrap = "/bin/false"
	_, err = New(cfg)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrFollowsLinks, "a sandbox that is not built at all")

	// A place without login folders asks nothing of it.
	cfg.Logins, cfg.Bwrap = "", dropping
	p, err := New(cfg)
	require.NoError(t, err)
	require.NoError(t, p.Close())

	// A start and an engine's command refuse it too, before anything of theirs runs.
	good := loginsConfig(t, anOwner(t))
	p = newTestProvider(t, good)
	p.bubblewrap.path = dropping
	var said, wrong strings.Builder
	code, err := p.RunEngine(t.Context(), EngineCommand{Harness: "codex", Account: "default", Args: []string{"-c", "echo ran"}, Stdout: &said, Stderr: &wrong})
	require.NoError(t, err)
	assert.NotZero(t, code)
	assert.Empty(t, said.String())
	assert.Contains(t, wrong.String(), "the kernel would follow a link")
}

func TestAdmitLogins_ARefusedStartRunsNothingAndIsAskedOnlyOfALogin(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	var asked atomic.Value
	p.AdmitLogins(func(harness, account, bot string) error {
		asked.Store([]string{harness, account, bot})
		return errors.New("the login is not known yet")
	})
	spec := engineSpec("codex", "second")
	spec.Resources = resources
	_, _, err := p.Create(t.Context(), "w", spec)
	require.NoError(t, err)
	_, err = p.Start(t.Context(), "w")
	require.NoError(t, err)
	waitPhase(t, p, "w", v1alpha1.PhaseFailed)
	assert.Equal(t, []string{"codex", "second", "a"}, asked.Load())
	running(t, p, "key", engineSpec("codex", ""))
	p.AdmitLogins(func(string, string, string) error { return nil })
	_, err = p.Start(t.Context(), "w")
	require.NoError(t, err)
	waitPhase(t, p, "w", v1alpha1.PhaseRunning)
	file, alone, err := lockLogin(t.Context(), filepath.Join(p.cfg.Logins, "codex", "second"), false)
	require.NoError(t, err)
	assert.False(t, alone, "it is on the login")
	require.NoError(t, file.Close())
}

// The layout Claude Code's installer leaves: the workspace reads the
// linked file alone, changes nothing of it and sees nothing beside it.
func TestSandbox_ThePersonsClaudeIsReadAndNeverChanged(t *testing.T) {
	requireSandbox(t)
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	versions := filepath.Join(home, ".local/share/claude/versions")
	file, older := filepath.Join(versions, "2.0.0"), filepath.Join(versions, "1.0.0")
	link := filepath.Join(home, engineprograms.ClaudeInstalled)
	writeFiles(t, versions, map[string]string{"2.0.0": "#!/bin/sh\n", "1.0.0": "#!/bin/sh\n"})
	require.NoError(t, os.Chmod(file, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	require.NoError(t, os.Symlink(file, link))
	cfg := loginsConfig(t, anOwner(t))
	cfg.ClaudeCommand = link
	p := newTestProvider(t, cfg)
	p.commandPath = t.TempDir()
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))

	code, out := run(t, p, "w", "cat", file)
	require.Zero(t, code, "control: the workspace reads the person's claude: %s", out)
	for _, argv := range [][]string{
		{"sh", "-c", "echo planted >> " + file},
		{"sh", "-c", "echo planted > " + versions + "/3.0.0 && test -e " + link},
		{"rm", "-f", file},
		{"chmod", "u+w", file},
		{"cat", older},
		{"cat", link},
	} {
		code, out := run(t, p, "w", argv...)
		assert.NotZero(t, code, "%q: %s", argv, out)
	}
	held, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "#!/bin/sh\n", string(held))
	assert.NoFileExists(t, filepath.Join(versions, "3.0.0"))
}

// The workspace of a confined Bot starts only on the very program that was seen to confine one.
func TestAdmitConfined_AWorkspaceStartsOnAProgramThatWasAdmittedAlone(t *testing.T) {
	requireSandbox(t)
	cfg := loginsConfig(t, anOwner(t))
	programs := t.TempDir()
	first, second, link := filepath.Join(programs, "1"), filepath.Join(programs, "2"), filepath.Join(programs, "claude")
	for _, file := range []string{first, second} {
		require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o700))
	}
	require.NoError(t, os.Symlink(first, link))
	cfg.ClaudeCommand = link
	p := newTestProvider(t, cfg)
	p.commandPath = t.TempDir()
	spec := engineSpec(ClaudeHarness, DefaultAccount)
	spec.Labels = maps.Clone(spec.Labels)
	spec.Labels[LabelConfined], spec.Resources = "true", resources
	_, _, err := p.Create(t.Context(), "w", spec)
	require.NoError(t, err)
	starts := func(phase v1alpha1.Phase) {
		t.Helper()
		_, err := p.Start(t.Context(), "w")
		require.NoError(t, err)
		waitPhase(t, p, "w", phase)
	}

	starts(v1alpha1.PhaseFailed) // nobody admits any
	p.AdmitConfined(func(file string) error {
		if file != first {
			return errors.New("it was not looked at")
		}
		return nil
	})
	starts(v1alpha1.PhaseRunning)
	_, err = p.Stop(t.Context(), "w", 0)
	require.NoError(t, err)
	require.NoError(t, os.Remove(link))
	require.NoError(t, os.Symlink(second, link))
	starts(v1alpha1.PhaseFailed)

	running(t, p, "free", engineSpec(ClaudeHarness, DefaultAccount))
}

func TestDropSignIns_RemovesThoseOfNoAccountAlone(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	dir := filepath.Join(p.cfg.Logins, ClaudeHarness)
	require.NoError(t, p.DropSignIns(t.Context(), "none-such", nil), "a folder that is not there holds none")
	writeFiles(t, dir, map[string]string{
		"default.signin-1/login/.credentials.json": "old", "gone.signin-2/login/.credentials.json": "new",
		"gone/login/.credentials.json": "kept", "gone.kept/login/.credentials.json": "kept", "gone.signin-file": "",
	})
	shut(t, filepath.Join(dir, "gone.signin-2", "login"))
	require.NoError(t, p.DropSignIns(t.Context(), ClaudeHarness, func(account string) bool { return account != "gone" }))
	assert.NoDirExists(t, filepath.Join(dir, "gone.signin-2"))
	for _, stays := range []string{"default", "second", "default.signin-1", "gone", "gone.kept"} {
		assert.DirExists(t, filepath.Join(dir, stays))
	}
}

func TestBounded_KeepsTheFirstBytesAndTakesAll(t *testing.T) {
	b := &Bounded{Left: 4}
	for range 3 {
		n, err := b.Write([]byte("abc"))
		require.NoError(t, err)
		assert.Equal(t, 3, n)
	}
	assert.Equal(t, "abca", b.String())

	// As a command's output reaches it, and a string.
	copied, written := &Bounded{Left: 4}, &Bounded{Left: 4}
	_, err := io.Copy(copied, io.MultiReader(strings.NewReader("abc"), strings.NewReader("abc")))
	require.NoError(t, err)
	assert.Equal(t, "abca", copied.String())
	_, err = io.WriteString(written, "abcabc")
	require.NoError(t, err)
	assert.Equal(t, "abca", string(written.Bytes()))
}

// TestLogins_AnotherAccountLeavesTheConversationAndTheMemory moves a Bot's workspace to another account
// between two tasks: what its engine kept of the conversation and the Bot's memory stay as they were, and
// the engine finds the other login.
func TestLogins_AnotherAccountLeavesTheConversationAndTheMemory(t *testing.T) {
	requireSandbox(t)
	e := engines[ClaudeHarness]
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	conversation, memory := homePath+"/"+e.folder+"/"+e.conversation, homePath+"/MEMORY.md"
	code, out := run(t, p, "w", "sh", "-c", "mkdir -p $(dirname "+conversation+") && echo 'the word is plum' > "+conversation+" && echo '- likes tea' > "+memory)
	require.Zero(t, code, out)

	moved, err := p.SwitchAccount(t.Context(), "a", "second")
	require.NoError(t, err)
	require.Equal(t, 1, moved)
	waitPhase(t, p, "w", v1alpha1.PhaseStopped)
	_, err = p.Start(t.Context(), "w")
	require.NoError(t, err)
	waitPhase(t, p, "w", v1alpha1.PhaseRunning)

	_, out = run(t, p, "w", "cat", e.login)
	assert.Equal(t, "claude-second", out)
	_, out = run(t, p, "w", "cat", conversation, memory)
	assert.Equal(t, "the word is plum\n- likes tea\n", out)
}

func TestProvider_AConsoleLoginBesideTheUsualOneIsNoneASignInLeft(t *testing.T) {
	p := &Provider{cfg: Config{Logins: t.TempDir()}}
	folder := filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount)
	assert.False(t, p.ConsoleLogin(ClaudeHarness, DefaultAccount), "there is no folder")
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "credentials"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "credentials", "default.json"), nil, 0o000))
	assert.True(t, p.ConsoleLogin(ClaudeHarness, DefaultAccount))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "login"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "login", ".credentials.json"), nil, 0o000))
	assert.False(t, p.ConsoleLogin(ClaudeHarness, DefaultAccount))
}

// A command the system's paths name may be a link to a file the sandbox does not show, such as one in the
// person's home.
func TestSandbox_BindsTheFileASystemCommandLinksToOutOfView(t *testing.T) {
	p := aClaudePlace(t)
	p.commandPath = t.TempDir()
	_, claude := aClaudeCommand(t)
	_, codex := aClaudeCommand(t)
	require.NoError(t, os.Symlink(claude, filepath.Join(p.commandPath, "claude")))
	require.NoError(t, os.Symlink(codex, filepath.Join(p.commandPath, "codex")))
	p.cfg.Engines = map[string]Engine{"codex": {Entrypoint: []string{"/acp-adapter", "codex"}}}
	spec := v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}

	sb := p.sandbox("w", spec, p.layout("w", false), p.release())
	require.NoError(t, sb.err)
	assert.Subset(t, sb.binds, []string{"--ro-bind", claude, claude})
	assert.Equal(t, claude, sb.environment()[claudeCommandVariable])

	signIn, err := p.engineSandbox(EngineCommand{Harness: CodexHarness, Args: []string{"login"}}, *Profiles[CodexHarness].Account, t.TempDir(), t.TempDir(), true)
	require.NoError(t, err)
	assert.Subset(t, signIn.binds, []string{"--ro-bind", codex, codex})
	assert.Equal(t, []string{codex, "login"}, signIn.argv)

	p.cfg.ReadOnly = []string{filepath.Dir(claude)}
	assert.NotContains(t, p.sandbox("w", spec, p.layout("w", false), p.release()).environment(), claudeCommandVariable, "control: the sandbox shows the file already")
}

// An engine installed in the person's home and linked from the system's paths is there to see and not to
// run: a workspace sees the link and not what it names.
func TestProvider_AnEngineLinkedToAFileOutOfViewIsMissing(t *testing.T) {
	p := aClaudePlace(t)
	p.commandPath = t.TempDir()
	home := t.TempDir()
	for _, name := range []string{"codex", "codex-acp", "opencode"} {
		file := filepath.Join(home, name)
		require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o700))
		// Through a second link, as an installer of versions leaves one.
		require.NoError(t, os.Symlink(file, file+"-current"))
		require.NoError(t, os.Symlink(file+"-current", filepath.Join(p.commandPath, name)))
	}
	assert.Equal(t, []string{"codex-acp"}, p.MissingPrograms(CodexHarness), "the sign-in is given the codex it links to")
	assert.Equal(t, []string{"opencode"}, p.MissingPrograms("opencode"))

	p.cfg.ReadOnly = []string{home}
	assert.Empty(t, p.MissingPrograms(CodexHarness), "the sandbox shows the files")
	assert.Empty(t, p.MissingPrograms("opencode"))

	p.cfg.ReadOnly = nil
	require.NoError(t, os.Remove(filepath.Join(p.commandPath, "opencode")))
	assert.Equal(t, []string{"opencode"}, p.MissingPrograms("opencode"), "it is named once")
}
