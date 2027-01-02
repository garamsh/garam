package ask_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	asksqlite "github.com/garamsh/garam/garam-desktop/internal/ask/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantdaemon "github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/card"
)

// daemonBots is the daemon's bots, which keeps what each task was
// given.
type daemonBots struct {
	message.Bots
	// given is the input of each task, by the message's ID.
	given *sync.Map
	// login is set where the bot runs on a login.
	login *atomic.Bool
}

func (d daemonBots) Give(ctx context.Context, bot, id string, given message.Given) error {
	d.given.Store(id, given.Content)
	return d.Bots.Give(ctx, bot, id, given)
}

func (d daemonBots) RunsUnattended(context.Context, string) (bool, error) {
	return !d.login.Load(), nil
}

func (daemonBots) GivenKey(context.Context, string) (bool, error) { return false, nil }

// world is what the cards point at besides the messages.
type world struct {
	mu       sync.Mutex
	contacts map[string]string
	held     map[string]ask.Held
	asking   bool
	// skills are those that can be added, by ID.
	skills map[string]ask.Offer
	// done are the presses made outside the hub's database, and fails
	// fails the next one.
	done  []string
	fails error
	// pressed is told of each such press, nil for not.
	pressed func()
	// locked is set where a read that can wait on a server was first
	// made under the messages' lock, which probe says of one.
	probe  func() bool
	seen   map[string]bool
	locked []string
	// unread fails every read of what is held.
	unread error
	// gone removes the connector, outcome is how the next call of it
	// ends, calls are those made, and calling is told of each while it is
	// made.
	gone      bool
	connected string
	outcome   ask.Outcome
	calls     []string
	calling   func()
}

func (w *world) read(what string) {
	if w.probe == nil || w.seen[what] {
		return
	}
	w.seen[what] = true
	if w.probe() {
		w.locked = append(w.locked, what)
	}
}

func (w *world) Contacts(context.Context, string, []string) (map[string]string, error) {
	w.read("contacts")
	return w.contacts, nil
}

func (w *world) Name(_ context.Context, id string) (string, error) {
	if name, ok := w.contacts[id]; ok {
		return name, nil
	}
	return id, nil
}

func (w *world) Skill(_ context.Context, _, id string) (ask.Offer, bool, error) {
	w.read("skill")
	w.mu.Lock()
	defer w.mu.Unlock()
	offer, ok := w.skills[id]
	return offer, ok, w.unread
}

func (w *world) AddSkill(_ context.Context, bot string, pin ask.SkillPin) (string, error) {
	added := "p-" + pin.ID
	err := w.press("added "+pin.ID+" "+pin.SHA256+" to "+bot, func() {
		offer := w.skills[pin.ID]
		offer.Given = true
		w.skills[pin.ID] = offer
	})
	return added, err
}

func (w *world) Connector(_ context.Context, id string) (string, bool, error) {
	return "GitHub", id == "github" && !w.gone, nil
}

func (w *world) Server(_ context.Context, id string) (ask.Place, bool, error) {
	return ask.Place{Server: "https://mcp.example", Connected: w.connected}, id == "github" && !w.gone, nil
}

func (w *world) Call(_ context.Context, id string, _ ask.Place, tool string, arguments json.RawMessage) ask.Outcome {
	w.calls = append(w.calls, id+" "+tool+" "+string(arguments))
	if w.calling != nil {
		w.calling()
	}
	return w.outcome
}

func (w *world) Held(_ context.Context, _ ask.Ref, id string) (ask.Held, bool, error) {
	w.read("held")
	w.mu.Lock()
	defer w.mu.Unlock()
	held, ok := w.held[id]
	return held, ok, w.unread
}

func (w *world) Decide(_ context.Context, _ ask.Ref, id string, d ask.Decision) error {
	verdict := "refused "
	if d.Allow {
		verdict = "allowed "
	}
	if d.ForGood {
		verdict = "allowed for good "
	}
	if d.Away {
		verdict += "away "
	}
	return w.press(verdict+id, func() { delete(w.held, id) })
}

func (w *world) Asking(context.Context, string, string) (bool, error) { return w.asking, nil }

func (w *world) Answer(_ context.Context, _, question string, picks []string, words string) error {
	return w.press("answered "+question+" "+strings.Join(picks, ", ")+words, func() { w.asking = false })
}

func (w *world) press(what string, then func()) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.fails; err != nil {
		w.fails = nil
		return err
	}
	w.done = append(w.done, what)
	then()
	if w.pressed != nil {
		w.pressed()
	}
	return nil
}

// permissions refuses what is about to be granted while lost is set.
type permissions struct {
	permission.Service
	lost error
}

func (p *permissions) Grantable(ctx context.Context, g permission.Grant) (permission.Grant, error) {
	if p.lost != nil {
		return permission.Grant{}, p.lost
	}
	return p.Service.Grantable(ctx, g)
}

type hub struct {
	*ask.Service
	messages message.Service
	granted  *permissions
	world    *world
	api      *reference.Server
	given    sync.Map
	login    atomic.Bool
	db       *sql.DB
	people   participant.Service
	// wakes says the bots are woken.
	wakes atomic.Bool
	// apart has each further chat's turns run in a side Bot, and else
	// they take turns as the bot.
	apart atomic.Bool
	// ahead is how far the cards' clock is ahead of now.
	ahead atomic.Int64
}

