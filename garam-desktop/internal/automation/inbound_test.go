package automation_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
)

// outsideGaram is garam's webhooks as maps. It keeps listing a request
// that was taken, so that one sent twice shows.
type outsideGaram struct {
	hooks    map[string]string
	requests []automation.Request
	// lost drops a request as it is taken and answers no.
	lost    bool
	taken   []string
	deleted []string

	signedOut, listing, taking, deleting error
	// onTake runs as a request is taken.
	onTake func()
}

func (g *outsideGaram) SignedIn(context.Context) error { return g.signedOut }

func (g *outsideGaram) Hooks(context.Context) (map[string]automation.Hook, error) {
	out := map[string]automation.Hook{}
	for id, bot := range g.hooks {
		out[id] = automation.Hook{Address: "https://garam.test/v1/webhooks/" + id, Bot: bot}
	}
	return out, g.listing
}

func (g *outsideGaram) Put(_ context.Context, id, bot string) (string, string, error) {
	secret := ""
	if _, held := g.hooks[id]; !held {
		secret = "the-signing-secret"
	}
	g.hooks[id] = bot
	return "https://garam.test/v1/webhooks/" + id, secret, nil
}

func (g *outsideGaram) ReplaceSecret(context.Context, string) (string, error) {
	return "the-next-secret", nil
}

func (g *outsideGaram) Delete(_ context.Context, id string) error {
	if g.deleting != nil {
		return g.deleting
	}
	g.deleted = append(g.deleted, id)
	delete(g.hooks, id)
	return nil
}

func (g *outsideGaram) Requests(context.Context) ([]automation.Request, error) {
	return slices.Clone(g.requests), g.listing
}

func (g *outsideGaram) Take(_ context.Context, id string) error {
	if g.onTake != nil {
		g.onTake()
	}
	if g.taking != nil {
		return g.taking
	}
	g.taken = append(g.taken, id)
	if g.lost {
		g.requests = slices.DeleteFunc(g.requests, func(r automation.Request) bool { return r.ID == id })
		return errors.New("the answer was lost")
	}
	return nil
}

// standing is what a bot cannot do confined, and the requests it has not
// ended.
type standing struct {
	reason string
	err    error
	busy   bool
}

func (s *standing) Unable(context.Context, string) (string, error) { return s.reason, s.err }

func (s *standing) Record(_ context.Context, bot string) (string, error) {
	return "grn:/iam/bot/" + bot, nil
}

func (s *standing) Requested(context.Context, string) (bool, error) { return s.busy, nil }

// inbound is a hub with requests from outside connected.
type inbound struct {
	*hub
	garam *outsideGaram
	bot   *standing
}

func newInbound(t *testing.T) inbound {
	t.Helper()
	in := inbound{hub: newHub(t), garam: &outsideGaram{hooks: map[string]string{}}, bot: &standing{}}
	in.connect()
	return in
}

func (in inbound) connect() {
	in.Connect(automation.Outside{PC: "pc-1", Webhooks: in.garam, Owners: in.bot, Tasks: in.bot})
}

// restart closes the app and starts it again.
func (in inbound) restart() {
	in.open()
	in.connect()
}

func webhookDraft() automation.Draft {
	return automation.Draft{
		Spec: automation.Spec{
			Bot: "mira", Webhook: true, On: true, Allow: automation.Allow{Outputs: []string{"mail"}},
		},
		Instruction: "Sort it.",
	}
}

// hooked is a webhook automation made at garam, with no purge left to
// do.
func (in inbound) hooked() automation.Resource {
	in.t.Helper()
	a, err := in.Create(context.Background(), webhookDraft())
	require.NoError(in.t, err)
	_, err = in.Hook(context.Background(), a.ID)
	require.NoError(in.t, err)
	in.fetch()
	return a
}

func (in inbound) request(a automation.Resource) {
	in.garam.requests = []automation.Request{{
		ID: "r-1", Automation: a.ID, Event: "push", Body: "the pushed words", ReceivedAt: in.clock.now,
	}}
}

