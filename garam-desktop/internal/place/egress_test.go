package place_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func hostsOf(bot v1alpha1.Bot) []string {
	hosts := []string{}
	for _, e := range bot.Spec.Permissions.Egress {
		hosts = append(hosts, e.Host)
	}
	return hosts
}

func TestNarrowEgress_DeclaresTheHostsNotDeniedAndRestoresThemWhenAllowed(t *testing.T) {
	serve(t)
	client := place.New(nil)
	s := settings("Reviewer")
	s.Environment.Internet = []string{"github.com", "paste.example"}
	_, err := client.CreateBot(t.Context(), "mira", s)
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"paste.example"}))

	narrowed := rawBot(t, "mira")
	assert.Equal(t, []string{"github.com"}, hostsOf(narrowed), "the daemon is declared what the organization allows")
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com", "paste.example"}, described.Settings.Environment.Internet,
		"the form still shows what the owner declared")

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))

	restored := rawBot(t, "mira")
	assert.Equal(t, []string{"github.com", "paste.example"}, hostsOf(restored))
	assert.Contains(t, restored.Annotations, place.AnnotationDeclaredEgress, "the bot stays one an organization governs")
}

func TestNarrowEgress_DenyingEveryHostDeclaresNone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"github.com"}))

	assert.Empty(t, hostsOf(rawBot(t, "mira")), "a Bot that declares no egress has no network")
}

func TestNarrowEgress_LeavesABotThatDeclaresWhatItWouldBeGivenAlone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"other.example"}))
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"other.example"}))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, before.Revision, after.Revision, "nothing is replaced, so the Bot is not restarted")
}

func TestUpdateBot_KeepsANarrowedBotNarrowedAndASavedHostWaits(t *testing.T) {
	serve(t)
	client := place.New(nil)
	s := settings("Reviewer")
	s.Environment.Internet = []string{"github.com", "paste.example"}
	_, err := client.CreateBot(t.Context(), "mira", s)
	require.NoError(t, err)
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"paste.example"}))
	next := settings("Reviewer")
	next.Environment.Internet = []string{"github.com", "paste.example", "example.com"}

	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	got := rawBot(t, "mira")
	assert.Equal(t, []string{"github.com"}, hostsOf(got), "neither the denied host nor the new one is declared by a save")
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, next.Environment.Internet, described.Settings.Environment.Internet, "the form shows what the owner saved")

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"paste.example"}))
	assert.Equal(t, []string{"github.com", "example.com"}, hostsOf(rawBot(t, "mira")), "the next narrowing declares the new host")
}

func TestUpdateBot_LeavesABotNeverNarrowedAsTheOwnerSavedIt(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	next := settings("Reviewer")
	next.Environment.Internet = []string{"example.com"}

	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	got := rawBot(t, "mira")
	assert.Equal(t, []string{"example.com"}, hostsOf(got))
	assert.NotContains(t, got.Annotations, place.AnnotationDeclaredEgress)
}

// withScreenTargets writes the Bot name's screen targets as the daemon
// would be given them by a writer of interface 1 release 0.16.0.
func withScreenTargets(t *testing.T, client *place.Client, name string, targets ...declared.ScreenTarget) {
	t.Helper()
	bot := rawBot(t, name)
	bot.Spec.ScreenTargets = targets
	described, err := client.Describe(t.Context(), name)
	require.NoError(t, err)
	_, err = client.Replace(t.Context(), place.OfBot(bot), described.Revision)
	require.NoError(t, err)
}

func screenHosts(bot v1alpha1.Bot, kind string) []string {
	hosts := []string{}
	for _, tg := range bot.Spec.ScreenTargets {
		if tg.Kind == kind {
			for _, h := range tg.Hosts {
				hosts = append(hosts, h.Host)
			}
		}
	}
	return hosts
}

