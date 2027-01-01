package hostworkspace

import (
	"maps"
	"net"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/isolation"
)

const openBot = "0b6f3c1e-8a2d-4f57-9c11-3d5a7e9b2c44"

// unisolatedSpec is the spec of a workspace of the Bot of identity, made to run with no sandbox.
func unisolatedSpec(identity string) v1alpha1.Spec {
	return v1alpha1.Spec{Resources: resources, Labels: map[string]string{LabelBotUID: identity, LabelUnisolated: "true"}}
}

// opening is a Config.Unisolates of openBot alone, which the test takes back and gives again. The test's
// image echoes on port 7, which a run on the PC's network has no right to bind, so in its place the entrypoint
// only waits.
func opening(cfg *Config) *atomic.Bool {
	if filepath.Base(cfg.Entrypoint[0]) == "conformanceimage" {
		cfg.Entrypoint = []string{"/usr/bin/sleep", "infinity"}
	}
	on := &atomic.Bool{}
	on.Store(true)
	cfg.Unisolates = func(identity string) bool { return on.Load() && identity == openBot }

	return on
}

// hostFile is a file of the host that no sandbox is shown.
func hostFile(t *testing.T) string {
	t.Helper()
	// Not below /tmp, which each workspace has its own of.
	dir, err := os.MkdirTemp("/var/tmp", "hw-person-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	file := filepath.Join(dir, "the-persons")
	require.NoError(t, os.WriteFile(file, []byte("theirs"), 0o600))

	return file
}

func TestUnisolated_TheOneBotsWorkspaceRunsOnTheHostAndNoOtherDoes(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	p := newTestProvider(t, cfg)
	file := hostFile(t)

	running(t, p, "open", unisolatedSpec(openBot))
	running(t, p, "other", v1alpha1.Spec{Labels: map[string]string{LabelBotUID: "another"}})

	code, out := run(t, p, "open", "cat", file)
	assert.Equal(t, int32(0), code)
	assert.Equal(t, "theirs", out)
	code, _ = run(t, p, "other", "cat", file)
	assert.NotEqual(t, int32(0), code, "the Bot beside it stays in its sandbox")
	assert.True(t, runOf(p, "open").made.Unsandboxed)
	assert.False(t, runOf(p, "other").made.Unsandboxed)

	// A run with no sandbox enforces no egress rule, so it takes none.
	spec := unisolatedSpec(openBot)
	spec.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("192.0.2.0/24"), Protocol: v1alpha1.ProtocolTCP}}
	_, _, err := p.Create(t.Context(), "rules", spec)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
}

// The run with no sandbox is named the person's HOME and the services of their session, over what its spec
// sets, and no workspace beside it is.
func TestUnisolated_AloneIsGivenThePersonsHomeAndSession(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	cfg.PersonHome = t.TempDir()
	cfg.PersonSession = func() map[string]string {
		return map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/the-bus"}
	}
	p := newTestProvider(t, cfg)
	spec := unisolatedSpec(openBot)
	spec.Env = map[string]string{"GARAM_BOT_PERSON_HOME": "/elsewhere"}

	running(t, p, "open", spec)
	running(t, p, "other", v1alpha1.Spec{Labels: map[string]string{LabelBotUID: "another"}})

	const print = `printf '%s %s' "${GARAM_BOT_PERSON_HOME-none}" "${DBUS_SESSION_BUS_ADDRESS-none}"`
	_, open := run(t, p, "open", "bash", "-c", print)
	_, other := run(t, p, "other", "bash", "-c", print)
	assert.Equal(t, cfg.PersonHome+" unix:path=/run/the-bus", open)
	assert.Equal(t, "none none", other)
}

func TestUnisolated_TheSessionIsReadAtEachStartAndANameThePersonHasNotIsUnset(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	cfg.PersonHome = t.TempDir()
	session := map[string]string{}
	cfg.PersonSession = func() map[string]string { return maps.Clone(session) }
	cfg.Env = map[string]string{"DISPLAY": ":of-the-place"}
	p := newTestProvider(t, cfg)
	spec := unisolatedSpec(openBot)
	spec.Env = map[string]string{"SSH_AUTH_SOCK": "/of/the/spec", "GARAM_BOT_PERSON_HOME": "/elsewhere"}
	environment := func() map[string]string {
		return p.sandbox("open", spec, p.layout("open", true), p.release()).environment()
	}

	before := environment()
	session["SSH_AUTH_SOCK"] = "/run/the-agent"
	after := environment()

	assert.NotContains(t, before, "SSH_AUTH_SOCK")
	assert.NotContains(t, before, "DISPLAY")
	assert.Equal(t, "/run/the-agent", after["SSH_AUTH_SOCK"])
	assert.Equal(t, cfg.PersonHome, after["GARAM_BOT_PERSON_HOME"])
	assert.Equal(t, "/of/the/spec", spec.Env["SSH_AUTH_SOCK"], "the spec itself is as it was")
}