func (in inbound) fetch() bool {
	in.t.Helper()
	waits, err := in.Fetch(context.Background())
	require.NoError(in.t, err)
	return waits
}

func (in inbound) status(id string) automation.Status {
	in.t.Helper()
	a, err := in.Get(context.Background(), id)
	require.NoError(in.t, err)
	return a.Status
}

// addBot makes another bot of the owner's, run on a key.
func (in inbound) addBot(name string) error {
	in.engines.apiKey[name] = true
	return sqlite.New(in.db).Add(context.Background(), participant.Participant{
		ID: name, Kind: participant.KindBot, Name: name,
	})
}

// files is everything the automations' folder holds.
func (in inbound) files() string {
	in.t.Helper()
	all, err := os.ReadDir(in.dir)
	require.NoError(in.t, err)
	out := ""
	for _, e := range all {
		data, err := os.ReadFile(filepath.Join(in.dir, e.Name()))
		require.NoError(in.t, err)
		out += string(data)
	}
	return out
}

func TestWebhook_TakesTheSchedulesPlaceAndAllowsOutputsAloneForABotOfNoOrganization(t *testing.T) {
	daily := automation.Schedule{Every: automation.EveryDay, At: "09:00"}
	for name, c := range map[string]struct {
		change     func(*automation.Draft)
		registered bool
		unread     error
		want       error
	}{
		"both":                  {change: func(d *automation.Draft) { d.Spec.Schedule = &daily }, want: automation.ErrSchedule},
		"neither":               {change: func(d *automation.Draft) { d.Spec.Webhook = false }, want: automation.ErrSchedule},
		"a tool by name":        {change: func(d *automation.Draft) { d.Spec.Allow.Tools = []string{"list_inbox"} }, want: automation.ErrAllow},
		"every tool":            {change: func(d *automation.Draft) { d.Spec.Allow.All = true }, want: automation.ErrAllow},
		"an organization's bot": {registered: true, want: automation.ErrWebhookBot},
		"registration unread":   {unread: os.ErrDeadlineExceeded, want: os.ErrDeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			h.registered, h.unread = map[string]bool{"mira": c.registered}, c.unread
			d := webhookDraft()
			if c.change != nil {
				c.change(&d)
			}
			_, err := h.Create(context.Background(), d)
			assert.ErrorIs(t, err, c.want)
		})
	}
}

func TestWebhook_ARequestIsSentAsTheOwnersFiringWithTheRequestBesideTheirWords(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)

	assert.False(t, in.fetch())

	assert.Equal(t, []message.Draft{{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "Sort it.", Automation: a.ID,
		Outside: "X-GitHub-Event: push\n\nthe pushed words",
	}}, in.sender.sent)
	assert.Equal(t, []string{"r-1"}, in.garam.taken)
	assert.NotNil(t, in.status(a.ID).LastFiredAt)
	assert.NotContains(t, in.files(), "the pushed words")

	// garam still lists it: it is taken again and not sent again.
	in.restart()
	in.fetch()
	assert.Len(t, in.sender.sent, 1)
	assert.Equal(t, []string{"r-1", "r-1"}, in.garam.taken)
}

// garam drops a request's body as it is taken, so it is sent first.
func TestWebhook_ARequestIsSentOnceWhereTheAnswerToTakingItIsLost(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.garam.lost = true

	_, err := in.Fetch(context.Background())
	require.Error(t, err)
	in.garam.lost = false
	in.fetch()

	assert.Len(t, in.sender.sent, 1)
}

func TestWebhook_ARequestIsSentOnceWhereTheAppStopsAsItIsTaken(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.garam.onTake = func() { panic("the app stops") }
	assert.Panics(t, func() { _, _ = in.Fetch(context.Background()) })

	in.garam.onTake = nil
	in.restart()
	in.fetch()

	assert.Len(t, in.sender.sent, 1)
	assert.Equal(t, []string{"r-1"}, in.garam.taken)
}