func TestNarrowScreenTargets_DeclaresTheHostsNotDeniedAndRestoresThemWhenAllowed(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{
		Kind: declared.ScreenBrowser, Enabled: true,
		Hosts: []declared.EgressPermission{{Host: "news.example"}, {Host: "ads.example"}},
	})

	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"news.example", "ads.example"}, described.ScreenHosts)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"ads.example"}))

	narrowed := rawBot(t, "mira")
	assert.Equal(t, []string{"news.example"}, screenHosts(narrowed, "browser"), "the daemon is declared what the organization allows")
	assert.Contains(t, narrowed.Annotations, place.AnnotationDeclaredScreenEgress)
	described, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"news.example", "ads.example"}, described.ScreenHosts, "the owner's hosts are kept")

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))

	assert.Equal(t, []string{"news.example", "ads.example"}, screenHosts(rawBot(t, "mira"), "browser"))
}

func TestNarrowScreenTargets_DenyingEveryHostDeclaresNoneAndTheWorkspaceIsNarrowedToo(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{
		Kind: declared.ScreenDesktop, Placement: declared.ScreenVirtual, Enabled: true,
		Hosts: []declared.EgressPermission{{Host: "news.example"}},
	})

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"news.example", "github.com"}))

	bot := rawBot(t, "mira")
	assert.Empty(t, screenHosts(bot, "desktop"), "a target with no host reaches none")
	assert.Empty(t, hostsOf(bot))
	assert.Equal(t, declared.ScreenVirtual, bot.Spec.ScreenTargets[0].Placement, "the target itself is kept")
}

func TestNarrowScreenTargets_LeavesABotThatDeclaresWhatItWouldBeGivenAlone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{
		Kind: declared.ScreenBrowser, Enabled: true, Hosts: []declared.EgressPermission{{Host: "news.example"}},
	})
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"ads.example"}))
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"ads.example"}))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, before.Revision, after.Revision, "nothing is replaced, so the Bot is not restarted")
}

func TestNarrowScreenTargets_ABotWithNoTargetGainsNoRecordOfThem(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))

	assert.NotContains(t, rawBot(t, "mira").Annotations, place.AnnotationDeclaredScreenEgress)
}

// withScreenRecord replaces the record of the owner's screen hosts with raw, as a hand that edits the
// Bot would leave it.
func withScreenRecord(t *testing.T, client *place.Client, name, raw string) {
	t.Helper()
	bot := rawBot(t, name)
	bot.Annotations[place.AnnotationDeclaredScreenEgress] = raw
	described, err := client.Describe(t.Context(), name)
	require.NoError(t, err)
	_, err = client.Replace(t.Context(), place.OfBot(bot), described.Revision)
	require.NoError(t, err)
}

func narrowedBrowser(t *testing.T, client *place.Client, hosts ...string) {
	t.Helper()
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	var declaredHosts []declared.EgressPermission
	for _, h := range hosts {
		declaredHosts = append(declaredHosts, declared.EgressPermission{Host: h})
	}
	withScreenTargets(t, client, "mira", declared.ScreenTarget{Kind: declared.ScreenBrowser, Enabled: true, Hosts: declaredHosts})
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"ads.example"}))
}

func TestNarrowScreenTargets_ARecordIsFollowedOnlyForHostsTheTargetStillDeclares(t *testing.T) {
	serve(t)
	client := place.New(nil)
	narrowedBrowser(t, client, "news.example", "ads.example")
	// The owner edited the spec by hand, adding a host and removing none: the record is stale.
	bot := rawBot(t, "mira")
	bot.Spec.ScreenTargets[0].Hosts = append(bot.Spec.ScreenTargets[0].Hosts, declared.EgressPermission{Host: "added.example"})
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	_, err = client.Replace(t.Context(), place.OfBot(bot), described.Revision)
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"ads.example"}))

	assert.Equal(t, []string{"news.example", "added.example"}, screenHosts(rawBot(t, "mira"), "browser"),
		"the host written by hand is kept, and the stale record does not bring ads.example back")
}

