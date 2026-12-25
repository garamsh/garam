package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// sandboxed is a PC's daemon config with the host sandbox's adapter at entrypoint.
func sandboxed(kind, entrypoint string) daemonConfig {
	var cfg daemonConfig
	cfg.options.Kind = kind
	cfg.sandbox.entrypoint, cfg.sandbox.acpEntrypoint = entrypoint, entrypoint
	cfg.sandbox.runtimeDir = filepath.Join(systemRuntimeDir, "sandbox")
	return cfg
}

// anAdapter is an executable file standing for the claude-code adapter.
func anAdapter(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude-adapter")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700))
	return path
}

// needsHostSandbox skips a test on a host that cannot run the host sandbox of cfg, and fails it in CI, which
// can (bot-ci.yml).
func needsHostSandbox(t *testing.T, cfg daemonConfig) {
	t.Helper()
	why := hostSandboxMissing(cfg.sandbox)
	if why == "" {
		return
	}
	if os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
		require.Fail(t, "this host cannot run the host sandbox: "+why)
	}
	t.Skip("this host cannot run the host sandbox: " + why)
}

func TestHostSandboxOf_RefusesDeveloperModeWithNoSandboxToRunItsWorkspaces(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	cfg.sandbox.developerMode, cfg.sandbox.off = true, true
	_, _, err := hostSandboxOf(cfg)
	assert.ErrorContains(t, err, "--no-host-sandbox turns off")

}

func TestHostSandboxOf_LinksNoneWhereItIsTurnedOff(t *testing.T) {
	for name, cfg := range map[string]daemonConfig{
		"turned off": func() daemonConfig {
			cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
			cfg.sandbox.off = true
			return cfg
		}(),
	} {
		linked, why, err := hostSandboxOf(cfg)
		require.NoError(t, err, name)
		assert.False(t, linked, name)
		assert.Empty(t, why, "nothing is missing where the sandbox is not wanted: "+name)
	}
}

func TestHostSandboxOf_SaysWhyAPCCannotRunIt(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, filepath.Join(t.TempDir(), "no-adapter"))
	linked, why, err := hostSandboxOf(cfg)
	require.NoError(t, err, "a PC that lacks what the sandbox needs still starts")
	assert.False(t, linked)
	assert.NotEmpty(t, why)
	if hostSandboxMissing(sandboxed(v1alpha1.PlacePC, anAdapter(t)).sandbox) == "" {
		assert.Contains(t, why, "no-adapter", "the one thing missing is the adapter")
	}
}

func TestDaemonOptions_GivesTheHostSandboxThePCsDefaultWorkspaces(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	needsHostSandbox(t, cfg)
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Equal(t, map[string]map[string]string{hostProvider: hostImages()}, opts.WorkspaceProviders)

	// The control: turned off, the PC links no provider.
	cfg.sandbox.off = true
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.Empty(t, opts.WorkspaceProviders)
}

func TestHostImages_NameEveryHarnessTheHostSandboxRuns(t *testing.T) {
	assert.Equal(t, map[string]string{"claude-code": "", "codex": "", "opencode": "", "antigravity": ""}, hostImages())
}

func TestHostEngines_NameThePersonsOwnFolderOfEachEngine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".codex"), 0o700))
	cfg := daemonConfig{userLoginDir: filepath.Join(home, ".claude"), sandbox: sandboxConfig{acpEntrypoint: defaultSandboxACPEntrypoint}}
	engines := hostEngines(cfg)
	require.Len(t, engines, 3)
	for h, e := range engines {
		assert.Equal(t, []string{defaultSandboxACPEntrypoint, h}, e.Entrypoint)
	}
	assert.Equal(t, filepath.Join(home, ".codex"), engines["codex"].LoginDir, "what the records of earlier runs are copied from")
	assert.Empty(t, engines["opencode"].LoginDir, "no folder, no login")
	assert.Empty(t, engines["antigravity"].LoginDir, "its login is in the OS keyring")

	cfg.loginsDir = filepath.Join(home, "logins")
	assert.Equal(t, filepath.Join(home, ".local", "share", "opencode"), hostEngines(cfg)["opencode"].LoginDir, "looked for while a Bot waits")
	assert.Empty(t, hostEngines(cfg)["antigravity"].LoginDir)

	cfg.userLoginDir = ""
	for _, e := range hostEngines(cfg) {
		assert.Empty(t, e.LoginDir, "a place that names no folder of the person's has none")
	}
}