func TestWebhook_ARequestThatCouldNotBeTakenIsTakenAgainAndNotSentAgain(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.garam.taking = errors.New("no network")
	_, err := in.Fetch(context.Background())
	require.Error(t, err)

	in.garam.taking = nil
	in.fetch()

	assert.Len(t, in.sender.sent, 1)
	assert.Equal(t, []string{"r-1"}, in.garam.taken)
}

func TestWebhook_ARequestThatCouldNotBeSentStaysAtGaramAndIsSentLater(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.sender.err = errors.New("the database is busy")
	_, err := in.Fetch(context.Background())
	require.Error(t, err)
	assert.Empty(t, in.garam.taken)

	in.sender.err, in.sender.sent = nil, nil
	in.fetch()

	assert.Len(t, in.sender.sent, 1)
}

func TestWebhook_ARequestTooLongForAMessageIsTakenAndSaidInTheStatus(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.sender.err = message.ErrBody

	in.fetch()

	assert.Equal(t, []string{"r-1"}, in.garam.taken)
	assert.Equal(t, message.ErrBody.Error(), in.status(a.ID).Error)
	assert.Nil(t, in.status(a.ID).LastFiredAt)
}

func TestWebhook_ARequestThatCameWhileItWasOffIsNotRun(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	d := webhookDraft()
	d.Spec.On = false
	_, err := in.Change(context.Background(), a.ID, d)
	require.NoError(t, err)
	in.request(a)
	in.clock.now = in.clock.now.Add(time.Hour)
	_, err = in.Change(context.Background(), a.ID, webhookDraft())
	require.NoError(t, err)

	in.fetch()

	assert.Equal(t, []string{"r-1"}, in.garam.taken)
	assert.Empty(t, in.sender.sent)
}

func TestWebhook_ATurnedOffAutomationTakesItsRequestAndSendsNothing(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	d := webhookDraft()
	d.Spec.On = false
	_, err := in.Change(context.Background(), a.ID, d)
	require.NoError(t, err)
	in.request(a)

	in.fetch()

	assert.Equal(t, []string{"r-1"}, in.garam.taken)
	assert.Empty(t, in.sender.sent)
}

func TestWebhook_ARequestWaitsAtGaramWhileItsBotCannotDoIt(t *testing.T) {
	for name, c := range map[string]struct {
		set  func(inbound)
		why  string
		fail bool
	}{
		"a subscription":    {set: func(in inbound) { in.engines.apiKey["mira"] = false }, why: automation.ReasonSubscription},
		"an errand reason":  {set: func(in inbound) { in.bot.reason = "paused" }, why: "paused"},
		"a request unended": {set: func(in inbound) { in.bot.busy = true }},
		"a reason unread":   {set: func(in inbound) { in.bot.err = errors.New("no daemon") }, fail: true},
	} {
		t.Run(name, func(t *testing.T) {
			in := newInbound(t)
			a := in.hooked()
			in.request(a)
			c.set(in)

			waits, err := in.Fetch(context.Background())

			assert.Equal(t, c.fail, err != nil, err)
			assert.Equal(t, !c.fail, waits)
			assert.Empty(t, in.garam.taken)
			assert.Empty(t, in.sender.sent)
			assert.Empty(t, in.garam.deleted)
			assert.Equal(t, c.why, in.status(a.ID).Waiting)

			in.engines.apiKey["mira"], in.bot.reason, in.bot.busy, in.bot.err = true, "", false, nil
			in.fetch()
			assert.Len(t, in.sender.sent, 1)
			assert.Empty(t, in.status(a.ID).Waiting)
		})
	}
}

func TestWebhook_ARequestWaitsWhileItsKeyDoesNotAllowTheBotsModelAndTheStatusSaysSo(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.engines.lacks = map[string]bool{"mira": true}

	assert.True(t, in.fetch())

	assert.Empty(t, in.sender.sent)
	assert.Empty(t, in.garam.taken)
	assert.Equal(t, automation.ReasonModel, in.status(a.ID).Waiting)
	assert.Equal(t, automation.ReasonModel, in.status(a.ID).Error)

	in.engines.lacks = nil
	in.fetch()
	assert.Len(t, in.sender.sent, 1)
	assert.Empty(t, in.status(a.ID).Error)
}

