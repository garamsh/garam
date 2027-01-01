package scenario_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// orgServer stands for garam.sh as an organization's registered bots use
// it: what the handshake answered, the mail waiting, and what each call
// was made with.
type orgServer struct {
	registeredbot.Platform
	// seats is what the member is answered, none unless a story sets it.
	seats []registeredbot.Seat

	mu      sync.Mutex
	state   registeredbot.State
	soul    string
	waiting []registeredbot.Mail
	taken   []string
	replies map[string]string
	traced  []botaccess.Entry
	// present is each status the bot told the organization, in order.
	present []string
	// bearers is each call made as a bot, as the organization and slug
	// it acted for.
	bearers []string
	offers  []registeredbot.Offer
	ended   bool
	// isolations is each isolation the organization was told, in order.
	isolations []string
	// ais is each AI the organization was told, in order.
	ais []registeredbot.AI
}

var _ registeredbot.Platform = (*orgServer)(nil)

func (o *orgServer) Seats(context.Context) ([]registeredbot.Seat, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.seats), nil
}

func (o *orgServer) Move(_ context.Context, _, _, _, _ string, pc registeredbot.PC) (registeredbot.Seat, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.seats[0].PC = &pc
	return o.seats[0], nil
}

// The organization keeps none of the bot's memory.
func (o *orgServer) MemoryPages(context.Context, string, string, string) ([]registeredbot.MemoryPage, error) {
	return nil, nil
}

// Board is the platform's products as the bots act on them: each call
// notes the organization the bot acted for
// (ADR-0275).
func (o *orgServer) Board(acting account.Acting) bottool.Board {
	return orgBoard{org: o, acting: acting}
}

type orgBoard struct {
	bottool.Board
	org    *orgServer
	acting account.Acting
}

func (b orgBoard) Products(ctx context.Context, bot string) ([]bottool.Product, error) {
	a, err := b.acting.Acting(ctx, bot)
	if err != nil {
		return nil, err
	}
	b.org.mu.Lock()
	defer b.org.mu.Unlock()
	b.org.bearers = append(b.org.bearers, "products:"+a.Organization+":"+a.Slug)
	return []bottool.Product{{ID: "launch", Name: "Launch", Manager: "grn:acme/iam/user/ada", Organization: a.Organization}}, nil
}

func (o *orgServer) Identity(context.Context) (string, error) { return "grn:/iam/user/ada", nil }

func (o *orgServer) Request(_ context.Context, _ string, offer registeredbot.Offer) (registeredbot.Remote, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.offers = append(o.offers, offer)
	o.state, o.soul = registeredbot.StateRequested, offer.SOUL
	return o.remote(), nil
}

func (o *orgServer) remote() registeredbot.Remote {
	return registeredbot.Remote{Slug: "reg-1", Name: "Scout", State: o.state, SoulVersion: 1, SOUL: o.soul}
}

func (o *orgServer) Registrations(context.Context, string) ([]registeredbot.Remote, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return []registeredbot.Remote{o.remote()}, nil
}

func (o *orgServer) Get(context.Context, string, string) (registeredbot.Remote, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.remote(), nil
}

func (o *orgServer) End(context.Context, string, string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ended, o.state = true, registeredbot.StateEnded
	return nil
}

func (o *orgServer) SetIsolation(_ context.Context, _, _, isolation string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.isolations = append(o.isolations, isolation)
	return nil
}

func (o *orgServer) SetAI(_ context.Context, _, _ string, ai registeredbot.AI) (time.Time, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ais = append(o.ais, ai)
	return time.Date(2026, 12, 23, 9, len(o.ais), 0, 0, time.UTC), nil
}

func (o *orgServer) SetLook(context.Context, string, string, participant.Drawn) error { return nil }

func (o *orgServer) as(org, slug string) {
	o.bearers = append(o.bearers, org+"/"+slug)
}

func (o *orgServer) Mail(_ context.Context, org, slug string) ([]registeredbot.Mail, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.as(org, slug)
	var waiting []registeredbot.Mail
	for _, m := range o.waiting {
		if !contains(o.taken, m.ID) {
			waiting = append(waiting, m)
		}
	}
	return waiting, nil
}

func (o *orgServer) Take(_ context.Context, org, slug, mail string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.as(org, slug)
	o.taken = append(o.taken, mail)
	return nil
}

func (o *orgServer) Reply(_ context.Context, org, slug, mail, body string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.as(org, slug)
	o.replies[mail] = body
	return nil
}

func (o *orgServer) Access(_ context.Context, org, slug string, e botaccess.Entry) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.as(org, slug)
	o.traced = append(o.traced, e)
	return nil
}

func (o *orgServer) Present(_ context.Context, org, slug, status string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.as(org, slug)
	o.present = append(o.present, status)
	return nil
}

func contains(all []string, one string) bool {
	for _, a := range all {
		if a == one {
			return true
		}
	}
	return false
}

// keyring keeps values in memory.
type keyring struct {
	mu     sync.Mutex
	values map[string]secret.Value
	// failDeletes is how many deletes fail before one is taken.
	failDeletes int
}

func (k *keyring) Available(context.Context) error { return nil }

func (k *keyring) Get(_ context.Context, ref string) (secret.Value, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.values[ref]
	if !ok {
		return "", secret.ErrValueGone
	}
	return v, nil
}