func TestHostEngines_FindOpencodesLoginFolderBelowXDGDataHome(t *testing.T) {
	home, data := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	inHome, inData := filepath.Join(home, ".local", "share", "opencode"), filepath.Join(data, "opencode")
	require.NoError(t, os.MkdirAll(inHome, 0o700))
	require.NoError(t, os.MkdirAll(inData, 0o700))
	cfg := daemonConfig{userLoginDir: filepath.Join(home, ".claude"), sandbox: sandboxConfig{acpEntrypoint: defaultSandboxACPEntrypoint}}

	t.Setenv("XDG_DATA_HOME", data)
	assert.Equal(t, inData, hostEngines(cfg)["opencode"].LoginDir, "the data folder the person moved is where opencode keeps its login")

	// The control: with no XDG_DATA_HOME the folder is the one below the home, as before.
	t.Setenv("XDG_DATA_HOME", "")
	assert.Equal(t, inHome, hostEngines(cfg)["opencode"].LoginDir)
}

func TestDaemonOptions_ReportsDeveloperModeOnlyWhereTheHostSandboxIsLinked(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	cfg.options.StateDir = filepath.Join(t.TempDir(), "state")
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Empty(t, opts.UnsandboxedProvider, "off unless the flag is given")

	cfg.sandbox.developerMode = true
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.Equal(t, hostProvider, opts.UnsandboxedProvider, "--sandbox-developer-mode reaches the place's answer (PLACE-2)")
}

func TestLinkHostSandbox_SaysThatDeveloperModeRunsWorkspacesWithNoSandbox(t *testing.T) {
	for _, developer := range []bool{false, true} {
		cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
		needsHostSandbox(t, cfg)
		cfg.options.StateDir = filepath.Join(t.TempDir(), "state")
		runtime, err := os.MkdirTemp("", "gb")
		require.NoError(t, err)
		t.Cleanup(func() { _ = os.RemoveAll(runtime) })
		cfg.sandbox.runtimeDir, cfg.sandbox.developerMode = runtime, developer
		cfg.options.Logger = slog.New(slog.DiscardHandler)
		opts, err := daemonOptions(cfg)
		require.NoError(t, err)
		cfg.options = opts
		linked, closeAll, err := linkHostSandbox(cfg, "pc")
		require.NoError(t, err)
		require.NoError(t, closeAll())
		assert.Equal(t, developer, linked.Unsandboxed, "what keeps a bot that requires a sandbox out (OBJ-10)")
		assert.True(t, linked.Loginless, "what has a bot with no model key wait")
	}
}

func TestLoginless_SaysAPCHasNoLoginFolders(t *testing.T) {
	cfg := daemonConfig{userLoginDir: "/home/sam/.claude", claudeAccountsDir: "/home/sam/.config/garam/claude"}
	cfg.options.Kind = v1alpha1.PlacePC
	assert.NotEmpty(t, loginless(cfg), "a folder an earlier daemon gave its Bots is no login")

	cfg.loginsDir = "/home/sam/.local/state/garam-bot/logins"
	assert.Empty(t, loginless(cfg))
	cfg.loginsDir, cfg.options.Kind = "", "cluster"
	assert.Empty(t, loginless(cfg), "control: a place that is no PC runs on no login of the person's")
}

func TestHostSandboxMissing_RunsTheBubblewrapProgramItIsNamed(t *testing.T) {
	sb := sandboxed(v1alpha1.PlacePC, anAdapter(t)).sandbox
	sb.bwrap = filepath.Join(t.TempDir(), "no-bwrap")
	assert.Contains(t, hostSandboxMissing(sb), "no-bwrap", "the program named is the one looked for, not bwrap on PATH")
}

// aPersonsOwnService is the flags of the packaged unit: a PC whose socket is its account's alone.
func aPersonsOwnService() daemonConfig {
	cfg := daemonConfig{socketGroup: -1}
	cfg.options.Kind = v1alpha1.PlacePC

	return cfg
}

func TestPersonsOwn_RunsOnThePersonsClaudeLoginAndCommandAndNamesThemTheOwner(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	login := filepath.Join(home, ".claude")

	require.NoError(t, os.MkdirAll(login, 0o700))
	cfg := personsOwn(aPersonsOwnService(), os.Getuid())
	assert.Equal(t, login, cfg.userLoginDir, "the folder Claude Code keeps the person's login in (ADR 0099 decision 1)")
	assert.Equal(t, []int{os.Getuid()}, cfg.loginUIDs, "the one account the socket admits is the place owner's (ADR 0100)")
	assert.Equal(t, filepath.Join(home, ".local", "bin", "claude"), cfg.sandbox.claudeCommand)
	assert.Equal(t, home, cfg.sandbox.personHome)
}