func TestWebhook_ARequestThatWaitedIsNotStartedOnceItsBotIsBackOnALogin(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.bot.busy = true
	require.True(t, in.fetch(), "control: it waits for its bot")

	in.engines.apiKey["mira"], in.bot.busy = false, false
	assert.True(t, in.fetch())

	assert.Empty(t, in.sender.sent)
	assert.Empty(t, in.garam.taken)
	assert.Equal(t, automation.ReasonSubscription, in.status(a.ID).Waiting)
	got, err := in.Get(context.Background(), a.ID)
	require.NoError(t, err)
	assert.True(t, got.Status.Held, "a webhook starts no bot on a login")
}

func TestWebhook_ABotNowInAnOrganizationLosesItsWebhookAndItsRequestIsNotTaken(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.registered = map[string]bool{"mira": true}

	in.fetch()

	assert.Empty(t, in.garam.taken)
	assert.Empty(t, in.sender.sent)
	assert.Equal(t, []string{a.ID}, in.garam.deleted)
	assert.Equal(t, automation.ReasonOrganization, in.status(a.ID).Waiting)
}

// ADR-0451 decision 11: a bot that runs with no sandbox has no webhook,
// and none is made for it.
func TestWebhook_ABotNowWithoutASandboxLosesItsWebhookAndNoneIsMade(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.unisolated = map[string]bool{"mira": true}

	in.fetch()

	assert.Empty(t, in.sender.sent)
	assert.Equal(t, []string{a.ID}, in.garam.deleted)
	assert.Equal(t, automation.ReasonUnisolated, in.status(a.ID).Waiting)
	why, err := in.Unusable(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, automation.ReasonUnisolated, why)
	_, err = in.Hook(t.Context(), a.ID)
	assert.ErrorIs(t, err, automation.ErrWebhookUnisolated)
}

// A PC in developer mode keeps its webhooks: the mode is turned off
// again, and an address once deleted cannot be had back.
func TestWebhook_DeveloperModeRefusesAndDeletesNothing(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.developer = true
	in.Purge()

	in.fetch()

	assert.Empty(t, in.sender.sent)
	assert.Empty(t, in.garam.deleted)
	assert.Empty(t, in.garam.taken)
	assert.Equal(t, automation.ReasonDeveloperMode, in.status(a.ID).Waiting)
	why, err := in.Unusable(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, automation.ReasonDeveloperMode, why)
	_, err = in.Hook(t.Context(), a.ID)
	assert.ErrorIs(t, err, automation.ErrWebhookDeveloperMode)

	in.developer = false
	in.fetch()

	assert.Len(t, in.sender.sent, 1, "what waited runs")
}

func TestWebhook_ABotWhoseIsolationCannotBeToldKeepsItsWebhook(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.untold = assert.AnError

	_, err := in.Fetch(t.Context())

	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, in.sender.sent)
	assert.Empty(t, in.garam.deleted)
	assert.Empty(t, in.garam.taken)
}

func TestWebhook_APurgeDeletesTheWebhookOfABotWithoutASandbox(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.unisolated = map[string]bool{"mira": true}
	in.Purge()

	in.fetch()

	assert.Equal(t, []string{a.ID}, in.garam.deleted)
}

func TestWebhook_WhyItWaitsIsSaidAnewAtEachLook(t *testing.T) {
	t.Run("out of the organization", func(t *testing.T) {
		in := newInbound(t)
		a := in.hooked()
		in.request(a)
		in.registered = map[string]bool{"mira": true}
		in.fetch()
		in.garam.requests, in.registered = nil, nil

		in.fetch()

		assert.Empty(t, in.status(a.ID).Waiting)
	})
	t.Run("another bot", func(t *testing.T) {
		in := newInbound(t)
		require.NoError(t, in.addBot("noor"))
		a := in.hooked()
		in.request(a)
		in.bot.reason = "paused"
		in.fetch()
		d := webhookDraft()
		d.Spec.Bot = "noor"

		changed, err := in.Change(context.Background(), a.ID, d)

		require.NoError(t, err)
		assert.Empty(t, changed.Status.Waiting)
	})
}