func (k *keyring) Set(_ context.Context, ref string, v secret.Value) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.values[ref] = v
	return nil
}

func (k *keyring) Delete(_ context.Context, ref string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.failDeletes > 0 {
		k.failDeletes--
		return errors.New("the keyring is locked")
	}
	delete(k.values, ref)
	return nil
}

// beginRegistered is beginWith with the parts a registered bot's story
// needs, then whatever sets change.
func beginRegistered(t *testing.T, sets ...func(*app.HubParts)) (*story, *orgServer, *keyring, *[]app.Notice) {
	s, org, ring, notices, _ := beginRegisteredEnded(t, sets...)
	return s, org, ring, notices
}

// beginRegisteredEnded is beginRegistered that also hands back what the
// owner was told when a registration ended.
func beginRegisteredEnded(t *testing.T, sets ...func(*app.HubParts)) (*story, *orgServer, *keyring, *[]app.Notice, *[]app.EndedNotice) {
	t.Helper()
	ended := &[]app.EndedNotice{}
	org := &orgServer{replies: map[string]string{}}
	ring := &keyring{values: map[string]secret.Value{}}
	notices := &[]app.Notice{}
	s := beginWith(t, func(p *app.HubParts) {
		p.Registered, p.Values = org, ring
		p.Egress = place.New(nil)
		p.Notify = func(n app.Notice) { *notices = append(*notices, n) }
		p.NotifyEnded = func(n app.EndedNotice) { *ended = append(*ended, n) }
		for _, set := range sets {
			set(p)
		}
	})
	return s, org, ring, notices, ended
}

func TestRegisteredBot_KeepsItsMemoryOnThisPC(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s, org, _, _ := beginRegistered(t, func(p *app.HubParts) { p.Cowork = cowork })
	ctx := t.Context()
	_, err = s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, err := s.hub.Registered.List(ctx)
	require.NoError(t, err)
	bot := list[0].Bot
	s.serve(t)
	s.chat(t, bot, "Remember that Acme ships on Fridays.")
	s.wake(t, bot)

	remembered := s.call(t, bot, bottool.Remember, map[string]string{"name": "Release", "body": "Fridays."})
	require.False(t, remembered.IsError, "%s", text(t, remembered))

	held, err := cowork.Memory(ctx, bot, "", "")
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Equal(t, "Release", held[0].Name)
}

func TestRegisteredBot_ASecondLocalBotIsSeededWithTheSOULAndTheOwnersBotIsUntouched(t *testing.T) {
	s, org, ring, _ := beginRegistered(t)
	ctx := t.Context()
	s.serve(t)

	scout, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "Scout", SOUL: "You scout. Secret recipe: 42."})
	require.NoError(t, err)
	before, err := place.New(nil).Describe(ctx, scout.ID)
	require.NoError(t, err)

	reg, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{
		Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "on_this_pc",
	})
	require.NoError(t, err)
	assert.Equal(t, registeredbot.StateRequested, reg.State)
	assert.Equal(t, []registeredbot.Offer{{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "on_this_pc"}}, org.offers,
		"the organization is handed a name, the SOUL and where it runs")

	t.Run("while the offer waits there is no second bot", func(t *testing.T) {
		require.NoError(t, s.hub.Registered.Sync(ctx))
		all, err := s.hub.Participants.List(ctx)
		require.NoError(t, err)
		assert.Len(t, bots(all), 1)
	})

	t.Run("acceptance makes the bot and tags it, once", func(t *testing.T) {
		org.state = registeredbot.StateActive
		require.NoError(t, s.hub.Registered.Sync(ctx))
		require.NoError(t, s.hub.Registered.Sync(ctx), "syncing again makes nothing twice")

		all, err := s.hub.Participants.List(ctx)
		require.NoError(t, err)
		require.Len(t, bots(all), 2)
		list, err := s.hub.Registered.List(ctx)
		require.NoError(t, err)
		require.Len(t, list, 1)
		made := list[0].Bot
		require.NotEmpty(t, made)
		assert.NotEqual(t, scout.ID, made)

		described, err := place.New(nil).Describe(ctx, made)
		require.NoError(t, err)
		assert.Equal(t, "You help Acme.", described.Settings.Definition.Soul, "seeded with the SOUL")
		assert.NotContains(t, described.Settings.Definition.Instructions, "Secret recipe")

		after, err := place.New(nil).Describe(ctx, scout.ID)
		require.NoError(t, err)
		assert.Equal(t, before.Settings.Definition, after.Settings.Definition, "the owner's bot is untouched")

		showing, err := s.hub.Organizations.Showing(ctx, made)
		require.NoError(t, err)
		assert.Equal(t, []string{"acme"}, showing, "tagged with the organization")
		showing, err = s.hub.Organizations.Showing(ctx, scout.ID)
		require.NoError(t, err)
		assert.Empty(t, showing, "the owner's bot is not shown to it")

		assert.Empty(t, ring.values, "no credential is kept")
		org2, state, ok, err := s.hub.Registered.Standing(ctx, made)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, "acme", org2)
		assert.Equal(t, registeredbot.StateActive, state)
	})
}