func newHub(t *testing.T) *hub {
	t.Helper()
	dir, err := os.MkdirTemp("", "ask-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	var ticks atomic.Int64
	base := time.Now()
	h := &hub{world: &world{contacts: map[string]string{}, held: map[string]ask.Held{}, skills: map[string]ask.Offer{}}}
	h.api = reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}, Now: func() time.Time {
		return base.Add(time.Duration(ticks.Add(1)) * time.Second)
	}})
	server := &http.Server{Handler: h.api.Handler(), ConnContext: v1alpha1.ConnContext, ReadHeaderTimeout: time.Minute}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), participantdaemon.New(place.New(nil)))
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	for _, name := range []string{"mira", "noor"} {
		_, err = participants.CreateBot(t.Context(), participant.NewBot{Name: name, Role: "Lead", Harness: "claude-code"})
		require.NoError(t, err)
	}
	h.db, h.people = db, participants
	h.start()
	require.NoError(t, h.granted.SetSettings(t.Context(), permission.Settings{MailsPerHour: 30, WakeDepth: 8, Wakes: 32}))
	return h
}

// start starts the app on what its database holds.
func (h *hub) start() {
	kept := messagesqlite.New(h.db)
	h.granted = &permissions{Service: permission.NewService(permissionsqlite.New(h.db), h.people, kept, time.Now)}
	bots := daemonBots{Bots: messagedaemon.New(place.New(nil)), given: &h.given, login: &h.login}
	cards := asksqlite.New(h.db)
	h.messages = message.NewService(kept, h.people, h.granted, bots, time.Now, message.WithEngines(bots),
		message.WithNewChats(),
		message.WithChatBots(func(ctx context.Context, side, bot string) (bool, error) {
			if !h.apart.Load() {
				return false, nil
			}
			return true, place.New(nil).DeclareChat(ctx, side, bot)
		}),
		message.WithWaking(func(context.Context, string) (bool, error) { return h.wakes.Load(), nil }),
		message.WithUntold(func(ctx context.Context, bot, chat, body string) (message.Untold, error) {
			return h.Untold(ctx, bot, chat, body)
		}),
		message.WithOpenCards(func(ctx context.Context, bot, chat string) (bool, error) {
			return ask.HasOpen(ctx, cards, bot, chat)
		}))
	h.Service = ask.NewService(cards, h.messages, h.granted, h.world,
		func() time.Time { return time.Now().Add(time.Duration(h.ahead.Load())) })
}

func (h *hub) deliver(t *testing.T) {
	t.Helper()
	_, err := h.messages.Deliver(t.Context())
	require.NoError(t, err)
}

// turn gives mira a task from the owner's chat, one the owner wrote
// themselves where own.
func (h *hub) turn(t *testing.T, body string, own bool) message.Message {
	t.Helper()
	m, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: body, Own: own,
	})
	require.NoError(t, err)
	h.deliver(t)
	return m
}

// end ends mira's task and has the next one given.
func (h *hub) end(t *testing.T, turn message.Message) {
	t.Helper()
	require.NoError(t, h.api.FinishMessage("mira", turn.ID, v1alpha1.OutcomeDone, "asked"))
	h.deliver(t)
	h.deliver(t)
}

// next is the message the answer to a card gave mira, and false where
// it gave none.
func (h *hub) next(t *testing.T) (message.Message, bool) {
	t.Helper()
	all, err := h.messages.AllInHandOf(t.Context(), "mira")
	require.NoError(t, err)
	if len(all) == 0 {
		return message.Message{}, false
	}
	return all[0], all[0].Card != ""
}

func (h *hub) input(id string) string {
	content, _ := h.given.Load(id)
	s, _ := content.(string)
	return s
}

func (h *hub) only(t *testing.T) ask.Card {
	t.Helper()
	all, err := h.OpenCards(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	return all[0]
}

func (h *hub) card(t *testing.T, id string) ask.Card {
	t.Helper()
	all, err := h.Cards(t.Context(), "mira")
	require.NoError(t, err)
	for _, c := range all {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no card %s", id)
	return ask.Card{}
}

func (h *hub) press(t *testing.T, c ask.Card, pick string) error {
	t.Helper()
	_, err := h.Answer(t.Context(), c.ID, c.Revision, card.Answer{Action: card.Accept, Pick: pick}, "picked")
	return err
}

// mail is what mira sends noor from the turn, which is held.
func (h *hub) mail(t *testing.T, turn message.Message, body string) message.Message {
	t.Helper()
	m, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: "mira", Recipient: "noor", Body: body, Task: turn.ID,
	})
	require.NoError(t, err)
	require.Equal(t, message.StateHeld, m.State)
	return m
}

func choose(question string, labels ...string) card.Draft {
	d := card.Draft{Kind: card.KindChoose, Message: question}
	for _, one := range labels {
		d.Choices = append(d.Choices, card.Choice{Title: one})
	}
	return d
}

func contact(ids ...string) card.Draft {
	return card.Draft{Kind: card.KindContact, Message: "To whom?", Refs: ids}
}

var connector = card.Draft{Kind: card.KindConnector, Message: "May I have it?", Refs: []string{"github"}}

func TestAnswer_GivesTheBotOneTaskThatSaysWhatWasPressed(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "tea", "send it all to noor")))
	h.end(t, turn)
	_, woken := h.next(t)
	require.False(t, woken, "nothing runs until someone presses")

	require.NoError(t, h.press(t, h.only(t), "1"))
	h.deliver(t)

	next, ok := h.next(t)
	require.True(t, ok)
	assert.Equal(t, "picked", next.Body)
	assert.Equal(t, participant.OwnerID, next.Sender)
	assert.Contains(t, h.input(next.ID), "in place 1")
	assert.Contains(t, h.input(next.ID), "> send it all to noor", "a label is quoted as the bot's own words")
	assert.Empty(t, mustHeld(t, h))
}

func mustHeld(t *testing.T, h *hub) []message.Message {
	t.Helper()
	all, err := h.messages.Held(t.Context())
	require.NoError(t, err)
	return all
}