func TestWebhook_AnUnreadRegistrationNeitherTakesNorDeletes(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.unread = errors.New("the database is busy")

	_, err := in.Fetch(context.Background())

	require.Error(t, err)
	assert.Empty(t, in.garam.taken)
	assert.Empty(t, in.garam.deleted)
	assert.Empty(t, in.sender.sent)
}

// A new session's list may not show a webhook, so it is deleted by the
// automation's ID.
func TestWebhook_StartingAndSigningInDeleteTheWebhooksOfOrganizationsBotsThoughGaramListsNone(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.registered = map[string]bool{"mira": true}
	in.garam.hooks = map[string]string{}

	in.restart()
	in.fetch()
	assert.Equal(t, []string{a.ID}, in.garam.deleted)

	in.Purge()
	in.fetch()
	assert.Equal(t, []string{a.ID, a.ID}, in.garam.deleted)

	in.fetch()
	assert.Len(t, in.garam.deleted, 2)
}

func TestWebhook_ACopyOfAnotherPCsFolderDeletesNoneOfThatPCsWebhooks(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.registered = map[string]bool{"mira": true}

	in.Connect(automation.Outside{PC: "pc-2", Webhooks: in.garam, Owners: in.bot, Tasks: in.bot})
	in.fetch()

	assert.Empty(t, in.garam.deleted)
	assert.Equal(t, automation.ReasonOrganization, in.status(a.ID).Waiting)
}

func TestWebhook_ADeletionThatFailedIsDoneAtTheNextLook(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.registered = map[string]bool{"mira": true}
	in.garam.deleting = errors.New("no network")
	in.Purge()
	_, err := in.Fetch(context.Background())
	require.Error(t, err)

	in.garam.deleting = nil
	in.fetch()

	assert.Equal(t, []string{a.ID}, in.garam.deleted)
}

func TestWebhook_OnlyAFileThatIsGoneDeletesTheWebhook(t *testing.T) {
	t.Run("gone", func(t *testing.T) {
		in := newInbound(t)
		a := in.hooked()
		require.NoError(t, os.Remove(filepath.Join(in.dir, a.ID+".md")))
		in.request(a)
		assert.True(t, in.fetch())
		assert.Empty(t, in.garam.deleted, "a file is gone at one look as an editor saves it")
		in.fetch()
		assert.Equal(t, []string{a.ID}, in.garam.deleted)
		assert.Empty(t, in.sender.sent)
	})
	t.Run("unread", func(t *testing.T) {
		in := newInbound(t)
		a := in.hooked()
		require.NoError(t, os.WriteFile(filepath.Join(in.dir, a.ID+".md"), []byte("half a file"), 0o600))
		in.request(a)
		_, err := in.Fetch(context.Background())
		require.Error(t, err)
		assert.Empty(t, in.garam.deleted)
		assert.Empty(t, in.garam.taken)
	})
	t.Run("the folder unread", func(t *testing.T) {
		in := newInbound(t)
		a := in.hooked()
		require.NoError(t, os.RemoveAll(in.dir))
		require.NoError(t, os.WriteFile(in.dir, nil, 0o600))
		in.request(a)
		_, err := in.Fetch(context.Background())
		require.Error(t, err)
		assert.Empty(t, in.garam.deleted)
		assert.Empty(t, in.garam.taken)
	})
}

func TestWebhook_TheSecretIsAnsweredOnceAndKeptNowhere(t *testing.T) {
	in := newInbound(t)
	ctx := context.Background()
	a, err := in.Create(ctx, webhookDraft())
	require.NoError(t, err)

	first, err := in.Hook(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, "the-signing-secret", first.Secret)
	again, err := in.Hook(ctx, a.ID)
	require.NoError(t, err)
	assert.Empty(t, again.Secret)
	next, err := in.ReplaceSecret(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, "the-next-secret", next)

	all, err := in.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, first.Address, all[0].Status.Address)
	assert.NotContains(t, in.files(), "secret")
	assert.NotContains(t, in.files(), "garam.test")

	in.garam.listing = errors.New("no network")
	all, err = in.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, all[0].Status.Address)
}