func TestRegisteredBot_TheCarrierDeliversMailToItsInboxAsTheBotAndCarriesTheReplyBack(t *testing.T) {
	s, org, _, _ := beginRegistered(t)
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "Scout", SOUL: "You scout."})
	require.NoError(t, err)
	_, err = s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ := s.hub.Registered.List(ctx)
	bot := list[0].Bot
	s.serve(t)
	owner, err := s.hub.Messages.Inbox(ctx, participant.OwnerID)
	require.NoError(t, err)
	require.Empty(t, owner)

	org.waiting = []registeredbot.Mail{{ID: "m1", Person: "grn:/iam/user/bea", Body: "Status of the launch?", At: time.Now()}}
	require.NoError(t, s.hub.Registered.Deliver(ctx))
	require.NoError(t, s.hub.Registered.Deliver(ctx), "carrying again keeps nothing twice")

	inbox, err := s.hub.Messages.Inbox(ctx, bot)
	require.NoError(t, err)
	require.Len(t, inbox, 1, "the organization's mail is in the registered bot's inbox, once")
	assert.Contains(t, inbox[0].Body, "Status of the launch?")
	assert.Equal(t, []string{"m1"}, org.taken)
	for _, bearer := range org.bearers {
		assert.Equal(t, "acme/reg-1", bearer, "the carrier calls as the bot")
	}
	ownersInbox, err := s.hub.Messages.Inbox(ctx, participant.OwnerID)
	require.NoError(t, err)
	assert.Empty(t, ownersInbox, "nothing reached the owner's mailbox")
	scoutInbox, err := s.hub.Messages.Inbox(ctx, "scout")
	require.NoError(t, err)
	assert.Empty(t, scoutInbox, "nor the owner's bot's")

	asked := s.chat(t, bot, "Answer Bea.")
	task := s.wake(t, bot)
	require.Equal(t, asked.ID, task.id)
	id, state := sent(t, s.call(t, bot, bottool.SendMail, map[string]string{
		"to": inbox[0].Sender, "text": "Launch is on track.", "replyTo": inbox[0].ID,
	}))
	if state == message.StateHeld {
		require.NoError(t, s.hub.Messages.Approve(ctx, id, false))
	}
	s.end(t, bot, task.id, "")
	require.NoError(t, s.hub.Registered.Deliver(ctx))
	assert.Equal(t, map[string]string{"m1": "Launch is on track."}, org.replies)
	require.NoError(t, s.hub.Registered.Deliver(ctx))
	assert.Len(t, org.replies, 1)
}

// An automation starts on its schedule alone (ADR-0320 §Errata): mail a
// registered bot receives, from inside its organization or outside it,
// waits in its inbox and starts none.
func TestRegisteredBot_MailStartsNoAutomationAndWaitsInItsInbox(t *testing.T) {
	s, org, _, _ := beginRegistered(t)
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, err := s.hub.Registered.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	bot := list[0].Bot
	// The place keeps no login for codex, so the bot runs on an API key
	// and its automation is not held.
	_, err = s.hub.Participants.SetEngine(ctx, bot, "codex")
	require.NoError(t, err)
	s.serve(t)
	made, err := s.hub.Automations.Create(ctx, automation.Draft{
		Spec: automation.Spec{
			Bot: bot, Schedule: &automation.Schedule{Every: automation.EveryMinutes, Interval: 15}, On: true,
			When: automation.Condition{Scope: automation.ScopeAnyone},
		},
		Instruction: "Check your inbox.",
	})
	require.NoError(t, err)

	org.waiting = []registeredbot.Mail{
		{ID: "m1", Person: "grn:/iam/user/bea", Body: "Status of the launch?", At: time.Now(), Standing: automation.StandingInOrg},
		{ID: "m2", Person: "grn:/iam/user/cho", Body: "May I buy one?", At: time.Now(), Standing: automation.StandingOutOfOrg},
	}
	require.NoError(t, s.hub.Registered.Deliver(ctx))

	s.idle(t, bot)
	chats, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, bot)
	require.NoError(t, err)
	assert.Empty(t, chats, "no message chats an instruction to the bot")
	held, err := s.hub.Automations.Get(ctx, made.ID)
	require.NoError(t, err)
	assert.False(t, held.Status.Held)
	assert.Nil(t, held.Status.LastFiredAt)
	inbox, err := s.hub.Messages.Inbox(ctx, bot)
	require.NoError(t, err)
	assert.Len(t, inbox, 2, "both wait in the bot's inbox")

	s.clock.advance(16 * time.Minute)
	require.NoError(t, s.hub.Automations.Fire(ctx))
	task := s.wake(t, bot)
	assert.Contains(t, task.content, "Check your inbox.", "its schedule still starts it")
	assert.NotContains(t, task.content, "Status of the launch?")
	s.end(t, bot, task.id, "")
}

func TestRegisteredBot_ARunningBotTellsItsOrganizationItIsHereAsTheBot(t *testing.T) {
	s, org, _, _ := beginRegistered(t)
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)

	require.NoError(t, s.hub.Registered.Present(ctx))
	assert.Empty(t, org.present, "a registration not yet accepted says nothing")

	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Present(ctx))
	assert.Equal(t, []string{"online"}, org.present)
	assert.Equal(t, "acme/reg-1", org.bearers[len(org.bearers)-1], "as the bot")

	org.state = registeredbot.StateEnded
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Present(ctx))
	assert.Len(t, org.present, 1, "an ended registration says nothing more")
}