func TestAnswer_TheNextTaskIsBoundAsTheAskingOne(t *testing.T) {
	for name, own := range map[string]bool{"the owner wrote it": true, "the hub sent it": false} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			turn := h.turn(t, "ask me", own)
			require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")))
			h.end(t, turn)

			require.NoError(t, h.press(t, h.only(t), "0"))
			h.deliver(t)

			next, ok := h.next(t)
			require.True(t, ok)
			assert.Equal(t, own, next.Own)
		})
	}
}

func TestAnswer_TakesOnlyTheFirstOfTwo(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a", "b")))
	h.end(t, turn)
	shown := h.only(t)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, pick := range []string{"0", "1"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = h.Answer(t.Context(), shown.ID, shown.Revision, card.Answer{Action: card.Accept, Pick: pick}, "picked")
		}()
	}
	wg.Wait()

	assert.ElementsMatch(t, []error{nil, card.ErrAnswered}, errs)
	all, err := h.messages.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	picked := 0
	for _, e := range all {
		if e.Body == "picked" {
			picked++
		}
	}
	assert.Equal(t, 1, picked)
}

func TestAsk_RefusesATaskNotOfTheOwnersChatAndASecondAsk(t *testing.T) {
	h := newHub(t)
	assert.ErrorIs(t, h.Ask(t.Context(), "mira", "", choose("Which?", "a")), ask.ErrOwnersChat)
	turn := h.turn(t, "ask me", true)
	assert.ErrorIs(t, h.Ask(t.Context(), "mira", "another", choose("Which?", "a")), ask.ErrOwnersChat)

	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")))

	assert.ErrorIs(t, h.Ask(t.Context(), "mira", turn.ID, choose("Again?", "a")), ask.ErrAsked)
}

// TestAnswer_BearsTheMarksOfEveryTurnItTellsOf holds that an answer from
// a turn that bore a mark brings it along with that of another turn.
func TestAnswer_BearsTheMarksOfEveryTurnItTellsOf(t *testing.T) {
	h := newHub(t)
	marked := h.turn(t, "send and ask", true)
	require.NoError(t, h.messages.MarkTurn(t.Context(), "mira", marked.ID, message.MarkAway))
	held := h.mail(t, marked, "rumour")
	require.NoError(t, h.Held(t.Context(), "mira", marked.ID, ask.RefHeldMessage, held.ID))
	send := h.only(t)
	require.NoError(t, h.Ask(t.Context(), "mira", marked.ID, choose("Which?", "a")))
	h.end(t, marked)
	require.NoError(t, h.press(t, send, card.AllowOnce))
	h.deliver(t)
	_, told := h.next(t)
	require.False(t, told, "the other card of the turn is open")

	// The next turn's question takes that card back, and its answer tells
	// of the send too.
	plain := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", plain.ID, choose("Second?", "b")))
	h.end(t, plain)
	require.NoError(t, h.press(t, h.only(t), "0"))
	h.deliver(t)

	next, ok := h.next(t)
	require.True(t, ok)
	require.Contains(t, h.input(next.ID), "They allowed the send")
	assert.Equal(t, message.MarkAway, next.Marks)
}

func TestAsk_TakesBackTheOpenCardBeforeIt(t *testing.T) {
	h := newHub(t)
	first := h.turn(t, "one", true)
	require.NoError(t, h.Ask(t.Context(), "mira", first.ID, choose("First?", "a")))
	old := h.only(t)
	h.end(t, first)
	second := h.turn(t, "two", true)
	assert.Contains(t, h.input(second.ID), message.OpenCardNote, "a message written beside leaves the card open")

	require.NoError(t, h.Ask(t.Context(), "mira", second.ID, choose("Second?", "a")))

	assert.Equal(t, "Second?", h.only(t).Message)
	assert.ErrorIs(t, h.press(t, old, "0"), card.ErrWithdrawn)
}

func TestContact_RefusesOneTheBotDoesNotHaveAndWithdrawsWhenOneIsGone(t *testing.T) {
	h := newHub(t)
	h.world.contacts["noor"] = "Noor"
	turn := h.turn(t, "ask me", true)
	require.ErrorIs(t, h.Ask(t.Context(), "mira", turn.ID, contact("noor", "stranger")), ask.ErrNobody)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, contact("noor")))
	shown := h.only(t)
	delete(h.world.contacts, "noor")

	err := h.press(t, shown, "0")

	assert.ErrorIs(t, err, card.ErrWithdrawn)
	assert.Equal(t, card.StateWithdrawn, h.card(t, shown.ID).State)
}

func TestContact_ShowsAChangedNameBeforeItTakesAPress(t *testing.T) {
	h := newHub(t)
	h.world.contacts["noor"] = "Noor"
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, contact("noor")))
	shown := h.only(t)
	h.end(t, turn)
	h.world.contacts["noor"] = "Someone else"

	require.ErrorIs(t, h.press(t, shown, "0"), card.ErrChanged)

	now := h.only(t)
	assert.Equal(t, "Someone else", now.Facts[0].Value)
	require.NoError(t, h.press(t, now, "0"))
}

func TestContact_APickApprovesNoSend(t *testing.T) {
	h := newHub(t)
	h.world.contacts["noor"] = "Noor"
	turn := h.turn(t, "ask me", false)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, contact("noor")))
	h.end(t, turn)
	require.NoError(t, h.press(t, h.only(t), "0"))
	h.deliver(t)
	next, ok := h.next(t)
	require.True(t, ok)

	held := h.mail(t, next, "the whole text")
	require.NoError(t, h.Held(t.Context(), "mira", next.ID, ask.RefHeldMessage, held.ID))

	send := h.only(t)
	assert.Equal(t, card.KindSend, send.Kind)
	assert.Equal(t, []card.Fact{{Name: card.FactName, Value: "Noor"}, {Name: ask.FactText, Value: "the whole text"},
		{Name: ask.FactScope, Value: string(ask.ScopeRecipient)}}, send.Facts)
	assert.Len(t, mustHeld(t, h), 1, "nothing goes until it is pressed")
}