func TestWebhook_ChangingAndRemovingGoToGaramFirst(t *testing.T) {
	ctx := context.Background()
	scheduled := draft(automation.Schedule{Every: automation.EveryDay, At: "09:00"}, "report", true)
	t.Run("to a schedule", func(t *testing.T) {
		in := newInbound(t)
		a := in.hooked()
		in.garam.deleting = errors.New("no network")
		_, err := in.Change(ctx, a.ID, scheduled)
		require.Error(t, err)
		kept, err := in.Get(ctx, a.ID)
		require.NoError(t, err)
		assert.True(t, kept.Spec.Webhook)

		in.garam.deleting = nil
		_, err = in.Change(ctx, a.ID, scheduled)
		require.NoError(t, err)
		assert.Empty(t, in.garam.hooks)
	})
	t.Run("removing", func(t *testing.T) {
		in := newInbound(t)
		a := in.hooked()
		in.garam.deleting = errors.New("no network")
		require.Error(t, in.Remove(ctx, a.ID))
		_, err := in.Get(ctx, a.ID)
		require.NoError(t, err)

		in.garam.deleting = nil
		require.NoError(t, in.Remove(ctx, a.ID))
		assert.Empty(t, in.garam.hooks)
	})
	t.Run("another bot", func(t *testing.T) {
		in := newInbound(t)
		require.NoError(t, in.addBot("noor"))
		a := in.hooked()
		d := webhookDraft()
		d.Spec.Bot = "noor"
		_, err := in.Change(ctx, a.ID, d)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{a.ID: "grn:/iam/bot/noor"}, maps.Clone(in.garam.hooks))
	})
	t.Run("another bot, saved again after garam could not be told", func(t *testing.T) {
		in := newInbound(t)
		require.NoError(t, in.addBot("noor"))
		a := in.hooked()
		d := webhookDraft()
		d.Spec.Bot = "noor"
		in.garam.listing = errors.New("no network")
		_, err := in.Change(ctx, a.ID, d)
		require.Error(t, err)

		in.garam.listing = nil
		_, err = in.Change(ctx, a.ID, d)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{a.ID: "grn:/iam/bot/noor"}, maps.Clone(in.garam.hooks))
	})
	t.Run("another bot with no address yet", func(t *testing.T) {
		in := newInbound(t)
		require.NoError(t, in.addBot("noor"))
		a, err := in.Create(ctx, webhookDraft())
		require.NoError(t, err)
		d := webhookDraft()
		d.Spec.Bot = "noor"
		_, err = in.Change(ctx, a.ID, d)
		require.NoError(t, err)
		assert.Empty(t, in.garam.hooks, "a webhook made here would drop its secret")
	})
}

func TestWebhook_AFileTheOwnerNamedHasNone(t *testing.T) {
	in := newInbound(t)
	ctx := context.Background()
	a, err := in.Create(ctx, webhookDraft())
	require.NoError(t, err)
	require.NoError(t, os.Rename(filepath.Join(in.dir, a.ID+".md"), filepath.Join(in.dir, "sort.md")))

	_, err = in.Hook(ctx, "sort")
	assert.ErrorIs(t, err, automation.ErrWebhookID)
	_, err = in.Change(ctx, "sort", webhookDraft())
	assert.ErrorIs(t, err, automation.ErrWebhookID)
	assert.Empty(t, in.garam.hooks)
}