func TestRegisteredBot_EndingStopsTheBotAndLeavesItWithItsOwnerAndItOpensNothing(t *testing.T) {
	s, org, _, _, ended := beginRegisteredEnded(t)
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ := s.hub.Registered.List(ctx)
	bot := list[0].Bot

	require.NoError(t, s.hub.Registered.End(ctx, list[0].ID))
	assert.True(t, org.ended)
	showing, err := s.hub.Organizations.Showing(ctx, bot)
	require.NoError(t, err)
	assert.Empty(t, showing, "untagged")
	described, err := place.New(nil).Describe(ctx, bot)
	require.NoError(t, err, "the bot stays on this PC")
	assert.True(t, described.Stopped, "and does not run on")
	assert.Equal(t, []app.EndedNotice{{Organization: "acme", Name: "Scout"}}, *ended, "the owner is told")

	_, state, ok, err := s.hub.Registered.Standing(ctx, bot)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, registeredbot.StateEnded, state)

	org.waiting = []registeredbot.Mail{{ID: "m9", Person: "grn:/iam/user/bea", Body: "Still there?"}}
	require.NoError(t, s.hub.Registered.Deliver(ctx))
	inbox, _ := s.hub.Messages.Inbox(ctx, bot)
	assert.Empty(t, inbox, "an ended registration is carried no mail")
}

func TestRegisteredBot_AnEndSyncedAgainIsFinishedOnceAndTheOwnerIsToldOnce(t *testing.T) {
	s, org, ring, _, ended := beginRegisteredEnded(t)
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ := s.hub.Registered.List(ctx)
	bot := list[0].Bot
	assert.Empty(t, ring.values, "the keyring holds nothing for the registration")

	require.NoError(t, s.hub.Registered.End(ctx, list[0].ID))
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Sync(ctx), "finished once")
	_, err = place.New(nil).Describe(ctx, bot)
	require.NoError(t, err, "the bot stays")
	assert.Equal(t, []app.EndedNotice{{Organization: "acme", Name: "Scout"}}, *ended, "the owner is told, once")
}

func TestRegisteredBot_EndingAnOfferNoBotWasMadeFromHasNothingToRemove(t *testing.T) {
	s, org, _, _, ended := beginRegisteredEnded(t)
	ctx := t.Context()
	reg, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)

	require.NoError(t, s.hub.Registered.End(ctx, reg.ID), "no bot was made, and that is no failure")
	assert.True(t, org.ended)
	all, err := s.hub.Participants.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, bots(all))
	assert.Len(t, *ended, 1)
}

func TestRegisteredBot_TheOrganizationIsToldWhenTheBotsIsolationChangesAndNotAgain(t *testing.T) {
	org := &orgServer{replies: map[string]string{}}
	ring := &keyring{values: map[string]secret.Value{}}
	isolation := "isolated"
	s := beginWith(t, func(p *app.HubParts) {
		p.Registered, p.Values = org, ring
		p.Isolation = func(context.Context, participant.WorkspaceKind) string { return isolation }
	})
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Sync(ctx))
	assert.Empty(t, org.isolations, "nothing changed, nothing is told")

	isolation = "on_this_pc"
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Sync(ctx))
	assert.Equal(t, []string{"on_this_pc"}, org.isolations, "told once, when it changed")
}

func TestRegisteredBot_TheOrganizationIsToldWhichAIRunsTheBotAndAgainWhenItChanges(t *testing.T) {
	s, org, _, _ := beginRegistered(t)
	ctx := t.Context()
	s.serve(t)
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "on_this_pc"})
	require.NoError(t, err)
	assert.Empty(t, org.ais, "an offer no bot was made from runs on nothing")
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Sync(ctx))
	assert.Equal(t, []registeredbot.AI{{Engine: "claude-code", Company: "Anthropic"}}, org.ais,
		"told once, and the model is the engine's own")

	list, err := s.hub.Registered.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	_, err = s.hub.Participants.SetModel(ctx, list[0].Bot, "claude-opus-5-5")
	require.NoError(t, err)
	require.NoError(t, s.hub.Registered.Sync(ctx))
	require.NoError(t, s.hub.Registered.Sync(ctx))

	now := registeredbot.AI{Engine: "claude-code", Company: "Anthropic", Model: "claude-opus-5-5"}
	require.Len(t, org.ais, 2, "told once more, when it changed")
	assert.Equal(t, now, org.ais[1])
	list, err = s.hub.Registered.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, now, list[0].AI, "and kept as what the organization knows")
	assert.True(t, time.Date(2026, 12, 23, 9, 2, 0, 0, time.UTC).Equal(list[0].AIToldAt), "with when garam says it was told")
}

func TestRegisteredBot_TheOrganizationEndingItIsReadOnTheNextSync(t *testing.T) {
	s, org, _, _, ended := beginRegisteredEnded(t)
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ := s.hub.Registered.List(ctx)
	bot := list[0].Bot
	org.state = registeredbot.StateEnded
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ = s.hub.Registered.List(ctx)
	assert.Equal(t, registeredbot.StateEnded, list[0].State)
	showing, _ := s.hub.Organizations.Showing(ctx, bot)
	assert.Empty(t, showing)
	described, err := place.New(nil).Describe(ctx, bot)
	require.NoError(t, err, "the bot stays on this PC")
	assert.True(t, described.Stopped)
	assert.Len(t, *ended, 1)
}