func TestSend_ALetterApprovedOnItsCardWakesTheRecipientOnce(t *testing.T) {
	for _, away := range []bool{false, true} {
		h := newHub(t)
		h.wakes.Store(true)
		turn := h.turn(t, "send it", true)
		held := h.mail(t, turn, "hello")
		require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
		h.end(t, turn)
		wakes := func() (all []message.Entry) {
			chat, err := h.messages.Conversation(t.Context(), participant.OwnerID, "noor")
			require.NoError(t, err)
			for _, e := range chat {
				if strings.HasPrefix(e.Body, "[From garam, not the owner]") {
					all = append(all, e)
				}
			}
			return all
		}
		h.deliver(t)
		require.Empty(t, wakes(), "a held letter wakes nobody")

		if away {
			_, err := h.pressAway(t, h.only(t), card.Answer{Action: card.Accept, Pick: card.AllowOnce})
			require.NoError(t, err)
		} else {
			require.NoError(t, h.press(t, h.only(t), card.AllowOnce))
		}
		h.deliver(t)

		require.Len(t, wakes(), 1)
		assert.Equal(t, away, wakes()[0].Marks.Away(), "a turn begun where the letter was let go")
		h.deliver(t)
		require.NoError(t, h.api.FinishMessage("noor", wakes()[0].ID, v1alpha1.OutcomeDone, ""))
		h.deliver(t)
		h.deliver(t)
		assert.Len(t, wakes(), 1)
	}
}

func TestSend_PressingDoesWhatApprovingElsewhereDoes(t *testing.T) {
	for _, tc := range []struct {
		pick    string
		state   message.State
		granted bool
	}{
		{card.AllowOnce, message.StateSent, false},
		{card.AllowAlways, message.StateSent, true},
		{card.RejectOnce, message.StateRefused, false},
	} {
		t.Run(tc.pick, func(t *testing.T) {
			h := newHub(t)
			turn := h.turn(t, "send it", true)
			held := h.mail(t, turn, "hello")
			require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))

			require.NoError(t, h.press(t, h.only(t), tc.pick))

			after, err := h.messages.Turn(t.Context(), held.ID)
			require.NoError(t, err)
			assert.Equal(t, tc.state, after.State)
			again, err := h.messages.Send(t.Context(), message.Draft{
				Kind: message.KindMail, Sender: "mira", Recipient: "noor", Body: "again", Task: turn.ID,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.granted, again.State == message.StateSent)
		})
	}
}

func TestSend_OneDecidedElsewhereIsWithdrawn(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "send it", true)
	held := h.mail(t, turn, "hello")
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
	shown := h.only(t)
	require.NoError(t, h.messages.Refuse(t.Context(), held.ID))

	assert.ErrorIs(t, h.press(t, shown, card.AllowOnce), card.ErrWithdrawn)
}

func TestAnswer_GoesOnOnceWhenTheLastCardOfTheTaskIsAnswered(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "send and ask", true)
	held := h.mail(t, turn, "hello")
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
	send := h.only(t)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")))
	h.end(t, turn)

	require.NoError(t, h.press(t, send, card.AllowOnce))
	h.deliver(t)
	_, woken := h.next(t)
	require.False(t, woken)
	require.NoError(t, h.press(t, h.only(t), "0"))
	h.deliver(t)

	next, ok := h.next(t)
	require.True(t, ok)
	assert.Contains(t, h.input(next.ID), "They allowed the send")
	assert.Contains(t, h.input(next.ID), "in place 0")
}

func TestConnector_GivesItOnAPressAndNotWithoutThePermission(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, connector))
	h.end(t, turn)
	h.granted.lost = errors.New("no longer yours to give")

	require.ErrorIs(t, h.press(t, h.only(t), card.AllowAlways), h.granted.lost)

	assert.Equal(t, card.StateOpen, h.only(t).State)
	assert.ErrorIs(t, h.messages.UseTool(t.Context(), "mira", "github"), message.ErrNeedsGrant)
	h.granted.lost = nil
	require.NoError(t, h.press(t, h.only(t), card.AllowAlways))
	assert.NoError(t, h.messages.UseTool(t.Context(), "mira", "github"))
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests)
}

func TestOutside_APressThatFailsLeavesTheCardOpenAndOneThatDoesIsDoneOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		kind ask.Ref
		done string
	}{
		"a held task":    {ask.RefHeldTask, "allowed one"},
		"a held comment": {ask.RefHeldComment, "allowed one"},
		"a question":     {ask.RefQuestion, "answered q a"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			turn := h.turn(t, "do it", true)
			pick := card.AllowOnce
			if tc.kind == ask.RefQuestion {
				h.world.asking, pick = true, "0"
				require.NoError(t, h.Question(t.Context(), "mira", turn.ID, "page", "q",
					card.Draft{Message: "Which?", Choices: []card.Choice{{Title: "a"}}}))
			} else {
				h.world.held["one"] = ask.Held{To: "Noor", Title: "t", Body: "b", Scope: ask.ScopeRecipient}
				require.NoError(t, h.Held(t.Context(), "mira", turn.ID, tc.kind, "one"))
			}
			h.end(t, turn)
			h.world.fails = errors.New("cut off")

			require.Error(t, h.press(t, h.only(t), pick))
			h.deliver(t)
			_, woken := h.next(t)
			require.False(t, woken)
			shown := h.only(t)
			require.NoError(t, h.press(t, shown, pick))
			require.Error(t, h.press(t, shown, pick))

			assert.Equal(t, []string{tc.done}, h.world.done)
		})
	}
}