func TestNarrowScreenTargets_ATamperedRecordDeclaresNoHostTheDeclarationRefuses(t *testing.T) {
	serve(t)
	client := place.New(nil)
	narrowedBrowser(t, client, "news.example", "ads.example")
	withScreenRecord(t, client, "mira", `{"browser":["news.example","*","10.0.0.1","UPPER.example","news.example"]}`)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))

	assert.Equal(t, []string{"news.example"}, screenHosts(rawBot(t, "mira"), "browser"),
		"a star, an IP literal, an upper-case name and a repeat are dropped from what the record restores")
}

func TestNarrowScreenTargets_AnUnreadableRecordIsTheSpecsHostsAndARecordOfAnotherTargetIsDropped(t *testing.T) {
	serve(t)
	client := place.New(nil)
	narrowedBrowser(t, client, "news.example", "ads.example")
	withScreenRecord(t, client, "mira", `not json`)
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))
	assert.Equal(t, []string{"news.example"}, screenHosts(rawBot(t, "mira"), "browser"), "the spec's hosts are the owner's")

	withScreenRecord(t, client, "mira", `{"desktop/virtual":["gone.example"],"browser":["news.example"]}`)
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"other.example"}))
	assert.NotContains(t, rawBot(t, "mira").Annotations[place.AnnotationDeclaredScreenEgress], "gone.example",
		"a target the Bot no longer names is not kept")
}

func screenState(t *testing.T, name string) string {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", v1alpha1.SocketPath())
		},
	}}
	response, err := client.Get("http://daemon" + v1alpha1.Prefix + "/objects/Bot/" + name + "/screen")
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode, string(body))
	var list v1alpha1.ScreenTargets
	require.NoError(t, json.Unmarshal(body, &list))
	require.Len(t, list.Targets, 1)
	return list.Targets[0].State
}

func TestForbidToolCalls_WritesTheAnnotationTheDaemonReadsAndRemovesItWhenAllowed(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{Kind: declared.ScreenBrowser, Enabled: true, Hosts: []declared.EgressPermission{{Host: "github.com"}}})
	require.Equal(t, v1alpha1.ScreenReady, screenState(t, "mira"), "control: before the organization forbids it")

	require.NoError(t, client.ForbidToolCalls(t.Context(), "mira", []string{"screen-browser", "mail", "mail"}))

	assert.Equal(t, v1alpha1.ScreenStopped, screenState(t, "mira"), "the daemon reads the forbid at its next call")
	assert.Equal(t, "mail,screen-browser", rawBot(t, "mira").Annotations[v1alpha1.ForbidAnnotation])

	require.NoError(t, client.ForbidToolCalls(t.Context(), "mira", []string{"mail", "screen-browser"}), "the same list again")
	require.NoError(t, client.ForbidToolCalls(t.Context(), "mira", nil))

	assert.Equal(t, v1alpha1.ScreenReady, screenState(t, "mira"), "allowed again")
	assert.NotContains(t, rawBot(t, "mira").Annotations, v1alpha1.ForbidAnnotation)
}

func TestUpdateBot_WritesTheBrowserTargetsHostsAndLeavesTheScreenAloneWhereTheFormHasNone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Nil(t, described.Settings.Screen, "a Bot that declares no browser target")

	next := settings("Reviewer")
	next.Screen = &place.ScreenSetting{Enabled: true, Hosts: []string{"news.example"}}
	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	assert.Equal(t, []string{"news.example"}, screenHosts(rawBot(t, "mira"), "browser"))
	described, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, &place.ScreenSetting{Enabled: true, Hosts: []string{"news.example"}}, described.Settings.Screen)

	// A form that carries no screen entry is not one that turns the target off.
	require.NoError(t, client.UpdateBot(t.Context(), "mira", settings("Lead")))
	assert.Equal(t, []string{"news.example"}, screenHosts(rawBot(t, "mira"), "browser"))
	assert.True(t, rawBot(t, "mira").Spec.ScreenTargets[0].Enabled)

	off := settings("Lead")
	off.Screen = &place.ScreenSetting{Enabled: false, Hosts: []string{"news.example"}}
	require.NoError(t, client.UpdateBot(t.Context(), "mira", off))
	assert.False(t, rawBot(t, "mira").Spec.ScreenTargets[0].Enabled)
}

