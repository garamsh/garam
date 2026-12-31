package daemon

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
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
	putBot(t, kept, "ada", "", `"harness":"claude-code","auth":"apiKey"`, "")
	return s, place, provider, kept
}

// putBot puts the Bot name, with more of its metadata, its agent and more of its spec.
func putBot(t *testing.T, kept *service, name, meta, agent, spec string) {
	t.Helper()
	_, _, err := kept.PutObject(v1alpha1.KindBot, name, []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"`+name+`"`+meta+`},"spec":{"persona":{"role":"Helper"},"agent":{`+agent+`},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]`+spec+`}}`), Precondition{})
	require.NoError(t, err)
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
		putBot(t, kept, "ada", meta, agent, "")
	}
	const claude = `"harness":"claude-code","auth":"apiKey"`
	cases := map[string]func(t *testing.T, kept *service){
		"nothing was turned off at this PC": func(_ *testing.T, kept *service) {
			kept.opts.Unisolates = func(string) bool { return false }
		},
		"a place that reads no entry": func(_ *testing.T, kept *service) { kept.opts.Unisolates = nil },
		"developer mode":              func(_ *testing.T, kept *service) { kept.opts.UnsandboxedProvider = "other" },
		"a Bot on a login, where no account is kept": func(t *testing.T, kept *service) {
			bot(t, kept, "", `"harness":"claude-code","auth":"subscription"`)
		},
		"a Bot that may run on a login, where no account is kept": func(t *testing.T, kept *service) { bot(t, kept, "", `"harness":"claude-code"`) },
		"a Bot that requires a sandbox": func(t *testing.T, kept *service) {
			bot(t, kept, `,"annotations":{"`+v1alpha1.SandboxAnnotation+`":"true"}`, claude)
		},
		"another harness": func(t *testing.T, kept *service) {
			kept.opts.WorkspaceProviders["container"]["codex"] = "registry.example/codex@sha256:0000"
			bot(t, kept, "", `"harness":"codex","auth":"apiKey"`)
		},
		"a workspace at another provider": func(_ *testing.T, kept *service) { kept.opts.HostProvider = "host" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			_, place, _, kept := turnedOff(t)
			require.True(t, kept.Unisolated(place.uid), "control")

			change(t, kept)

			assert.False(t, kept.Unisolated(place.uid))
			entry, err := kept.Object(v1alpha1.KindBot, "ada")
			require.NoError(t, err)
			assert.Equal(t, name == "nothing was turned off at this PC", entry.Unisolatable,
				"only an owner who has not turned it off leaves the Bot one that could run so")
		})
	}
}

// A Bot is made confined or not, so this one is made apart from ada.
func TestUnisolated_AConfinedBotStaysIsolated(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	kept.opts.Unisolates = func(string) bool { return true }
	for name, confined := range map[string]bool{"bo": true, "cy": false} {
		putBot(t, kept, name, "", `"harness":"claude-code","auth":"apiKey","confined":`+strconv.FormatBool(confined), "")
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
	watch() // what was said before the watch began
	require.Zero(t, watch())

	off = true
	assert.Positive(t, watch())
	assert.Zero(t, watch(), "nothing turned since")

	off = false
	assert.Positive(t, watch())
}

func TestUnisolated_ShowsOnTheBotsEntryAndOnThePlace(t *testing.T) {
	_, _, _, kept := turnedOff(t)

	entry, err := kept.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	assert.True(t, entry.Unisolated)
	assert.True(t, entry.Unisolatable)
	assert.True(t, kept.Place().DeveloperMode)

	kept.opts.Unisolates = func(string) bool { return false }
	entry, err = kept.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	assert.False(t, entry.Unisolated, "control")
	assert.True(t, entry.Unisolatable, "before its owner turned it off")
	assert.False(t, kept.Place().DeveloperMode, "control")
}

// The choice outlives what it takes effect on, and the entry says so until it is taken back.
func TestUnisolated_TheEntrySaysTheChoiceIsKeptThoughItNoLongerTakesEffect(t *testing.T) {
	_, place, _, kept := turnedOff(t)
	entryOf := func() v1alpha1.Entry {
		entry, err := kept.Object(v1alpha1.KindBot, "ada")
		require.NoError(t, err)
		return entry
	}
	require.True(t, entryOf().IsolationOff, "control")

	putBot(t, kept, "ada", "", `"harness":"codex","auth":"apiKey"`, "")

	require.False(t, kept.Unisolated(place.uid), "control: it takes no effect")
	assert.False(t, entryOf().Unisolatable)
	assert.True(t, entryOf().IsolationOff)

	kept.opts.Unisolates = func(string) bool { return false }
	assert.False(t, entryOf().IsolationOff, "taken back")
}

// opened is a provider with a run of each Bot it names.
type opened []string

func (o opened) RunsOpen(uid string) bool { return slices.Contains(o, uid) }

func (o opened) AnyRunsOpen() bool { return len(o) > 0 }

func TestMessageEnvironment_ARunThatStillGoesOnWithNoSandboxTakesNoMessageForOneAlone(t *testing.T) {
	_, place, _, kept := turnedOff(t)
	kept.opts.Unisolates = func(string) bool { return false }
	kept.SetOpenRuns([]OpenRuns{opened{place.uid}})
	giveBoth(t, kept)

	endsForNoSandbox(t, kept)
}

// Its network is the PC's, so a host it declares is neither resolved nor written, and none is waited for.
func TestUnisolated_WritesNoEgressRuleForTheHostsItsBotDeclares(t *testing.T) {
	s, place, _, kept := turnedOff(t)
	provider := workspacefake.New(workspace.Capabilities{Labels: true, Egress: true})
	s.providers["container"].Provider = provider
	kept.opts.EgressResolver = resolveEgressHost
	putBot(t, kept, "ada", "", `"harness":"claude-code","auth":"apiKey"`, `,"permissions":{"egress":[{"host":"unknown.example"}]}`)

	acquired(t, s, place, newKey(t))

	all, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Empty(t, all[0].Spec.Egress)
}

func TestUnisolated_AnEntrySaysSoUntilWhatRanSoHasEndedAndWhenThatChanged_OBJ12(t *testing.T) {
	_, place, _, kept := turnedOff(t)
	// Later than what the daemon has said by now.
	at := time.Now().Add(time.Hour).UTC().Round(0)
	kept.opts.Now = func() time.Time { return at }
	says := func(svc Service) (bool, time.Time) {
		t.Helper()
		entry, err := svc.Object(v1alpha1.KindBot, "ada")
		require.NoError(t, err)
		require.NotNil(t, entry.IsolationChangedAt)
		assert.Equal(t, entry.Unisolated, svc.Place().DeveloperMode, "the place says what its Bot's entry does")
		return entry.Unisolated, *entry.IsolationChangedAt
	}
	unisolated, first := says(kept)
	require.True(t, unisolated)

	// Isolation is turned on again while a run with no sandbox goes on.
	kept.SetOpenRuns([]OpenRuns{opened{place.uid}})
	kept.opts.Unisolates = func(string) bool { return false }
	at = at.Add(time.Minute)
	unisolated, changed := says(kept)
	assert.True(t, unisolated, "the run has not ended")
	assert.Equal(t, first, changed)

	kept.SetOpenRuns(nil)
	at = at.Add(time.Minute)
	unisolated, changed = says(kept)
	assert.False(t, unisolated)
	assert.Equal(t, at, changed)

	again, err := NewService(kept.opts)
	require.NoError(t, err)
	at = at.Add(time.Minute)
	unisolated, changed = says(again)
	assert.False(t, unisolated)
	assert.Equal(t, at.Add(-time.Minute), changed, "kept over a restart")
}

// saidOfAda is what ada's entry says of its isolation, and when that last changed, zero where it never did.
func saidOfAda(t *testing.T, svc Service) (bool, time.Time) {
	t.Helper()
	entry, err := svc.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	if entry.IsolationChangedAt == nil {
		return entry.Unisolated, time.Time{}
	}
	return entry.Unisolated, *entry.IsolationChangedAt
}

// seen looks at the Bots' isolation as the daemon does of itself, and answers how many changes it reported.
func seen(kept *service) int {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	before := kept.seq
	kept.watchIsolationLocked()
	return int(kept.seq - before) //nolint:gosec // a few changes
}

func TestUnisolated_DeveloperModeSaysItOfThePlaceAndOfNoBot_OBJ12(t *testing.T) {
	_, place, _, kept := turnedOff(t)
	kept.opts.UnsandboxedProvider = "other"
	kept.SetOpenRuns([]OpenRuns{opened{place.uid}})

	unisolated, _ := saidOfAda(t, kept)

	assert.False(t, unisolated)
	assert.True(t, kept.Place().DeveloperMode)
}

func TestUnisolated_ADeveloperModeThatStartedOrEndedChangesEveryBot_OBJ12(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	kept.opts.Unisolates = func(string) bool { return false }
	_, before := saidOfAda(t, kept)

	kept.opts.UnsandboxedProvider = "other"
	in, err := NewService(kept.opts)
	require.NoError(t, err)
	_, during := saidOfAda(t, in)
	assert.True(t, during.After(before), "started: %s, before it %s", during, before)

	again, err := NewService(kept.opts)
	require.NoError(t, err)
	_, still := saidOfAda(t, again)
	assert.Equal(t, during, still, "a restart in it changes nothing")

	kept.opts.UnsandboxedProvider = ""
	out, err := NewService(kept.opts)
	require.NoError(t, err)
	unisolated, ended := saidOfAda(t, out)
	assert.False(t, unisolated)
	assert.True(t, ended.After(during), "ended: %s, in it %s", ended, during)
}

func TestUnisolated_NoRunIsTakenToHaveEndedUntilTheRunsCanBeAsked_OBJ12(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	unisolated, changed := saidOfAda(t, kept)
	require.True(t, unisolated)
	kept.opts.Unisolates = func(string) bool { return false }
	kept.opts.OpenRunsNamedLater = true

	again, err := NewService(kept.opts)
	require.NoError(t, err)

	unisolated, at := saidOfAda(t, again)
	assert.True(t, unisolated)
	assert.True(t, changed.Equal(at), "%s, %s", changed, at)

	again.SetOpenRuns(nil)
	unisolated, _ = saidOfAda(t, again)
	assert.False(t, unisolated)
}

func TestUnisolated_ThePlaceSaysSoWhileARunOfABotItHoldsNoMoreGoesOn_PLACE2(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	kept.opts.Unisolates = func(string) bool { return false }
	require.False(t, kept.Place().DeveloperMode, "control")
	seen(kept)
	require.Zero(t, seen(kept))

	kept.SetOpenRuns([]OpenRuns{opened{"the identity of a deleted Bot"}})

	assert.True(t, kept.Place().DeveloperMode)
	assert.Positive(t, seen(kept), "the place's change is reported")
}

func TestWatchIsolation_ReportsAChangeTurnedBackBetweenTwoLooks(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	entry := kept.opts.Unisolates
	saidOfAda(t, kept)
	seen(kept)
	require.Zero(t, seen(kept))

	kept.opts.Unisolates = func(string) bool { return false }
	saidOfAda(t, kept)
	kept.opts.Unisolates = entry
	saidOfAda(t, kept)

	assert.Positive(t, seen(kept))
}

func TestUnisolated_AChangeIsLaterThanTheOneBeforeWhereTheClockWasSetBack_OBJ12(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	_, first := saidOfAda(t, kept)
	kept.opts.Now = func() time.Time { return first.Add(-time.Hour) }

	kept.opts.Unisolates = func(string) bool { return false }
	_, second := saidOfAda(t, kept)

	assert.True(t, second.After(first), "%s, %s", second, first)
}

func TestUnisolated_AChangeThatCouldNotBeKeptIsKeptAtTheNextLook_OBJ12(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	saidOfAda(t, kept)
	dir := kept.opts.StateDir
	kept.opts.StateDir = filepath.Join(dir, "missing", "below")
	kept.opts.Unisolates = func(string) bool { return false }
	_, changed := saidOfAda(t, kept)

	kept.opts.StateDir = dir
	seen(kept)

	again, err := NewService(kept.opts)
	require.NoError(t, err)
	_, at := saidOfAda(t, again)
	assert.True(t, changed.Equal(at), "%s, %s", changed, at)
}

func TestUnisolated_WhatTheAccessServerIsAnsweredIsSaidOfTheBot_OBJ12(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	kept.mu.Lock()
	delete(kept.said, "ada")
	kept.mu.Unlock()

	_, _, err := kept.AccessBot("ada")
	require.NoError(t, err)

	kept.mu.Lock()
	defer kept.mu.Unlock()
	assert.True(t, kept.said["ada"].Unisolated)
}