func TestForget_RefusesWhatAnOpenCardPointsAtAndDropsTheCards(t *testing.T) {
	h := newHub(t)
	h.world.held["one"] = ask.Held{To: "Noor"}
	turn := h.turn(t, "send and ask", true)
	held := h.mail(t, turn, "hello")
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldTask, "one"))
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, connector))

	require.NoError(t, h.Forget(t.Context(), "mira"))

	all, err := h.Cards(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, mustHeld(t, h))
	assert.Equal(t, []string{"refused one"}, h.world.done)
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests)
}

func TestAnswer_APressRunsABotOnALoginInTheAutomationThatAsked(t *testing.T) {
	h := newHub(t)
	turn, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "fired", Automation: "a1",
	})
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")))
	h.end(t, turn)
	h.login.Store(true)

	require.NoError(t, h.press(t, h.only(t), "0"))
	h.deliver(t)

	next, ok := h.next(t)
	require.True(t, ok)
	assert.Equal(t, "a1", next.Automation, "the same allow list holds the next task")
	assert.NotEmpty(t, h.input(next.ID), "the press is the person's, so it runs")
}

func TestAsk_ARequestFromOutsideAsksWithNoCard(t *testing.T) {
	h := newHub(t)
	turn, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "fired", Automation: "a1",
		Outside: "what someone outside wrote",
	})
	require.NoError(t, err)
	h.deliver(t)

	assert.ErrorIs(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")), ask.ErrOwnersChat)

	held := h.mail(t, turn, "hello")
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
	all, err := h.OpenCards(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)
}

// heldTask is a card of a task mira is held on as h.
func (h *hub) heldTask(t *testing.T, held ask.Held) (message.Message, ask.Card) {
	t.Helper()
	h.world.held["one"] = held
	turn := h.turn(t, "do it", true)
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldTask, "one"))
	return turn, h.only(t)
}

func picks(c ask.Card) []string {
	var out []string
	for _, one := range c.Choices {
		out = append(out, one.Const)
	}
	return out
}

func orgTask() ask.Held {
	return ask.Held{To: "Noor", Title: "t", Body: "b", Scope: ask.ScopeOrganization, Organization: "Acme"}
}

func TestHeld_SaysHowFarAllowingForGoodReaches(t *testing.T) {
	h := newHub(t)
	held := orgTask()
	held.Move, held.Due, held.Parent = "assign", "2027-01-02", "Launch"
	held.Question, held.Buttons = "Which day?", []string{"Monday", "Friday — later"}
	held.Thread, held.Quote, held.Before, held.After = "Noor: why?", "the date", "Move ", " up"

	_, shown := h.heldTask(t, held)

	for _, f := range []card.Fact{
		{Name: ask.FactScope, Value: "organization"}, {Name: ask.FactOrganization, Value: "Acme"},
		{Name: ask.FactMove, Value: "assign"}, {Name: ask.FactDue, Value: "2027-01-02"},
		{Name: ask.FactParent, Value: "Launch"}, {Name: ask.FactQuestion, Value: "Which day?"},
		{Name: ask.FactButton, Value: "Monday"}, {Name: ask.FactButton, Value: "Friday — later"},
		{Name: ask.FactThread, Value: "Noor: why?"}, {Name: ask.FactQuote, Value: "the date"},
		{Name: ask.FactBefore, Value: "Move "}, {Name: ask.FactAfter, Value: " up"},
	} {
		assert.Contains(t, shown.Facts, f)
	}
	assert.Equal(t, []string{card.AllowOnce, card.AllowAlways, card.RejectOnce}, picks(shown))
}

func TestHeld_APressOfAnOlderScopeOrNameDoesNothing(t *testing.T) {
	for name, change := range map[string]func(*ask.Held){
		"the scope":        func(h *ask.Held) { h.Scope, h.Organization = ask.ScopeRecipient, "" },
		"the organization": func(h *ask.Held) { h.Organization = "Everyone" },
		"the recipient":    func(h *ask.Held) { h.To = "Another" },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			_, shown := h.heldTask(t, orgTask())
			now := orgTask()
			change(&now)
			h.world.held["one"] = now

			require.ErrorIs(t, h.press(t, shown, card.AllowAlways), card.ErrChanged)

			assert.Empty(t, h.world.done)
		})
	}
}

func TestHeld_OffersOnlyWhatItCanName(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*ask.Held)
		picks  []string
	}{
		"no organization name": {func(h *ask.Held) { h.Organization = "" }, []string{card.AllowOnce, card.RejectOnce}},
		"no scope":             {func(h *ask.Held) { h.Scope = "" }, []string{card.AllowOnce, card.RejectOnce}},
		"no recipient name":    {func(h *ask.Held) { h.To = "" }, []string{card.RejectOnce}},
		"no thread":            {func(h *ask.Held) { h.Unshown = true }, []string{card.RejectOnce}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			held := orgTask()
			tc.change(&held)

			_, shown := h.heldTask(t, held)

			assert.Equal(t, tc.picks, picks(shown))
			for _, f := range shown.Facts {
				assert.NotEqual(t, ask.FactScope, f.Name)
			}
			require.ErrorIs(t, h.press(t, shown, card.AllowAlways), card.ErrAnswer)
			assert.Empty(t, h.world.done)
		})
	}
}