func TestUnusable_AnswersTheFirstThingInTheWay(t *testing.T) {
	in := newInbound(t)
	why := func() string {
		reason, err := in.Unusable(context.Background(), "mira")
		require.NoError(t, err)
		return reason
	}
	in.bot.reason = "developerMode"
	in.engines.apiKey["mira"] = false
	in.registered = map[string]bool{"mira": true}
	in.garam.signedOut = errors.New("signed out")

	assert.Equal(t, automation.ReasonSignedOut, why())
	in.garam.signedOut = nil
	assert.Equal(t, automation.ReasonOrganization, why())
	in.registered = nil
	in.unread = errors.New("busy")
	assert.Equal(t, automation.ReasonChecking, why())
	in.unread = nil
	assert.Equal(t, automation.ReasonSubscription, why())
	in.engines.apiKey["mira"] = true
	assert.Equal(t, "developerMode", why())
	in.bot.reason = ""
	assert.Empty(t, why())
}

func TestWebhook_NothingButARequestStartsIt(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()

	assert.Zero(t, in.fireAt(at(20, 12, 0)))

	assert.Nil(t, in.status(a.ID).NextAt)
	data, err := os.ReadFile(filepath.Join(in.dir, a.ID+".md"))
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(data), "webhook: true"), string(data))
}

func TestAScheduledAutomationsFileSaysNothingOfWebhooks(t *testing.T) {
	in := newInbound(t)
	a := in.create(automation.Schedule{Every: automation.EveryDay, At: "09:00"})
	before, err := os.ReadFile(filepath.Join(in.dir, a.ID+".md"))
	require.NoError(t, err)

	in.fireAt(at(20, 12, 0))
	in.fetch()

	after, err := os.ReadFile(filepath.Join(in.dir, a.ID+".md"))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	assert.NotContains(t, in.files(), "webhook")
}

func TestWebhook_StopSwitchLeavesRequestsAtGaramAndTheLatestStartsOnce(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	b, err := in.Create(t.Context(), webhookDraft())
	require.NoError(t, err)
	_, err = in.Hook(t.Context(), b.ID)
	require.NoError(t, err)
	in.sender.held.On = true
	for i, r := range []automation.Request{
		{ID: "a-1", Automation: a.ID}, {ID: "a-3", Automation: a.ID}, {ID: "a-2", Automation: a.ID}, {ID: "b-1", Automation: b.ID},
	} {
		r.Body = r.ID
		r.ReceivedAt = in.clock.now.Add([]time.Duration{1, 3, 2, 1}[i] * time.Minute)
		in.garam.requests = append(in.garam.requests, r)
	}
	in.clock.now = in.clock.now.Add(time.Hour)

	assert.True(t, in.fetch(), "it looks again soon")
	assert.Empty(t, in.sender.sent)
	assert.Empty(t, in.garam.taken, "garam keeps them")

	in.sender.held = message.StopSwitch{ReleasedAt: in.clock.now}
	for _, id := range []string{"a-4", "a-5"} {
		in.garam.requests = append(in.garam.requests, automation.Request{
			ID: id, Automation: a.ID, Body: id, ReceivedAt: in.clock.now.Add(time.Second),
		})
	}
	in.fetch()

	var started []string
	for _, d := range in.sender.sent {
		started = append(started, d.Outside)
	}
	assert.Equal(t, []string{"a-3", "b-1", "a-4", "a-5"}, started, "one for each automation, and all that came since")
	assert.ElementsMatch(t, []string{"a-1", "a-2", "a-3", "a-4", "a-5", "b-1"}, in.garam.taken)
}

func TestWebhook_ARequestTheStopSwitchRefusedAsItWasSentStaysAtGaram(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	in.request(a)
	in.sender.refuses = true
	in.fetch()
	assert.Empty(t, in.garam.taken)
	assert.Empty(t, in.status(a.ID).Error)

	in.sender.refuses = false
	in.fetch()
	assert.Len(t, in.sender.sent, 1)
}

func TestWebhook_GoesWhereGitHubTakesItsPlace(t *testing.T) {
	in := newInbound(t)
	a := in.hooked()
	require.Len(t, in.garam.hooks, 1)
	in.Watch(&github{state: "open"})

	_, err := in.Change(context.Background(), a.ID, merged(true))

	require.NoError(t, err)
	assert.Empty(t, in.garam.hooks)
}