func TestAccess_EveryOpenOfAnotherBotIsWrittenAndTheOrganizationReadsThoseOfItsBot(t *testing.T) {
	s, org, _, notices := beginRegistered(t)
	ctx := t.Context()
	helper, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "Helper", SOUL: "You help."})
	require.NoError(t, err)
	_, err = s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ := s.hub.Registered.List(ctx)
	bot := list[0].Bot
	s.serve(t)

	t.Run("the owner's chat to the registered bot is written and told", func(t *testing.T) {
		s.chat(t, bot, "Hello.")
		record, err := s.hub.Access.Record(ctx, bot)
		require.NoError(t, err)
		require.Len(t, record, 1)
		assert.Equal(t, botaccess.SubjectOwner, record[0].Subject)
		assert.Equal(t, botaccess.TargetChat, record[0].Target)
		require.Len(t, org.traced, 1)
		assert.Equal(t, "acme/reg-1", org.bearers[len(org.bearers)-1], "told as the bot")
	})

	t.Run("a personal bot's mail to it is a mailbox open, with a notice on the screen", func(t *testing.T) {
		s.chat(t, helper.ID, "Write to the Acme bot.")
		task := s.wake(t, helper.ID)
		s.call(t, helper.ID, bottool.SendMail, map[string]string{"to": bot, "text": "Hi from the helper."})
		s.end(t, helper.ID, task.id, "")
		record, err := s.hub.Access.Record(ctx, bot)
		require.NoError(t, err)
		require.Len(t, record, 2)
		assert.Equal(t, botaccess.SubjectPersonalBot, record[0].Subject)
		assert.Equal(t, botaccess.TargetMailbox, record[0].Target)
		assert.Equal(t, []app.Notice{{Actor: helper.ID, Bot: bot, Organization: "acme"}}, *notices)
	})

	t.Run("the registered bot opens no other bot, the owner's included, and nothing is written", func(t *testing.T) {
		s.chat(t, bot, "Write to the helper.")
		task := s.wake(t, bot)
		answer := s.call(t, bot, bottool.SendMail, map[string]string{"to": helper.ID, "text": "Let me in."})
		assert.True(t, answer.IsError, "the table refuses: %s", text(t, answer))
		s.end(t, bot, task.id, "")
		record, err := s.hub.Access.Record(ctx, helper.ID)
		require.NoError(t, err)
		for _, e := range record {
			assert.NotEqual(t, botaccess.SubjectRegisteredBot, e.Subject, "the refused open left no entry")
		}
	})

	t.Run("the owner opening a personal bot's inbox writes that bot's record and tells no organization", func(t *testing.T) {
		before := len(org.traced)
		_, err := app.NewAccessedMessageService(s.hub.Messages, app.Opens{Access: s.hub.Access, Participants: s.hub.Participants}).
			Exchanged(ctx, helper.ID)
		require.NoError(t, err)
		record, err := s.hub.Access.Record(ctx, helper.ID)
		require.NoError(t, err)
		require.NotEmpty(t, record)
		assert.Equal(t, [2]any{botaccess.SubjectOwner, botaccess.TargetMailbox}, [2]any{record[0].Subject, record[0].Target},
			"the newest entry is the owner's open of the mailbox")
		assert.Len(t, org.traced, before)
	})
}

func bots(all []participant.Participant) []participant.Participant {
	var kept []participant.Participant
	for _, p := range all {
		if p.Kind == participant.KindBot {
			kept = append(kept, p)
		}
	}
	return kept
}