func TestPersonsOwn_LeavesWhatAFlagNames(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude"), 0o700))

	named := aPersonsOwnService()
	named.userLoginDir, named.loginUIDs = "/var/lib/login", []int{4242}
	cfg := personsOwn(named, os.Getuid())
	assert.Equal(t, "/var/lib/login", cfg.userLoginDir)
	assert.Equal(t, []int{4242}, cfg.loginUIDs)

	accounts := aPersonsOwnService()
	accounts.claudeAccountsDir = "/var/lib/claude-accounts"
	assert.Empty(t, personsOwn(accounts, os.Getuid()).userLoginDir, "a place of accounts alone has no default folder")
}

func TestPersonsOwn_GivesAPlaceThatSharesItsSocketNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude"), 0o700))
	require.NotEmpty(t, personsOwn(aPersonsOwnService(), os.Getuid()).userLoginDir, "control: the person's own service has the login")

	group := aPersonsOwnService()
	group.socketGroup = 1000
	admitted := aPersonsOwnService()
	admitted.admitDir = "/var/lib/garam-bot/admitted"
	cluster := aPersonsOwnService()
	cluster.options.Kind = "cluster"
	for name, shared := range map[string]daemonConfig{"--socket-group": group, "--admit-dir": admitted, "no pc": cluster} {
		cfg := personsOwn(shared, os.Getuid())
		assert.Empty(t, cfg.userLoginDir, name)
		assert.Empty(t, cfg.loginUIDs, name)
		assert.Empty(t, cfg.sandbox.claudeCommand, name)
		assert.Empty(t, cfg.sandbox.personHome, name)
	}
}

func TestPersonsOwn_TakesTheLoginOnlyWhereTheHomesClaudeIsAFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	login := filepath.Join(home, ".claude")
	elsewhere := t.TempDir()
	service := aPersonsOwnService()

	require.NoError(t, os.WriteFile(login, []byte("not a folder"), 0o600))
	cfg := personsOwn(service, os.Getuid())
	assert.Empty(t, cfg.userLoginDir, "a regular file is no login folder")
	assert.Equal(t, []int{os.Getuid()}, cfg.loginUIDs, "the owner is named all the same, as the folder may be made later")
	assert.Equal(t, filepath.Join(home, ".local", "bin", "claude"), cfg.sandbox.claudeCommand)

	require.NoError(t, os.Remove(login))
	require.NoError(t, os.Symlink(filepath.Join(elsewhere, "missing"), login))
	assert.Empty(t, personsOwn(service, os.Getuid()).userLoginDir, "a link to nothing is no login folder")

	require.NoError(t, os.Remove(login))
	require.NoError(t, os.Symlink(filepath.Join(elsewhere, "a-file"), login))
	require.NoError(t, os.WriteFile(filepath.Join(elsewhere, "a-file"), []byte("x"), 0o600))
	assert.Empty(t, personsOwn(service, os.Getuid()).userLoginDir, "a link to a file is no login folder")

	require.NoError(t, os.Remove(login))
	require.NoError(t, os.Symlink(elsewhere, login))
	cfg = personsOwn(service, os.Getuid())
	assert.Equal(t, login, cfg.userLoginDir, "control: a link to a folder is the login folder, named by the link as the person keeps it")
}

func TestPersonsOwn_NamesTheDaemonsOwnUIDEvenWhereItIsRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude"), 0o700))

	cfg := personsOwn(aPersonsOwnService(), 0)
	assert.Equal(t, []int{0}, cfg.loginUIDs, "the one account the socket admits is root's, as the daemon runs as root")
	assert.Equal(t, filepath.Join(home, ".claude"), cfg.userLoginDir)

	cfg = personsOwn(aPersonsOwnService(), 1234)
	assert.Equal(t, []int{1234}, cfg.loginUIDs, "control: another account's own is named as it is")
}

// A fresh install: the person has signed in to nothing, so there is no ~/.claude.
func TestPersonsOwn_NamesTheFolderOfAPCThatHasNoneYet(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	own := aPersonsOwnService()
	own.options.StateDir = filepath.Join(home, ".local", "state", "garam-bot")

	cfg := personsOwn(own, os.Getuid())
	assert.Equal(t, filepath.Join(home, ".claude"), cfg.userLoginDir)
	info, err := os.Stat(cfg.userLoginDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	assert.Equal(t, filepath.Join(own.options.StateDir, claudeAccounts), cfg.claudeAccountsDir)
}

func TestPersonsOwn_GivesNoLoginWhereAFileHasTheFoldersName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude"), nil, 0o600))

	cfg := personsOwn(aPersonsOwnService(), os.Getuid())
	assert.Empty(t, cfg.userLoginDir)
	assert.Empty(t, cfg.claudeAccountsDir)
}