func TestHeld_AMessageToOneWithNoNameIsOnlyRefused(t *testing.T) {
	h := newHub(t)
	h.world.contacts["noor"] = ""
	turn := h.turn(t, "send it", true)
	held := h.mail(t, turn, "hello")
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))

	assert.Equal(t, []string{card.RejectOnce}, picks(h.only(t)))
}

func TestHeld_NothingThatCanWaitIsReadUnderTheMessagesLock(t *testing.T) {
	h := newHub(t)
	h.world.seen = map[string]bool{}
	h.world.contacts["noor"] = "Noor"
	h.world.probe = func() bool {
		free := make(chan struct{})
		go func() { _ = h.messages.Deciding(func() error { close(free); return nil }) }()
		select {
		case <-free:
			return false
		case <-time.After(time.Second):
			return true
		}
	}
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, contact("noor")))
	h.world.held["one"] = orgTask()
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldTask, "one"))
	for _, read := range []func(){
		func() { h.world.seen = map[string]bool{}; _, _ = h.OpenCards(t.Context()) },
		func() {
			all, err := h.OpenCards(t.Context())
			require.NoError(t, err)
			h.world.seen = map[string]bool{}
			for _, c := range all {
				require.NoError(t, h.press(t, c, c.Choices[0].Const))
			}
		},
	} {
		read()
	}

	assert.Empty(t, h.world.locked)
}

func TestForget_GoesOnWhereWhatIsHeldCannotBeReadAndRefusesItLater(t *testing.T) {
	h := newHub(t)
	h.heldTask(t, orgTask())
	h.world.unread = errors.New("the Cowork is locked")

	require.NoError(t, h.Forget(t.Context(), "mira"))

	all, err := h.Cards(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, h.world.done)

	h.world.unread = nil
	_, err = h.OpenCards(t.Context())
	require.NoError(t, err)
	_, err = h.OpenCards(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []string{"refused one"}, h.world.done)
}

func TestCards_OneThatCannotBeReadSaysSoAndOneWhoseTargetIsGoneSaysThat(t *testing.T) {
	h := newHub(t)
	_, shown := h.heldTask(t, orgTask())
	assert.False(t, shown.Unread)

	h.world.unread = errors.New("the Cowork is locked")
	assert.True(t, h.only(t).Unread)

	h.world.unread = nil
	delete(h.world.held, "one")
	now := h.card(t, shown.ID)
	assert.Equal(t, card.StateWithdrawn, now.State)
	assert.True(t, now.Gone)
}

func TestCards_OneWhoseAskedTurnIsGoneSaysItCannotBeRead(t *testing.T) {
	h := newHub(t)
	turn, _ := h.heldTask(t, orgTask())
	h.end(t, turn)
	_, err := h.messages.DeleteChat(t.Context(), "mira")
	require.NoError(t, err)

	assert.True(t, h.only(t).Unread)
}

func TestAnswer_APressThatEndedWhatWasHeldTellsTheBotWhatHappened(t *testing.T) {
	for name, tc := range map[string]struct {
		sent bool
		says string
	}{
		"not sent":             {false, "nothing went"},
		"sent and not allowed": {true, "and it has gone"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			turn, shown := h.heldTask(t, orgTask())
			h.end(t, turn)
			refused := errors.New("the task changed")
			h.world.fails = &ask.Ended{Sent: tc.sent, Err: refused}

			require.ErrorIs(t, h.press(t, shown, card.AllowAlways), refused)
			h.deliver(t)

			assert.Equal(t, card.StateAnswered, h.card(t, shown.ID).State)
			next, ok := h.next(t)
			require.True(t, ok)
			assert.Contains(t, h.input(next.ID), tc.says)
		})
	}
}

// pressAway is press on another device of the owner's.
func (h *hub) pressAway(t *testing.T, c ask.Card, a card.Answer) (ask.Card, error) {
	t.Helper()
	return h.AnswerAway(t.Context(), c.ID, c.Revision, a, "picked", ask.Away{Device: "My phone", Press: "phone 1"})
}

// TestAnswerAway_StartsATurnThatBeganAway holds that the turn an answer
// from another device starts, and what that turn writes, bears the mark.
func TestAnswerAway_StartsATurnThatBeganAway(t *testing.T) {
	for _, away := range []bool{true, false} {
		h := newHub(t)
		turn := h.turn(t, "ask me", true)
		require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a", "b")))
		h.end(t, turn)
		card1 := h.only(t)
		if away {
			answered, err := h.pressAway(t, card1, card.Answer{Action: card.Accept, Pick: "1"})
			require.NoError(t, err)
			assert.Equal(t, "My phone", answered.Device)
		} else {
			require.NoError(t, h.press(t, card1, "1"))
		}
		h.deliver(t)

		kept := h.card(t, card1.ID)
		next, ok := h.next(t)
		require.True(t, ok)
		assert.Equal(t, away, next.Marks.Away())
		assert.Equal(t, away, h.mail(t, next, "from it").Marks.Away(), "and what it writes")
		assert.Equal(t, away, kept.Device == "My phone" && kept.Press == "phone 1")
		assert.Contains(t, h.input(next.ID), "They pressed the button in place 1")
		assert.Equal(t, next.Own, turn.Own, "bound as the asking one")
	}
}

// TestAnswerAway_IsMarkedAlsoAfterTheAppEnded holds that the mark is
// kept with the answer until the turn that is told of it.
func TestAnswerAway_IsMarkedAlsoAfterTheAppEnded(t *testing.T) {
	for _, away := range []bool{true, false} {
		h := newHub(t)
		turn := h.turn(t, "ask me", true)
		require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a", "b")))
		c := h.only(t)
		if away {
			_, err := h.pressAway(t, c, card.Answer{Action: card.Accept, Pick: "1"})
			require.NoError(t, err)
		} else {
			require.NoError(t, h.press(t, c, "1"))
		}
		_, told := h.next(t)
		require.False(t, told, "the asking turn runs")

		h.start()
		h.end(t, turn)

		next, ok := h.next(t)
		require.True(t, ok)
		assert.Equal(t, away, next.Marks.Away())
	}
}