// A workspace in a sandbox sees neither the person's login file of garam's clients nor their session
// bus, though it names each by its path. The run with no sandbox beside it reaches both, which shows that
// the paths are there to be reached.
func TestSandbox_FindsNoLoginFileAndNoBusOfThePersonByName(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	person := filepath.Dir(hostFile(t))
	login := filepath.Join(person, ".config", "garam", "credentials")
	require.NoError(t, os.MkdirAll(filepath.Dir(login), 0o700))
	require.NoError(t, os.WriteFile(login, []byte("a login"), 0o600))
	bus := filepath.Join(person, "bus")
	listener, err := net.Listen("unix", bus)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv("HOME", person)
	t.Setenv("XDG_RUNTIME_DIR", person)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+bus)
	cfg.PersonHome = person
	p := newTestProvider(t, cfg)
	running(t, p, "open", unisolatedSpec(openBot))
	running(t, p, "isolated", v1alpha1.Spec{Labels: map[string]string{LabelBotUID: "another"}})

	code, out := run(t, p, "open", "cat", login)
	require.Equal(t, int32(0), code, out)
	code, out = run(t, p, "open", guestHelperPath, "unix-connect", bus)
	require.Equal(t, int32(0), code, out)

	// The account's own names too, which the test reads nothing of.
	account, err := user.Current()
	require.NoError(t, err)
	for _, path := range []string{
		login, bus,
		filepath.Join(account.HomeDir, ".config", "garam", "credentials"),
		filepath.Join("/run/user", account.Uid, "bus"),
	} {
		code, _ = run(t, p, "isolated", "test", "-e", path)
		assert.NotEqual(t, int32(0), code, "the workspace sees %s", path)
	}
	code, _ = run(t, p, "isolated", "cat", login)
	assert.NotEqual(t, int32(0), code)
	code, _ = run(t, p, "isolated", guestHelperPath, "unix-connect", bus)
	assert.NotEqual(t, int32(0), code)
}

func TestUnisolated_AWorkspaceNotMadeSoStaysInItsSandbox(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	p := newTestProvider(t, cfg)

	running(t, p, "other", v1alpha1.Spec{Labels: map[string]string{LabelBotUID: openBot}})

	assert.False(t, runOf(p, "other").made.Unsandboxed)
}

func TestConfig_TheFolderOfTheEntriesIsShownToNoWorkspace(t *testing.T) {
	_, overlaps := Config{}.otherPrincipalsPath(isolation.Dir)

	assert.True(t, overlaps)
}

func TestUnisolated_TheLabelAloneOpensNothing(t *testing.T) {
	requireSandbox(t)
	for name, unisolates := range map[string]func(string) bool{
		"nothing answers":     nil,
		"its isolation is on": func(string) bool { return false },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.Unisolates = unisolates
			p := newTestProvider(t, cfg)

			_, _, err := p.Create(t.Context(), "open", unisolatedSpec(openBot))
			require.NoError(t, err)
			t.Cleanup(func() { _ = p.Delete(t.Context(), "open") })

			waitPhase(t, p, "open", v1alpha1.PhaseFailed)
		})
	}
}

func TestIsolate_EndsAtOnceWhatRunsWithNoSandboxForABotNoLongerKept_AndLeavesItsData(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	on := opening(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "open", unisolatedSpec(openBot))
	running(t, p, "other", v1alpha1.Spec{})
	require.NoError(t, p.WriteFile(t.Context(), "open", v1alpha1.DataPath+"/kept", []byte("work")))

	require.NoError(t, p.Isolate(func(string) bool { return true }))
	waitPhase(t, p, "open", v1alpha1.PhaseRunning)

	on.Store(false)
	require.NoError(t, p.Isolate(func(string) bool { return false }))
	waitPhase(t, p, "open", v1alpha1.PhaseStopped)
	waitPhase(t, p, "other", v1alpha1.PhaseRunning)

	_, _, err := p.Create(t.Context(), "open", v1alpha1.Spec{Resources: resources, Labels: map[string]string{LabelBotUID: openBot}})
	require.NoError(t, err)
	_, err = p.Start(t.Context(), "open")
	require.NoError(t, err)
	waitPhase(t, p, "open", v1alpha1.PhaseRunning)
	assert.False(t, runOf(p, "open").made.Unsandboxed)
	data, err := p.ReadFile(t.Context(), "open", v1alpha1.DataPath+"/kept")
	require.NoError(t, err)
	assert.Equal(t, "work", string(data))
}