func TestPersonsEngineFolders_AreHiddenBeforeAnEngineMakesThem(t *testing.T) {
	home, data := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", data)
	claude, codex := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", codex+"/")
	assert.ElementsMatch(t, []string{
		claude, codex,
		filepath.Join(home, ".claude"), filepath.Join(home, ".codex"),
		filepath.Join(home, ".local", "share", "opencode"), filepath.Join(data, "opencode"),
	}, personsEngineFolders())

	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	runtime, err := os.MkdirTemp("", "gb")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	cfg.socketGroup, cfg.options.StateDir, cfg.sandbox.runtimeDir = 1000, t.TempDir(), runtime
	var log bytes.Buffer
	cfg.options.Logger = slog.New(slog.NewTextHandler(&log, nil))
	cfg.sandbox.readOnly = []string{filepath.Join(home, ".codex")}
	needsHostSandbox(t, cfg)
	_, stop, err := linkHostSandbox(cfg, "pc")
	require.NoError(t, err, "every Bot goes on without the path")
	require.NoError(t, stop())
	assert.Regexp(t, `level=ERROR .*\.codex`, log.String(), "a daemon that shares its socket and names no folder")
}

// The paths are garam ADR-0395's, spelt out here so that one taken off the list is missed.
func TestGaramFolders_AreShownToNoWorkspace(t *testing.T) {
	home, data, state := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_STATE_HOME", state)
	kept := []string{
		filepath.Join(data, "garam", "versions"), filepath.Join(data, "garam", "launcher"),
		filepath.Join(state, "garam", "egress"),
	}
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	runtime, err := os.MkdirTemp("", "gb")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	// A place whose gateway is elsewhere keeps the person's own from its workspaces too.
	cfg.socketGroup, cfg.options.StateDir, cfg.sandbox.runtimeDir, cfg.egressGatewayDir = 1000, t.TempDir(), runtime, t.TempDir()
	var log bytes.Buffer
	cfg.options.Logger = slog.New(slog.NewTextHandler(&log, nil))
	beside := filepath.Join(data, "beside")
	cfg.sandbox.readOnly = append([]string{beside}, kept...)
	needsHostSandbox(t, cfg)
	_, stop, err := linkHostSandbox(cfg, "pc")
	require.NoError(t, err)
	require.NoError(t, stop())
	for _, folder := range kept {
		assert.Contains(t, log.String(), "path="+folder+" ")
	}
	assert.NotContains(t, log.String(), beside, "control: a folder beside them is shown")

	t.Setenv("XDG_DATA_HOME", "")
	assert.Contains(t, garamFolders(), filepath.Join(home, ".local", "share", "garam", "versions"))
}

func TestHostSandboxOf_TakesTheRunnersUnitAndFolderTogether(t *testing.T) {
	for name, c := range map[string]struct{ unit, dir, want string }{
		"a unit alone":     {"garam-bot-runner@.service", "", "given together"},
		"a folder alone":   {"", "/run/user/1000/garam-bot-runners", "given together"},
		"no template":      {"garam-bot-runner.service", "/run/user/1000/garam-bot-runners", "no template"},
		"an instance":      {"garam-bot-runner@one.service", "/run/user/1000/garam-bot-runners", "no template"},
		"an option":        {"--force@.service", "/run/user/1000/garam-bot-runners", "no template"},
		"another's folder": {"../garam-bot-runner@.service", "/run/user/1000/garam-bot-runners", "no template"},
	} {
		cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
		cfg.sandbox.runnerUnit, cfg.sandbox.runnersDir = c.unit, c.dir
		_, _, err := hostSandboxOf(cfg)
		require.ErrorContains(t, err, c.want, name)
	}
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	cfg.sandbox.runnerUnit, cfg.sandbox.runnersDir = "garam-bot-runner@.service", "/run/user/1000/garam-bot-runners"
	_, _, err := hostSandboxOf(cfg)
	require.NoError(t, err)
}

func TestRunnerStarter_StartsTheInstanceInPlaceOfOneThatEnds(t *testing.T) {
	assert.Nil(t, runnerStarter(""), "with no unit a runner is the daemon's child")
	dir := t.TempDir()
	asked := filepath.Join(dir, "asked")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\necho \"$*\" >> "+asked+"\ncase $* in *bad*) echo 'Unit not found.' >&2; exit 5;; esac\n"), 0o700)) //nolint:gosec // it is run
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	start := runnerStarter("garam-bot-runner@.service")
	require.NoError(t, start(t.Context(), "0123456789abcdef"))
	got, err := os.ReadFile(asked)
	require.NoError(t, err)
	assert.Equal(t, "--user restart -- garam-bot-runner@0123456789abcdef.service\n", string(got))
	require.ErrorContains(t, start(t.Context(), "bad"), "Unit not found.")
}