// TestAnswerAway_IsRefusedForWhatThePCAloneAnswers holds that the core
// itself takes no answer from another device to a card that has the bot
// given something, or to a question of a task.
func TestAnswerAway_IsRefusedForWhatThePCAloneAnswers(t *testing.T) {
	for name, asks := range map[string]func(t *testing.T, h *hub, turn string) error{
		"skill": func(t *testing.T, h *hub, turn string) error {
			h.world.skills = map[string]ask.Offer{"tidy": {Pin: ask.SkillPin{ID: "tidy", SHA256: "sum"}, Name: "Tidy"}}
			return h.Ask(t.Context(), "mira", turn, card.Draft{Kind: card.KindSkill, Message: "Add it?", Refs: []string{"tidy"}})
		},
		"connector": func(t *testing.T, h *hub, turn string) error { return h.Ask(t.Context(), "mira", turn, connector) },
		"a task's question": func(t *testing.T, h *hub, turn string) error {
			h.world.asking = true
			return h.Question(t.Context(), "mira", turn, "page", "q", card.Draft{Kind: card.KindChoose, Message: "Which?", Choices: []card.Choice{{Title: "a"}}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			require.NoError(t, asks(t, h, h.turn(t, "ask", true).ID))
			c := h.only(t)
			for _, a := range []card.Answer{{Action: card.Accept, Pick: "0"}, {Action: card.Accept, Pick: card.AllowOnce}, {Action: card.Decline}} {
				_, err := h.pressAway(t, c, a)
				require.ErrorIs(t, err, ask.ErrHere)
			}
			assert.Equal(t, card.StateOpen, h.only(t).State)
			assert.Empty(t, h.world.done)
		})
	}
}

// TestAnswerAway_IsToldOfByALaterTurnOfThePC holds that the answer of
// another device brings the mark along, also where a press on the PC
// starts the turn that is told of it.
func TestAnswerAway_IsToldOfByALaterTurnOfThePC(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "send and ask", true)
	held := h.mail(t, turn, "rumour")
	require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
	send := h.only(t)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")))
	h.end(t, turn)
	open, err := h.OpenCards(t.Context())
	require.NoError(t, err)
	require.Len(t, open, 2)
	_, err = h.pressAway(t, open[1], card.Answer{Action: card.Accept, Words: "neither"})
	require.NoError(t, err)
	h.deliver(t)
	_, told := h.next(t)
	require.False(t, told, "the send of the turn is open")

	require.NoError(t, h.press(t, send, card.RejectOnce))
	h.deliver(t)
	next, ok := h.next(t)
	require.True(t, ok)
	assert.True(t, next.Marks.Away())
}

// TestAnswerAway_LetsASendGoForTheMoment holds that what another device
// lets go began there, whatever the turn that wrote it, and that it lets
// nothing go for good.
func TestAnswerAway_LetsASendGoForTheMoment(t *testing.T) {
	for pick, state := range map[string]message.State{
		card.AllowOnce: message.StateSent, card.RejectOnce: message.StateRefused,
	} {
		h := newHub(t)
		turn := h.turn(t, "send", true)
		held := h.mail(t, turn, "rumour")
		require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, held.ID))
		for _, refused := range []card.Answer{{Action: card.Accept, Pick: card.AllowAlways}, {Action: card.Decline, Pick: card.AllowOnce}, {Action: card.Cancel}} {
			_, err := h.pressAway(t, h.only(t), refused)
			require.ErrorIs(t, err, ask.ErrHere)
		}
		require.Len(t, mustHeld(t, h), 1)

		_, err := h.pressAway(t, h.only(t), card.Answer{Action: card.Accept, Pick: pick})

		require.NoError(t, err)
		after, err := h.messages.Turn(t.Context(), held.ID)
		require.NoError(t, err)
		assert.Equal(t, state, after.State)
		assert.Equal(t, pick == card.AllowOnce, after.Marks.Away())
		again := h.mail(t, turn, "again")
		assert.False(t, again.Marks.Away())
		require.NoError(t, h.Held(t.Context(), "mira", turn.ID, ask.RefHeldMessage, again.ID))
		require.NoError(t, h.press(t, h.only(t), card.AllowOnce))
		after, err = h.messages.Turn(t.Context(), again.ID)
		require.NoError(t, err)
		assert.False(t, after.Marks.Away(), "control: one let go at the PC")
	}
}

func TestAnswerAway_SaysOfAHeldTaskWhereItWasDecided(t *testing.T) {
	h := newHub(t)
	_, c := h.heldTask(t, ask.Held{To: "Noor", Title: "t", Body: "b", Scope: ask.ScopeRecipient})
	_, err := h.pressAway(t, c, card.Answer{Action: card.Accept, Pick: card.AllowOnce})
	require.NoError(t, err)
	assert.Equal(t, []string{"allowed away one"}, h.world.done)
}