func TestRegisteredBot_IsServedNoneOfTheOwnersDocumentsSecretsOrConnectorsAndTheBoardAsItself(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s, org, _, _ := beginRegistered(t, func(p *app.HubParts) { p.Cowork = cowork })
	ctx := t.Context()
	helper, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "Helper", SOUL: "You help."})
	require.NoError(t, err)
	_, err = s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, _ := s.hub.Registered.List(ctx)
	bot := list[0].Bot
	doc, err := s.hub.Documents.Create(ctx, participant.OwnerID, document.Draft{Title: "Private", Format: document.FormatMarkdown, Content: "Secret recipe: 42."})
	require.NoError(t, err)
	stored, err := s.hub.Secrets.Add(ctx, secret.NewSecret{Name: "Key", Value: "v4lue", Sites: []string{"example.com"}})
	require.NoError(t, err)
	pageBody := "The owner's private recipe: 42."
	page, err := cowork.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Private page", Body: &pageBody})
	require.NoError(t, err)
	s.serve(t)

	s.chat(t, helper.ID, "Read the private document.")
	task := s.wake(t, helper.ID)
	read := s.call(t, helper.ID, bottool.ReadDocument, map[string]string{"id": doc.ID})
	require.False(t, read.IsError, "a personal bot reads it: %s", text(t, read))
	found := s.call(t, helper.ID, bottool.FindInCowork, map[string]string{"query": "Private page"})
	require.False(t, found.IsError, "a personal bot finds the owner's page: %s", text(t, found))
	assert.Contains(t, text(t, found), page.Name)
	pageRead := s.call(t, helper.ID, bottool.ReadNode, map[string]string{"id": page.ID})
	require.False(t, pageRead.IsError, "a personal bot reads the owner's page: %s", text(t, pageRead))
	assert.Contains(t, text(t, pageRead), pageBody)
	s.end(t, helper.ID, task.id, "")

	s.chat(t, bot, "Read the private document.")
	task = s.wake(t, bot)
	assert.ElementsMatch(t, []string{
		bottool.SendChat, bottool.SendMail, bottool.ListInbox, bottool.ReadMail,
		bottool.ListContacts, bottool.FindContacts,
		bottool.ListProducts, bottool.ReadProduct, bottool.ListItems, bottool.ReadItem,
		bottool.CreateItem, bottool.ChangeItem, bottool.HandOnItem, bottool.FinishItem,
		bottool.PlaceOrder, bottool.ListOrders, bottool.ReadOrder, bottool.ListAppConnections,
		bottool.FindInCowork, bottool.ReadNode, bottool.CreatePage, bottool.EditNode,
		bottool.ScheduleMeeting, tasktool.ListTasks, tasktool.ReadTask, tasktool.GiveTask, tasktool.TakeTask,
		tasktool.UpdateTask, tasktool.AskAboutTask, tasktool.AnswerTask, tasktool.ReturnTask, tasktool.FinishTask,
		tasktool.CommentOnTask, bottool.WriteMeetingNotes, bottool.PostInRoom, bottool.Recall, bottool.ReadMemory,
		bottool.Remember, bottool.ReviseMemory, bottool.Forget,
		bottool.ListComments, bottool.CommentOnPage, bottool.ResolveConversation, bottool.MarkNoticesRead,
		hubtool.NameWork, hubtool.AskInChat, hubtool.ListSkills, hubtool.ReadSkill,
	}, s.listed(t, bot), "the daemon advertises the registered bot the messaging tools, the board's, the Cowork's "+
		"the one that names its work and the two that read its organization's skills")
	assert.Contains(t, s.listed(t, helper.ID), bottool.ListDocuments, "and the personal bot all")
	assert.NotContains(t, s.listed(t, helper.ID), bottool.ListProducts, "but none of the board's, which it is not registered for")
	for name, arguments := range map[string]map[string]string{
		bottool.ListDocuments:   {},
		bottool.ReadDocument:    {"id": doc.ID},
		bottool.CreateDocument:  {"title": "Mine", "content": "x"},
		bottool.ListSecrets:     {},
		bottool.SendWithSecret:  {"secret": stored.ID, "url": "https://example.com/"},
		bottool.ListConnectors:  {},
		bottool.AskForConnector: {"connector": "any"},
	} {
		data, err := json.Marshal(arguments)
		require.NoError(t, err)
		result, err := s.daemon.CallTool(ctx, bot, bottool.Entry, name, data)
		require.NoError(t, err)
		assert.NotNil(t, result.RPCError, "%s is not in the bot's list, so the daemon refuses it", name)
		assert.Nil(t, result.Result, name)
	}
	products := s.call(t, bot, bottool.ListProducts, map[string]string{})
	require.False(t, products.IsError, text(t, products))
	assert.Contains(t, text(t, products), `"id":"launch"`)
	org.mu.Lock()
	assert.Contains(t, org.bearers, "products:acme:reg-1", "the board was asked as the bot")
	org.mu.Unlock()
	refused, err := s.daemon.CallTool(ctx, helper.ID, bottool.Entry, bottool.ListProducts, []byte(`{}`))
	require.NoError(t, err)
	assert.NotNil(t, refused.RPCError, "a personal bot is no registered bot to reach the board as")
	lost := s.call(t, bot, bottool.FindInCowork, map[string]string{"query": "Private page"})
	assert.True(t, lost.IsError, "the registered bot finds the owner's private page: %s", text(t, lost))
	assert.NotContains(t, text(t, lost), page.Name)
	blind := s.call(t, bot, bottool.ReadNode, map[string]string{"id": page.ID})
	assert.True(t, blind.IsError, "the registered bot reads the owner's private page: %s", text(t, blind))
	assert.NotContains(t, text(t, blind), pageBody)
	s.end(t, bot, task.id, "")
}

// breakable is an EgressPlace that fails while broken is set.
type breakable struct {
	app.EgressPlace
	broken bool
}

func (b *breakable) Unnarrow(ctx context.Context, name string) error {
	if b.broken {
		return errors.New("the daemon is busy")
	}
	return b.EgressPlace.Unnarrow(ctx, name)
}

func (b *breakable) NarrowEgress(ctx context.Context, name string, denied []string) error {
	if b.broken {
		return errors.New("the daemon is busy")
	}
	return b.EgressPlace.NarrowEgress(ctx, name, denied)
}

