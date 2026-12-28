package daemon

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// turnedOff is the daemon's service of a PC whose owner turned ada's isolation off, ada's workspace at a
// provider that runs one so.
func turnedOff(t *testing.T) (*accessServer, *onePlace, workspace.Provider, *service) {
	t.Helper()
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, "")
	kept := svc.(*service)
	kept.opts.Unisolates = func(uid string) bool { return uid == place.uid }
	kept.opts.HostProvider = "container"
	s.providers["container"].Unisolates = true
	return s, place, provider, kept
}

// labelled acquires ada's workspace and reports whether it was made to run with no sandbox.
func labelled(t *testing.T, s *accessServer, place *onePlace, provider workspace.Provider) bool {
	t.Helper()
	acquired(t, s, place, newKey(t))
	all, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	return all[0].Spec.Labels[hostworkspace.LabelUnisolated] == "true"
}

func TestUnisolated_TheOwnersEntryRunsTheWorkspaceWithNoSandbox(t *testing.T) {
	s, place, provider, kept := turnedOff(t)

	assert.True(t, kept.Unisolated(place.uid))
	bot, ok, err := kept.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, bot.Unisolated)
	assert.True(t, labelled(t, s, place, provider))
}

func TestUnisolated_AProviderThatRunsNoneSoKeepsTheSandbox(t *testing.T) {
	s, place, provider, _ := turnedOff(t)
	s.providers["container"].Unisolates = false

	assert.False(t, labelled(t, s, place, provider))
}

func TestUnisolated_StaysIsolated(t *testing.T) {
	bot := func(t *testing.T, kept *service, meta, agent string) {
		t.Helper()
		_, _, err := kept.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
			`"metadata":{"name":"ada"`+meta+`},"spec":{"persona":{"role":"Helper"},"agent":{`+agent+`},`+
			`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
		require.NoError(t, err)
	}
	const claude = `"harness":"claude-code"`
	cases := map[string]func(t *testing.T, kept *service){
		"nothing was turned off at this PC": func(_ *testing.T, kept *service) {
			kept.opts.Unisolates = func(string) bool { return false }
		},
		"a place that reads no entry": func(_ *testing.T, kept *service) { kept.opts.Unisolates = nil },
		"developer mode":              func(_ *testing.T, kept *service) { kept.opts.UnsandboxedProvider = "other" },
		"a Bot that requires a sandbox": func(t *testing.T, kept *service) {
			bot(t, kept, `,"annotations":{"`+v1alpha1.SandboxAnnotation+`":"true"}`, claude)
		},
		"another harness": func(t *testing.T, kept *service) {
			kept.opts.WorkspaceProviders["container"]["codex"] = "registry.example/codex@sha256:0000"
			bot(t, kept, "", `"harness":"codex"`)
		},
		"a workspace at another provider": func(_ *testing.T, kept *service) { kept.opts.HostProvider = "host" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			_, place, _, kept := turnedOff(t)
			require.True(t, kept.Unisolated(place.uid), "control")

			change(t, kept)

			assert.False(t, kept.Unisolated(place.uid))
		})
	}
}

// A Bot is made confined or not, so this one is made apart from ada.
func TestUnisolated_AConfinedBotStaysIsolated(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	kept.opts.Unisolates = func(string) bool { return true }
	for name, confined := range map[string]bool{"bo": true, "cy": false} {
		_, _, err := kept.PutObject(v1alpha1.KindBot, name, []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
			`"metadata":{"name":"`+name+`"},"spec":{"persona":{"role":"Helper"},`+
			`"agent":{"harness":"claude-code","confined":`+strconv.FormatBool(confined)+`},`+
			`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
		require.NoError(t, err)
		held, ok, err := kept.AccessBot(name)
		require.NoError(t, err)
		require.True(t, ok)

		assert.Equal(t, !confined, held.Unisolated, name)
	}
}

func TestMessageEnvironment_ABotWithNoSandboxRunsNoMessageForOneAlone_MSG17(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	giveBoth(t, kept)

	endsForNoSandbox(t, kept)
}

func TestWatchIsolation_ReportsAChangeOnceAsItIsTurnedOffAndOn(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	entry := kept.opts.Unisolates
	off := false
	kept.opts.Unisolates = func(uid string) bool { return off && entry(uid) }
	watch := func() int {
		kept.mu.Lock()
		defer kept.mu.Unlock()
		before := kept.seq
		kept.watchIsolationLocked()
		return int(kept.seq - before) //nolint:gosec // a few changes
	}
	require.Zero(t, watch())

	off = true
	assert.Positive(t, watch())
	assert.Zero(t, watch(), "nothing turned since")

	off = false
	assert.Positive(t, watch())
}