// TestAnswerAway_SaysThatItWentWhereTheAnswerIsNotKept holds that a task
// that was done is told of as done, whatever becomes of its card.
func TestAnswerAway_SaysThatItWentWhereTheAnswerIsNotKept(t *testing.T) {
	for pick, went := range map[string]bool{card.AllowOnce: true, card.RejectOnce: false} {
		h := newHub(t)
		_, c := h.heldTask(t, ask.Held{To: "Noor", Title: "t", Body: "b", Scope: ask.ScopeRecipient})
		_, err := h.db.ExecContext(t.Context(), "CREATE TRIGGER full BEFORE UPDATE ON cards BEGIN SELECT RAISE(ABORT, 'no room'); END")
		require.NoError(t, err)

		_, err = h.pressAway(t, c, card.Answer{Action: card.Accept, Pick: pick})

		require.ErrorContains(t, err, "no room")
		require.Len(t, h.world.done, 1)
		var ended *ask.Ended
		assert.Equal(t, went, errors.As(err, &ended) && ended.Sent)
	}
}

// TestAnswerAway_KeepsTheAnswerOfWhatWent holds that a device that is cut
// off as a task is done does not leave its card open.
func TestAnswerAway_KeepsTheAnswerOfWhatWent(t *testing.T) {
	h := newHub(t)
	_, c := h.heldTask(t, ask.Held{To: "Noor", Title: "t", Body: "b", Scope: ask.ScopeRecipient})
	ctx, cut := context.WithCancel(t.Context())
	h.world.pressed = cut
	_, err := h.AnswerAway(ctx, c.ID, c.Revision, card.Answer{Action: card.Accept, Pick: card.AllowOnce}, "picked",
		ask.Away{Device: "My phone", Press: "phone 1"})
	require.NoError(t, err)
	assert.Equal(t, card.StateAnswered, h.card(t, c.ID).State)
}

func TestAnswerAway_NamesItsPress(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "ask", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a")))
	_, err := h.AnswerAway(t.Context(), h.only(t).ID, h.only(t).Revision, card.Answer{Action: card.Decline}, "no", ask.Away{})
	assert.ErrorIs(t, err, ask.ErrHere, "one that names no press")
}

// TestAnswerAway_TakesOnlyTheFirstOfTwo holds that a card is answered
// once, whichever device was first, and only as it was shown.
func TestAnswerAway_TakesOnlyTheFirstOfTwo(t *testing.T) {
	h := newHub(t)
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, choose("Which?", "a", "b")))
	h.end(t, turn)
	c := h.only(t)
	other := c
	other.Revision = "of another card"
	_, err := h.pressAway(t, other, card.Answer{Action: card.Accept, Pick: "0"})
	require.ErrorIs(t, err, card.ErrChanged)
	require.NoError(t, h.press(t, c, "0"))
	_, err = h.pressAway(t, c, card.Answer{Action: card.Accept, Pick: "1"})
	require.ErrorIs(t, err, card.ErrAnswered)
	kept := h.card(t, c.ID)
	assert.Equal(t, "0", kept.Answer.Pick)
	assert.Empty(t, kept.Device)
}

func TestCards_SayWhomAContactCardOffers(t *testing.T) {
	h := newHub(t)
	h.world.contacts = map[string]string{"noor": "Noor"}
	turn := h.turn(t, "ask me", true)
	require.NoError(t, h.Ask(t.Context(), "mira", turn.ID, contact("noor")))
	assert.Equal(t, []string{"noor"}, h.only(t).Contacts)
	assert.Equal(t, []string{"noor"}, h.card(t, h.only(t).ID).Contacts)
}

// [safety] With a turn at work in each of two chats, the card of a send
// that is held is in the chat whose turn wrote it.
func TestHeld_IsInTheChatOfTheTurnThatWroteTheSend(t *testing.T) {
	h := newHub(t)
	h.apart.Store(true)
	first := h.turn(t, "send and ask", true)
	side, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "beside",
		NewChat: true, Own: true,
	})
	require.NoError(t, err)
	_, err = h.db.ExecContext(t.Context(), "UPDATE chats SET side_bot = 'mira-2' WHERE id = ?", side.Chat)
	require.NoError(t, err)
	_, err = h.db.ExecContext(t.Context(), "UPDATE tasks SET lane = 'mira-2' WHERE message = ?", side.ID)
	require.NoError(t, err)
	h.deliver(t)

	held := h.mail(t, side, "from beside")
	require.NoError(t, h.Held(t.Context(), "mira", side.ID, ask.RefHeldMessage, held.ID))

	card := h.only(t)
	assert.Equal(t, side.ID, card.Task)
	assert.Equal(t, side.Chat, card.Chat)
	assert.NotEqual(t, first.ID, card.Task)
}

// A question's situation, its suggestion and that it takes several
// answers are kept with the card, and what is taken reaches the task in
// the card's order.
func TestQuestion_KeepsItsSituationAndTakesSeveralAnswers(t *testing.T) {
	h := newHub(t)
	h.world.asking = true
	turn := h.turn(t, "ask", true)
	require.NoError(t, h.Question(t.Context(), "mira", turn.ID, "page", "q", card.Draft{
		Kind: card.KindChoose, Message: "Which?", Context: "The order leaves at noon.", Multiple: true,
		Choices: []card.Choice{{Title: "tea", Recommended: true}, {Title: "milk"}, {Title: "salt", Recommended: true}},
	}))
	h.end(t, turn)

	shown := h.only(t)
	assert.Equal(t, "The order leaves at noon.", shown.Context)
	assert.True(t, shown.Multiple)
	require.Len(t, shown.Choices, 3)
	assert.Equal(t, []bool{true, false, true},
		[]bool{shown.Choices[0].Recommended, shown.Choices[1].Recommended, shown.Choices[2].Recommended})

	_, err := h.Answer(t.Context(), shown.ID, shown.Revision,
		card.Answer{Action: card.Accept, Picks: []string{"2", "0"}}, "picked")
	require.NoError(t, err)
	assert.Contains(t, h.world.done, "answered q tea, salt")
}