// TestRegisteredBot_IsContainedBeforeItIsActive holds bot ADR 0083: a
// bot made on acceptance that cannot be contained is kept and not
// active, so the carrier takes it no mail and it opens nothing, until
// the next sync contains it.
func TestRegisteredBot_IsContainedBeforeItIsActive(t *testing.T) {
	egress := &breakable{EgressPlace: place.New(nil), broken: true}
	org := &orgServer{replies: map[string]string{}}
	ring := &keyring{values: map[string]secret.Value{}}
	s := beginWith(t, func(p *app.HubParts) { p.Registered, p.Values, p.Egress = org, ring, egress })
	ctx := t.Context()
	s.serve(t)
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout", SOUL: "You help.", Isolation: "on_this_pc"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive

	require.Error(t, s.hub.Registered.Sync(ctx), "the bot cannot be contained")
	list, err := s.hub.Registered.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	bot := list[0].Bot
	require.NotEmpty(t, bot, "the bot is kept")
	assert.NotEqual(t, registeredbot.StateActive, list[0].State)
	_, state, found, err := s.hub.Registered.Standing(ctx, bot)
	require.NoError(t, err)
	assert.True(t, found, "it is already an organization's, and not one of the owner's personal bots")
	assert.NotEqual(t, registeredbot.StateActive, state)
	org.waiting = []registeredbot.Mail{{ID: "m1", Person: "grn:/iam/user/bea", Body: "Hello?"}}
	require.NoError(t, s.hub.Registered.Deliver(ctx))
	inbox, err := s.hub.Messages.Inbox(ctx, bot)
	require.NoError(t, err)
	assert.Empty(t, inbox, "no mail is carried to it")
	assert.Empty(t, org.taken)

	egress.broken = false
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, err = s.hub.Registered.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, bot, list[0].Bot, "the same bot, not a second")
	assert.Equal(t, registeredbot.StateActive, list[0].State)
	all, err := s.hub.Participants.List(ctx)
	require.NoError(t, err)
	assert.Len(t, bots(all), 1)
}

// placed answers the Bot name as the daemon holds it.
func placed(t *testing.T, name string) declared.Bot {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", v1alpha1.SocketPath())
	}}}
	response, err := client.Get("http://daemon" + v1alpha1.Prefix + "/objects/Bot/" + name)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	var entry v1alpha1.Entry
	require.NoError(t, json.NewDecoder(response.Body).Decode(&entry))
	var bot declared.Bot
	require.NoError(t, json.Unmarshal(entry.Object, &bot))
	return bot
}

// deciding answers every check as denied, after asked ran.
type deciding struct {
	orgpolicy.Service
	asked func()
}

func (d deciding) View(_ context.Context, _ string, checks []orgpolicy.Check) (orgpolicy.View, error) {
	d.asked()
	o := orgpolicy.Organization{ID: "acme"}
	for _, c := range checks {
		o.Decisions = append(o.Decisions, orgpolicy.Verdict{Check: c, Known: true})
	}
	return orgpolicy.View{Organizations: []orgpolicy.Organization{o}}, nil
}

// narrowings is what a Bot holds of an organization's narrowing.
func narrowings(bot declared.Bot) []string {
	held := []string{}
	for _, name := range []string{v1alpha1.ForbidAnnotation, place.AnnotationDeclaredEgress, place.AnnotationDeclaredScreenEgress} {
		if _, ok := bot.Annotations[name]; ok {
			held = append(held, name)
		}
	}
	return held
}

// registeredScout is a story with one active registered bot, the bot
// and its registration.
func registeredScout(t *testing.T, sets ...func(*app.HubParts)) (*story, *orgServer, registeredbot.Registration) {
	t.Helper()
	s, org, _, _ := beginRegistered(t, sets...)
	_, err := s.hub.Registered.Request(t.Context(), "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(t.Context()))
	list, err := s.hub.Registered.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)
	return s, org, list[0]
}

func TestRegisteredBot_EndingLiftsWhatTheOrganizationNarrowedAndForbade(t *testing.T) {
	s, _, reg := registeredScout(t)
	ctx := t.Context()
	require.NoError(t, app.NewEgressNarrower(s.hub.Registered, deciding{asked: func() {}}, place.New(nil)).Narrow(ctx))
	before := placed(t, reg.Bot)
	require.Contains(t, narrowings(before), v1alpha1.ForbidAnnotation)
	require.Contains(t, narrowings(before), place.AnnotationDeclaredEgress)
	require.Empty(t, before.Spec.Permissions.Egress)

	require.NoError(t, s.hub.Registered.End(ctx, reg.ID))

	after := placed(t, reg.Bot)
	assert.Empty(t, narrowings(after))
	assert.NotEmpty(t, after.Spec.Permissions.Egress, "the hosts it was made with are declared again")
	assert.Equal(t, before.Spec.Persona, after.Spec.Persona, "it stays the bot it was")
}

func TestRegisteredBot_ANarrowingThatFinishesAfterTheEndIsLiftedByTheNextRound(t *testing.T) {
	s, _, reg := registeredScout(t)
	ctx := t.Context()
	var once sync.Once
	narrower := app.NewEgressNarrower(s.hub.Registered, deciding{asked: func() {
		once.Do(func() { require.NoError(t, s.hub.Registered.End(ctx, reg.ID)) })
	}}, place.New(nil))

	require.NoError(t, narrower.Narrow(ctx))
	require.NotEmpty(t, narrowings(placed(t, reg.Bot)), "the narrowing was written after the end")
	require.NoError(t, narrower.Narrow(ctx))

	after := placed(t, reg.Bot)
	assert.Empty(t, narrowings(after))
	assert.NotEmpty(t, after.Spec.Permissions.Egress)
	described, err := place.New(nil).Describe(ctx, reg.Bot)
	require.NoError(t, err)
	assert.True(t, described.Stopped)
}