func TestNew_StartsNoWorkspaceOfAnUnisolatedBotByItself(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	first := newTestProvider(t, cfg)
	running(t, first, "open", unisolatedSpec(openBot))
	require.NoError(t, first.Close())

	second := newTestProvider(t, cfg)

	waitPhase(t, second, "open", v1alpha1.PhaseStopped)
}

func TestTakeOver_EndsARunWithNoSandboxWhoseBotsIsolationWasTurnedOnMeanwhile(t *testing.T) {
	for name, stays := range map[string]bool{"still off": true, "on again": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, _ := outlivedConfig(t)
			cfg.ReadOnly = append(cfg.ReadOnly, cfg.Helper)
			on := opening(&cfg)
			before := newTestProvider(t, cfg)
			running(t, before, "open", unisolatedSpec(openBot))
			says(t, before, "open", agent.SessionWorking)
			processes := sandboxProcesses(t, runOf(before, "open"))
			require.NoError(t, before.Close())

			on.Store(stays)
			newTestProvider(t, cfg)

			if stays {
				assert.NotZero(t, left(processes), "its task runs on")
				return
			}
			assert.Zero(t, left(processes), "before the place answers anything")
		})
	}
}

func TestIsolate_AsksWithNoLockHeld(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "open", unisolatedSpec(openBot))

	done := make(chan error, 1)
	go func() {
		done <- p.Isolate(func(uid string) bool { return p.RunsOpen(uid) })
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("keep called the provider back and it never answered")
	}
}

func TestIsolate_EndsARunWithNoSandboxWhateverItsRecordHolds(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, p *Provider){
		"a record of a run in a sandbox": func(t *testing.T, p *Provider) {
			require.NoError(t, p.cfg.save("open", record{Spec: v1alpha1.Spec{Resources: resources}, Running: true}))
		},
		"a record that cannot be read": func(t *testing.T, p *Provider) {
			require.NoError(t, os.WriteFile(filepath.Join(p.cfg.dir("open"), recordFile), []byte("{"), 0o600))
		},
	} {
		t.Run(name, func(t *testing.T) {
			requireSandbox(t)
			cfg := testConfig(t)
			opening(&cfg)
			p := newTestProvider(t, cfg)
			running(t, p, "open", unisolatedSpec(openBot))
			run := runOf(p, "open")
			processes := sandboxProcesses(t, run)
			require.True(t, p.RunsOpen(openBot), "control")
			change(t, p)

			_ = p.Isolate(func(string) bool { return false })

			require.Eventually(t, func() bool { return left(processes) == 0 }, leaseGrace, 10*time.Millisecond)
			// The run counts as open until it is noted as ended, which follows its processes.
			select {
			case <-run.done:
			case <-time.After(leaseGrace):
				t.Fatal("the run was not noted as ended")
			}
			assert.False(t, p.RunsOpen(openBot))
		})
	}
}

func TestUnisolated_AWorkspaceOnAnEngineAccountIsNotRunWithNoSandbox(t *testing.T) {
	cfg := Config{Unisolates: func(string) bool { return true }}
	p := &Provider{cfg: cfg}
	spec := unisolatedSpec(openBot)
	require.True(t, p.opened(spec), "control")

	spec.Labels[LabelAccount] = "0a1b"

	assert.False(t, p.opened(spec))
}

func TestTakeOver_AnotherVersionsRunnerWithNoSandboxEndsOnceItsBotIsIsolatedAgain(t *testing.T) {
	for name, stays := range map[string]bool{"still off": true, "on again": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, u := outlivedConfig(t)
			cfg.ReadOnly = append(cfg.ReadOnly, cfg.Helper)
			on := opening(&cfg)
			before := newTestProvider(t, cfg)
			running(t, before, "one", unisolatedSpec(openBot))
			says(t, before, "one", agent.SessionWorking)
			processes := sandboxProcesses(t, runOf(before, "one"))
			require.NoError(t, before.Close())
			ofALaterProtocol(t, cfg, u)

			on.Store(stays)
			p := newTestProvider(t, cfg)

			if stays {
				assert.NotZero(t, left(processes), "its task runs on")
				assert.True(t, p.RunsOpen(openBot), "and it is known to have no sandbox")
				return
			}
			require.Eventually(t, func() bool { return left(processes) == 0 }, leaseGrace, 10*time.Millisecond)
		})
	}
}