func TestUpdateBot_ARefusedHostOfTheBrowserTargetIsInvalidAndWritesNothing(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)

	for _, host := range []string{"*", "127.0.0.1", "https://news.example", "news example", "a..b"} {
		next := settings("Reviewer")
		next.Screen = &place.ScreenSetting{Enabled: true, Hosts: []string{host}}
		require.ErrorIs(t, client.UpdateBot(t.Context(), "mira", next), place.ErrInvalid, host)
	}
	assert.Empty(t, rawBot(t, "mira").Spec.ScreenTargets)
}

func TestUpdateBot_ASaveKeepsANarrowedBrowserTargetNarrowed(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{
		Kind: declared.ScreenBrowser, Enabled: true,
		Hosts: []declared.EgressPermission{{Host: "news.example"}, {Host: "ads.example"}},
	})
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"ads.example"}))

	next := settings("Reviewer")
	next.Screen = &place.ScreenSetting{Enabled: true, Hosts: []string{"news.example", "ads.example", "new.example"}}
	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	saved := rawBot(t, "mira")
	assert.Equal(t, []string{"news.example"}, screenHosts(saved, "browser"), "the denied host stays out and the added host waits for its decision")
	assert.Contains(t, saved.Annotations, place.AnnotationDeclaredScreenEgress)
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"news.example", "ads.example", "new.example"}, described.Settings.Screen.Hosts, "the form shows the owner's hosts")

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))
	assert.Equal(t, []string{"news.example", "ads.example", "new.example"}, screenHosts(rawBot(t, "mira"), "browser"), "the next narrowing declares the added host")
}

func TestUnnarrow_DeclaresTheOwnersHostsAgainAndDropsTheRecordsOfTheNarrowing(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{Kind: declared.ScreenBrowser, Enabled: true, Hosts: []declared.EgressPermission{{Host: "github.com"}}})
	before := rawBot(t, "mira")
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"github.com", "api.anthropic.com"}))

	require.NoError(t, client.Unnarrow(t.Context(), "mira"))

	after := rawBot(t, "mira")
	assert.ElementsMatch(t, before.Spec.Permissions.Egress, after.Spec.Permissions.Egress)
	assert.Equal(t, before.Spec.ScreenTargets, after.Spec.ScreenTargets)
	assert.NotContains(t, after.Annotations, place.AnnotationDeclaredEgress)
	assert.NotContains(t, after.Annotations, place.AnnotationDeclaredScreenEgress)
	require.NoError(t, client.Unnarrow(t.Context(), "mira"), "a Bot with no record is left alone")
}

func TestHalt_StopsABotAndLeavesAStoppedOneStopped(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)

	require.NoError(t, client.Halt(t.Context(), "mira"))
	require.NoError(t, client.Halt(t.Context(), "mira"))

	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, described.Stopped)
	require.ErrorIs(t, client.Halt(t.Context(), "nobody"), place.ErrNotFound)
}

func TestHalt_LeavesABotStoppedThatANarrowingUnderWayWouldStartAgain(t *testing.T) {
	daemon := serveOwned(t)
	waiting := make(chan struct{})
	var once sync.Once
	client := place.New(func(ctx context.Context, d time.Duration) error {
		once.Do(func() { close(waiting) })
		return place.ClockSleep(ctx, time.Millisecond)
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	narrowed := make(chan error, 1)
	go func() { narrowed <- client.NarrowEgress(t.Context(), "mira", []string{"github.com"}) }()
	<-waiting

	require.NoError(t, client.Halt(t.Context(), "mira"))

	require.NoError(t, <-narrowed, "the narrowing is written")
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, described.Stopped, "and the Bot does not run on")
}