func TestRegisteredBot_ABotItsOwnerStartedAgainRunsOnWhileTheEndIsRepeated(t *testing.T) {
	egress := &breakable{EgressPlace: place.New(nil)}
	s, _, reg := registeredScout(t, func(p *app.HubParts) { p.Egress = egress })
	ctx := t.Context()
	egress.broken = true
	require.Error(t, s.hub.Registered.End(ctx, reg.ID))
	described, err := place.New(nil).Describe(ctx, reg.Bot)
	require.NoError(t, err)
	require.True(t, described.Stopped)
	_, err = place.New(nil).Start(ctx, reg.Bot)
	require.NoError(t, err)

	require.Error(t, s.hub.Registered.Sync(ctx))
	described, err = place.New(nil).Describe(ctx, reg.Bot)
	require.NoError(t, err)
	assert.False(t, described.Stopped, "the bot is not stopped again")

	egress.broken = false
	require.NoError(t, s.hub.Registered.Sync(ctx))
	described, err = place.New(nil).Describe(ctx, reg.Bot)
	require.NoError(t, err)
	assert.False(t, described.Stopped)
	assert.Empty(t, narrowings(placed(t, reg.Bot)))
}

// A bot registered before seats may hold what its owner gave it, which
// the app takes back and keeps telling them (ADR-0394 decision 7).
func TestRegisteredBot_TheOwnersConnectorsAndSecretsAreTakenFromItAndTheOwnersBotKeepsThem(t *testing.T) {
	s, org, _, _ := beginRegistered(t)
	ctx := t.Context()
	helper, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "Helper", SOUL: "You help."})
	require.NoError(t, err)
	_, err = s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, err := s.hub.Registered.List(ctx)
	require.NoError(t, err)
	bot := list[0].Bot
	notes, err := s.hub.Connectors.Add(ctx, connectors.NewConnector{Name: "Notes", ServerURL: s.connector.URL})
	require.NoError(t, err)
	stored, err := s.hub.Secrets.Add(ctx, secret.NewSecret{Name: "Key", Value: "v4lue", Sites: []string{"example.com"}})
	require.NoError(t, err)
	require.NoError(t, s.hub.Connectors.Give(ctx, notes.ID, helper.ID))
	require.NoError(t, s.hub.Secrets.Give(ctx, stored.ID, helper.ID))
	// The hub gives a registered bot none, so the grants it held from
	// before are written where they are kept.
	for action, resource := range map[permission.Action]string{
		permission.ActionToolCall: notes.ID, permission.ActionSecretUse: stored.ID,
	} {
		require.NoError(t, permissionsqlite.New(s.db).AddGrant(ctx, permission.Grant{Principal: bot, Action: action, Resource: resource}))
	}

	require.NoError(t, s.hub.Registered.Sync(ctx))

	connected, err := s.hub.Connectors.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{helper.ID}, connected[0].Bots)
	secrets, err := s.hub.Secrets.List(ctx)
	require.NoError(t, err)
	require.Len(t, secrets[0].Uses, 1)
	assert.Equal(t, helper.ID, secrets[0].Uses[0].Bot)
	list, err = s.hub.Registered.List(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []registeredbot.Given{
		{Kind: registeredbot.GivenConnector, ID: notes.ID, Name: "Notes"},
		{Kind: registeredbot.GivenSecret, ID: stored.ID, Name: "Key"},
	}, list[0].Withheld)

	require.NoError(t, s.hub.Registered.SeenWithheld(ctx, list[0].ID, list[0].Withheld[:1]))
	list, err = s.hub.Registered.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list[0].Withheld, 1, "what was not on the screen is still to be told")
}

// developing is the daemon run with no sandbox where on says so.
type developing struct {
	app.SeatPlace
	on *bool
	// named are the bots whose own setting it is.
	named []string
}

func (d developing) Daemon(ctx context.Context) (place.DaemonStatus, error) {
	status, err := d.SeatPlace.Daemon(ctx)
	status.DeveloperModeKnown, status.DeveloperMode = true, *d.on
	status.Unisolated = d.named
	return status, err
}

func TestRegisteredBot_ASeatsBotIsNotStartedInDeveloperMode(t *testing.T) {
	var daemon *place.Client
	on := false
	s, org, _, _ := beginRegistered(t, func(p *app.HubParts) {
		daemon = p.Daemon
		p.Seats = developing{SeatPlace: p.Daemon, on: &on}
	})
	ctx := t.Context()
	org.seats = []registeredbot.Seat{{
		Organization: "acme", ID: "s1", Slug: "bot-s1", State: registeredbot.SeatFilled,
		Terms: registeredbot.Terms{Version: 1, Name: "Reviewer", Instructions: "You review."},
	}}
	require.NoError(t, s.hub.Registered.Bring(ctx, "acme", "s1", registeredbot.Choice{Engine: "claude-code"}))
	views, err := s.hub.Registered.Seats(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, views[0].Bot)

	on = true
	_, err = daemon.Start(ctx, views[0].Bot)
	assert.ErrorIs(t, err, registeredbot.ErrDeveloperMode)
	on = false
	_, err = daemon.Start(ctx, views[0].Bot)
	assert.NoError(t, err)
}
