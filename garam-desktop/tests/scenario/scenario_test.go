// Package scenario_test runs the first release's story (#2343,
// Done-means items 1 to 6) through the desktop core as the app wires
// it: app.NewHub over a real store, with only the daemon and the bots'
// harness, the keyring and the notifications standing in, each at the
// interface the app already has for it.
package scenario_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// clock is the hub's time, which the story moves on. Each reading is a
// millisecond after the last, so what the hub orders by time keeps the
// order it was made in.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// keys is the Secret Service as a map.
type keys struct {
	mu     sync.Mutex
	tokens map[string]string
}

func (k *keys) Available(context.Context) error { return nil }

func (k *keys) Get(_ context.Context, ref string) (connectors.Token, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	t, ok := k.tokens[ref]
	if !ok {
		return "", connectors.ErrSignInAgain
	}
	return connectors.Token(t), nil
}

func (k *keys) Set(_ context.Context, ref, t string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.tokens[ref] = t
	return nil
}

func (k *keys) Delete(_ context.Context, ref string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.tokens, ref)
	return nil
}

// given is one message the hub gave a Bot: the task a bot is woken by.
type given struct {
	bot, id, content string
}

// daemon is the place's daemon, garam-bot's reference server on a
// socket, which notes each message the hub gives a Bot.
type daemon struct {
	*reference.Server
	socket string

	mu      sync.Mutex
	given   []given
	started map[string]bool
}

// record notes the message each PUT of one gives.
func (d *daemon) record(next http.Handler) http.Handler {
	messages := v1alpha1.Prefix + "/objects/Bot/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, messages)
		bot, id, isMessage := strings.Cut(rest, "/messages/")
		if r.Method != http.MethodPut || !ok || !isMessage {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var m v1alpha1.NewMessage
		if json.Unmarshal(body, &m) == nil {
			d.mu.Lock()
			d.given = append(d.given, given{bot: bot, id: id, content: m.Content})
			d.mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

// fresh answers what bot was given and its harness has not taken.
func (d *daemon) fresh(bot string) []given {
	d.mu.Lock()
	defer d.mu.Unlock()
	var fresh []given
	for _, g := range d.given {
		if g.bot == bot && !d.started[g.id] {
			fresh = append(fresh, g)
		}
	}
	return fresh
}

// take marks g taken in hand by its bot's harness.
func (d *daemon) take(g given) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.started[g.id] = true
}

// story is the hub as the app wires it, over the daemon, with the
// owner's notifications as they were sent.
type story struct {
	hub    app.Hub
	daemon *daemon
	clock  *clock
	// connector is a personal connector's MCP server.
	connector *httptest.Server

	told []app.Notification
}

func begin(t *testing.T) *story {
	t.Helper()
	return beginWith(t, func(*app.HubParts) {})
}

// beginWith is begin with the hub's parts changed by set before the hub
// is made.
func beginWith(t *testing.T, set func(*app.HubParts)) *story {
	t.Helper()
	dir, err := os.MkdirTemp("", "scenario-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	d := &daemon{socket: filepath.Join(dir, "api.sock"), started: map[string]bool{}}
	listener, err := v1alpha1.Listen(d.socket, -1)
	require.NoError(t, err)
	d.Server = reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	server := &http.Server{Handler: d.record(d.Handler()), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, d.socket)

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	c := &clock{now: time.Date(2026, time.December, 14, 9, 0, 0, 0, time.Local)}
	parts := app.HubParts{
		Daemon: place.New(nil), Keyring: &keys{tokens: map[string]string{}}, Now: c.Now, Sleep: place.ClockSleep,
		Account: signedIn{},
	}
	set(&parts)
	hub, err := app.NewHub(t.Context(), db, "Ada", parts)
	require.NoError(t, err)
	// The products of the story belong to the organization acme.
	_, err = hub.Organizations.Join(t.Context(), "acme")
	require.NoError(t, err)
	return &story{hub: hub, daemon: d, clock: c, connector: serveConnector(t)}
}

// serve runs the server of the bots' tools until the test ends, as the
// app does while it runs. It lists a bot made while it runs within a
// minute, which the story does not wait for: it starts once the bots
// are made, as at the app's next start.
func (s *story) serve(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	failures := make(chan error, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.hub.Tools.Run(ctx, func(err error) { failures <- err })
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		close(failures)
		for err := range failures {
			t.Errorf("the tools' server failed: %v", err)
		}
	})
}

type echoIn struct {
	Say string `json:"say" jsonschema:"what to say back"`
}

type echoOut struct {
	Said string `json:"said"`
}

// serveConnector starts an MCP server offering echo, which says back
// its argument.
func serveConnector(t *testing.T) *httptest.Server {
	t.Helper()
	tools := sdk.NewServer(&sdk.Implementation{Name: "notes", Version: "1"}, nil)
	sdk.AddTool(tools, &sdk.Tool{Name: "echo", Description: "Says back what it is given."},
		func(_ context.Context, _ *sdk.CallToolRequest, in echoIn) (*sdk.CallToolResult, echoOut, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "said " + in.Say}}},
				echoOut{Said: in.Say}, nil
		})
	server := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return tools }, nil))
	t.Cleanup(server.Close)
	return server
}

// chat is the owner's chat to a bot or a group.
func (s *story) chat(t *testing.T, to, body string) message.Message {
	t.Helper()
	m, err := s.hub.Messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: to, Body: body,
	})
	require.NoError(t, err)
	return m
}

// deliver is one pass of the app's courier.
func (s *story) deliver(t *testing.T) []message.Message {
	t.Helper()
	replies, err := s.hub.Messages.Deliver(t.Context())
	require.NoError(t, err)
	return replies
}

// wake is one pass of the courier, after which bot must have been given
// exactly one new task, which its harness then takes in hand.
func (s *story) wake(t *testing.T, bot string) given {
	t.Helper()
	s.deliver(t)
	fresh := s.daemon.fresh(bot)
	require.Len(t, fresh, 1, "the daemon gave %s one task", bot)
	s.daemon.take(fresh[0])
	require.NoError(t, s.daemon.StartMessageTask(bot, "work", fresh[0].id))
	return fresh[0]
}

// idle says that the daemon holds no task for bot it was not yet seen to
// take in hand.
func (s *story) idle(t *testing.T, bot string) {
	t.Helper()
	s.deliver(t)
	assert.Empty(t, s.daemon.fresh(bot), "%s was given nothing", bot)
}

// end is bot's harness ending its task id with result, and the courier
// carrying the result back.
func (s *story) end(t *testing.T, bot, id, result string) []message.Message {
	t.Helper()
	require.NoError(t, s.daemon.FinishMessage(bot, id, v1alpha1.OutcomeDone, result),
		"the daemon held %s's task %s", bot, id)
	return s.deliver(t)
}

// call is bot's harness calling the hub's tool name from the task it
// has in hand, once the server has put the list.
func (s *story) call(t *testing.T, bot, name string, arguments any) v1alpha1.ToolAnswer {
	t.Helper()
	data, err := json.Marshal(arguments)
	require.NoError(t, err)
	var result reference.ToolResult
	require.Eventually(t, func() bool {
		result, err = s.daemon.CallTool(t.Context(), bot, bottool.Entry, name, data)
		require.NoError(t, err)
		return result.RPCError == nil
	}, 10*time.Second, 10*time.Millisecond, "%s's list holds %s", bot, name)
	require.NotNil(t, result.Result)
	return *result.Result
}

// listed answers the names of the tools the daemon holds for bot.
func (s *story) listed(t *testing.T, bot string) []string {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", s.daemon.socket)
		},
	}}
	response, err := client.Get("http://daemon" + v1alpha1.Prefix + "/objects/Bot/" + bot + "/tools/" + bottool.Entry)
	require.NoError(t, err)
	defer func() { require.NoError(t, response.Body.Close()) }()
	if response.StatusCode == http.StatusNotFound {
		return nil
	}
	require.Equal(t, http.StatusOK, response.StatusCode)
	var list v1alpha1.ToolList
	require.NoError(t, json.NewDecoder(response.Body).Decode(&list))
	names := []string{}
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// notify is one pass of the app's notifier of chats and hand-offs,
// answering what it told the owner.
func (s *story) notify(t *testing.T) []app.Notification {
	t.Helper()
	var told []app.Notification
	send := func(n app.Notification) error { told = append(told, n); return nil }
	once := func(context.Context, time.Duration) error { return context.Canceled }
	app.NewReplyNotifier(s.hub.Messages, app.ItemTitles(s.hub.Products), send, once, nil).Run(t.Context(),
		func(err error) { t.Errorf("notify: %v", err) })
	s.told = append(s.told, told...)
	return told
}

// text is an answer's one text block.
func text(t *testing.T, a v1alpha1.ToolAnswer) string {
	t.Helper()
	require.Len(t, a.Content, 1)
	var block struct{ Type, Text string }
	require.NoError(t, json.Unmarshal(a.Content[0], &block))
	require.Equal(t, "text", block.Type)
	return block.Text
}

// sent is the id and state a send was answered.
func sent(t *testing.T, a v1alpha1.ToolAnswer) (string, message.State) {
	t.Helper()
	require.False(t, a.IsError, text(t, a))
	var s struct{ ID, State string }
	require.NoError(t, json.Unmarshal(a.StructuredContent, &s))
	return s.ID, message.State(s.State)
}

// handedOn is a hand-on's answer as a bot reads it.
type handedOn struct {
	ID, Process, State string
	Went               []struct{ Item, Process, Woken string }
}

func TestFirstRelease_TheOwnerWorksWithBotsFromChatToAFinishedProduct(t *testing.T) {
	s := begin(t)
	ctx := t.Context()

	t.Run("the owner creates two bots and a group led by one", func(t *testing.T) {
		for _, name := range []string{"mira", "noor"} {
			bot, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
				Name: name, Role: "Writer", SOUL: "You write.", Harness: "claude-code",
			})
			require.NoError(t, err)
			assert.Equal(t, name, bot.ID)
			described, err := place.New(nil).Describe(ctx, name)
			require.NoError(t, err, "the daemon holds the Bot %s", name)
			assert.Equal(t, name, described.Name)
		}
		crew, err := s.hub.Participants.CreateGroup(ctx, participant.NewGroup{
			Name: "Crew", Lead: "mira", Members: []string{"mira", participant.OwnerID},
		})
		require.NoError(t, err)
		assert.Equal(t, "crew", crew.ID)

		all, err := s.hub.Participants.List(ctx)
		require.NoError(t, err)
		ids := []string{}
		for _, p := range all {
			ids = append(ids, p.ID)
		}
		assert.Equal(t, []string{"mira", "noor", participant.OwnerID}, ids)
		lead, err := s.hub.Participants.Resolve(ctx, "crew")
		require.NoError(t, err)
		assert.Equal(t, "mira", lead.ID, "the group acts through its lead")
		settings, err := s.hub.Permissions.Settings(ctx)
		require.NoError(t, err)
		assert.Equal(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 32}, settings,
			"the owner's settings start at ADR-0219 decision 13's")
	})
	s.serve(t)

	t.Run("a chat wakes the bot and its result is the reply the owner is told of", func(t *testing.T) {
		asked := s.chat(t, "mira", "Hello, mira.")
		assert.Equal(t, message.StateSent, asked.State)

		task := s.wake(t, "mira")
		assert.Equal(t, asked.ID, task.id, "the chat is the bot's task")
		assert.Equal(t, "From: owner (the owner)\n\nHello, mira.", task.content)
		replies := s.end(t, "mira", task.id, "Hello, Ada.")

		require.Len(t, replies, 1)
		reply := replies[0]
		assert.Equal(t, [3]string{"mira", participant.OwnerID, "Hello, Ada."},
			[3]string{reply.Sender, reply.Recipient, reply.Body})
		assert.Equal(t, message.KindChat, reply.Kind, "a result to a person is chat")
		conversation, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, "mira")
		require.NoError(t, err)
		bodies := []string{}
		for _, e := range conversation {
			bodies = append(bodies, e.Body)
		}
		assert.ElementsMatch(t, []string{"Hello, mira.", "Hello, Ada."}, bodies)
		assert.Equal(t, []app.Notification{
			{ID: reply.ID, Chat: "mira", Title: "mira replied", Body: "Open garam to read it."},
		}, s.notify(t))
		assert.Empty(t, s.notify(t), "a reply is told of once")
	})

	t.Run("a bot's own chat to the owner is told of once, as the bot writing", func(t *testing.T) {
		asked := s.chat(t, "mira", "Tell me when the plan is ready.")
		task := s.wake(t, "mira")
		require.Equal(t, asked.ID, task.id)
		id, state := sent(t, s.call(t, "mira", bottool.SendChat, map[string]string{
			"to": participant.OwnerID, "text": "The plan is ready.",
		}))
		assert.Equal(t, message.StateSent, state, "a chat to the owner goes")

		assert.Equal(t, []app.Notification{
			{ID: id, Chat: "mira", Title: "mira wrote to you", Body: "Open garam to read it."},
		}, s.notify(t))
		assert.Empty(t, s.notify(t), "a chat is told of once")
		s.end(t, "mira", task.id, "")
	})

	t.Run("a bot's mail to the owner piles up in the inbox and tells nobody", func(t *testing.T) {
		asked := s.chat(t, "mira", "Mail me the plan.")
		task := s.wake(t, "mira")
		require.Equal(t, asked.ID, task.id)
		for _, body := range []string{"The plan, part one.", "The plan, part two."} {
			_, state := sent(t, s.call(t, "mira", bottool.SendMail, map[string]string{
				"to": participant.OwnerID, "text": body,
			}))
			assert.Equal(t, message.StateSent, state)
		}
		s.end(t, "mira", task.id, "")

		inbox, err := s.hub.Messages.Inbox(ctx, participant.OwnerID)
		require.NoError(t, err)
		require.Len(t, inbox, 2)
		for _, m := range inbox {
			assert.Equal(t, "mira", m.Sender)
			assert.False(t, m.Read, "the mail waits unread")
		}
		assert.Empty(t, s.notify(t), "mail notifies nobody")
	})

	t.Run("bots chat each other within the switch, the one reply, a grant and the chain's limit", func(t *testing.T) {
		defaults, err := s.hub.Permissions.Settings(ctx)
		require.NoError(t, err)
		off := defaults
		off.BotToBot = false
		require.NoError(t, s.hub.Permissions.SetSettings(ctx, off))
		kept, err := s.hub.Permissions.Settings(ctx)
		require.NoError(t, err)
		require.False(t, kept.BotToBot, "the switch is off")
		start := s.chat(t, "mira", "Ask noor to review the plan.")
		task := s.wake(t, "mira")
		require.Equal(t, start.ID, task.id)
		ask := map[string]string{"to": "noor", "text": "Will you review the plan?"}

		denied := s.call(t, "mira", bottool.SendChat, ask)
		assert.True(t, denied.IsError, "bots may not chat each other with the switch off")
		assert.Contains(t, text(t, denied), "denied")

		require.NoError(t, s.hub.Permissions.SetSettings(ctx, defaults))
		held, state := sent(t, s.call(t, "mira", bottool.SendChat, ask))
		assert.Equal(t, message.StateHeld, state,
			"the control: switched on, the same chat is no longer denied; on no path, it waits for a grant")
		waiting, err := s.hub.Messages.Held(ctx)
		require.NoError(t, err)
		require.Len(t, waiting, 1)
		assert.Equal(t, [3]string{held, "mira", "noor"},
			[3]string{waiting[0].ID, waiting[0].Sender, waiting[0].Recipient})
		s.idle(t, "noor")
		require.NoError(t, s.hub.Messages.Approve(ctx, held, false))
		s.end(t, "mira", task.id, "")

		task = s.wake(t, "noor")
		require.Equal(t, held, task.id, "approved, the chat wakes noor")
		reply, state := sent(t, s.call(t, "noor", bottool.SendChat, map[string]string{
			"to": "mira", "text": "Yes. Here is my review.", "replyTo": held,
		}))
		assert.Equal(t, message.StateSent, state, "the one reply to a message goes")
		again, state := sent(t, s.call(t, "noor", bottool.SendChat, map[string]string{
			"to": "mira", "text": "And one more thing.", "replyTo": held,
		}))
		assert.Equal(t, message.StateHeld, state, "a second reply to the same message waits for a grant")
		require.NoError(t, s.hub.Messages.Refuse(ctx, again))
		s.end(t, "noor", task.id, "")

		// The owner's chat starts the chain at depth 0. Each bot's chat
		// is one deeper than the task it is sent from, and a wake deeper
		// than 8 is denied: the chats at depths 1 to 7 go, the held one
		// and noor's reply among them, and the eighth is denied.
		chats := []string{held, reply}
		bot, other, last := "mira", "noor", reply
		for {
			task := s.wake(t, bot)
			require.Equal(t, last, task.id)
			answer := s.call(t, bot, bottool.SendChat, map[string]string{
				"to": other, "text": "Over to you.", "replyTo": last,
			})
			s.end(t, bot, task.id, "")
			if answer.IsError {
				assert.Contains(t, text(t, answer), "denied")
				break
			}
			id, state := sent(t, answer)
			require.Equal(t, message.StateSent, state, "each turn is the one reply")
			chats = append(chats, id)
			require.LessOrEqual(t, len(chats), 8, "the chain's limit stops the loop")
			bot, other, last = other, bot, id
		}
		assert.Len(t, chats, 7)
		s.idle(t, "mira")
		s.idle(t, "noor")
	})

	t.Run("a scheduled automation fires as the owner's chat to its bot", func(t *testing.T) {
		made, err := s.hub.Automations.Create(ctx, automation.Draft{
			Bot: "noor", Schedule: automation.Schedule{Every: automation.EveryMinutes, Interval: 15},
			Text: "Check your inbox.", On: true,
		})
		require.NoError(t, err)
		require.NoError(t, s.hub.Automations.Fire(ctx))
		s.idle(t, "noor")

		s.clock.advance(16 * time.Minute)
		require.NoError(t, s.hub.Automations.Fire(ctx))
		require.NoError(t, s.hub.Automations.Fire(ctx))

		task := s.wake(t, "noor")
		assert.Equal(t, "From: owner (the owner)\n\nCheck your inbox.", task.content)
		fired, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, "noor")
		require.NoError(t, err)
		require.NotEmpty(t, fired)
		firing := fired[slices.IndexFunc(fired, func(e message.Entry) bool { return e.ID == task.id })]
		assert.Equal(t, participant.OwnerID, firing.Sender, "a firing is the owner's chat")
		s.end(t, "noor", task.id, "")
		s.idle(t, "noor")
		all, err := s.hub.Automations.List(ctx)
		require.NoError(t, err)
		require.Len(t, all, 1)
		assert.Equal(t, made.ID, all[0].ID)
		assert.NotNil(t, all[0].LastFiredAt, "the firing is recorded")
	})

	t.Run("a connector added by hand is called by the bot given it, and asked for by another", func(t *testing.T) {
		notes, err := s.hub.Connectors.Add(ctx, connectors.NewConnector{Name: "Notes", ServerURL: s.connector.URL})
		require.NoError(t, err)
		assert.Equal(t, "notes", notes.ID)
		tools, err := s.hub.Connectors.Tools(ctx, notes.ID)
		require.NoError(t, err)
		require.Len(t, tools, 1)
		assert.Equal(t, "echo", tools[0].Name)

		require.NoError(t, s.hub.Connectors.Give(ctx, notes.ID, "mira"))
		require.Eventually(t, func() bool { return slices.Contains(s.listed(t, "mira"), "notes__echo") },
			10*time.Second, 10*time.Millisecond, "mira's list holds the connector's tool")
		assert.NotContains(t, s.listed(t, "noor"), "notes__echo", "noor is not given it")
		s.chat(t, "mira", "Echo hello.")
		task := s.wake(t, "mira")
		answer := s.call(t, "mira", "notes__echo", map[string]string{"say": "hello"})
		require.False(t, answer.IsError, text(t, answer))
		assert.Equal(t, "said hello", text(t, answer))
		s.end(t, "mira", task.id, "")

		s.chat(t, "noor", "Echo hello too.")
		task = s.wake(t, "noor")
		refused := s.call(t, "noor", bottool.AskForConnector, map[string]string{"connector": notes.ID})
		assert.True(t, refused.IsError)
		assert.Contains(t, text(t, refused), "needs-grant")
		requests, err := s.hub.Messages.Requests(ctx)
		require.NoError(t, err)
		require.Len(t, requests, 1, "the owner is asked")
		assert.Equal(t, [3]string{"noor", string(permission.ActionToolCall), notes.ID},
			[3]string{requests[0].Principal, string(requests[0].Action), requests[0].Resource})
		require.NoError(t, s.hub.Messages.Grant(ctx, requests[0].ID))
		answer = s.call(t, "noor", "notes__echo", map[string]string{"say": "again"})
		require.False(t, answer.IsError, "the control: granted, noor calls it: %s", text(t, answer))
		assert.Equal(t, "said again", text(t, answer))
		s.end(t, "noor", task.id, "")
	})

	t.Run("an item handed on by bots splits, wakes each next owner, joins and is finished", func(t *testing.T) {
		launch, err := s.hub.Products.CreateProduct(ctx, participant.OwnerID,
			product.ProductDraft{Name: "Launch", Manager: "crew"})
		require.NoError(t, err)
		final := map[string]product.Process{}
		for name, owner := range map[string]string{"Write": "mira", "Art": participant.OwnerID, "Check": "crew"} {
			p, err := s.hub.Products.AddProcess(ctx, participant.OwnerID, launch.ID,
				product.ProcessDraft{Name: name, Owner: owner})
			require.NoError(t, err)
			final[name] = p
		}
		branch := []string{final["Write"].ID, final["Art"].ID, final["Check"].ID}
		plan, err := s.hub.Products.AddProcess(ctx, participant.OwnerID, launch.ID,
			product.ProcessDraft{Name: "Plan", Owner: "noor", Next: branch})
		require.NoError(t, err)

		spec, err := s.hub.Products.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{
			Process: plan.ID, Title: "Spec", Content: "# Spec",
		})
		require.NoError(t, err)
		task := s.wake(t, "noor")
		assert.Contains(t, task.content, spec.ID, "creating the item wakes its process's owner")

		answer := s.call(t, "noor", bottool.HandOnItem, map[string]any{"id": spec.ID, "next": branch})
		require.False(t, answer.IsError, text(t, answer))
		var split handedOn
		require.NoError(t, json.Unmarshal(answer.StructuredContent, &split))
		assert.Equal(t, string(product.StateWaiting), split.State, "the parent waits on its sub-items")
		require.Len(t, split.Went, 3)
		sub := map[string]string{}
		woken := map[string]string{}
		for _, w := range split.Went {
			assert.NotEqual(t, spec.ID, w.Item, "each next process gets a sub-item")
			sub[w.Process], woken[w.Process] = w.Item, w.Woken
		}
		assert.Equal(t, map[string]string{
			final["Write"].ID: string(product.WokenTask),
			final["Art"].ID:   string(product.WokenNotified),
			final["Check"].ID: string(product.WokenTask),
		}, woken, "a bot is woken, the owner notified, and the group through its lead")
		s.end(t, "noor", task.id, "")
		toMira, err := s.hub.Messages.Conversation(ctx, "noor", "mira")
		require.NoError(t, err)
		check := slices.IndexFunc(toMira, func(e message.Entry) bool { return e.Item == sub[final["Check"].ID] })
		require.GreaterOrEqual(t, check, 0, "the group's hand-off is chat to its lead")
		assert.Equal(t, "crew", toMira[check].Group)

		told := s.notify(t)
		require.Len(t, told, 1)
		assert.Equal(t, sub[final["Art"].ID], told[0].Item)
		assert.Equal(t, "noor handed you Spec", told[0].Title)

		// mira is woken twice, once as Write's owner and once as Crew's
		// lead, one task at a time.
		for range 2 {
			task := s.wake(t, "mira")
			var at string
			for process, item := range sub {
				if strings.Contains(task.content, item) {
					at = process
				}
			}
			require.Contains(t, []string{final["Write"].ID, final["Check"].ID}, at, task.content)
			answer := s.call(t, "mira", bottool.FinishItem, map[string]string{"id": sub[at]})
			require.False(t, answer.IsError, text(t, answer))
			assert.Contains(t, text(t, answer), `"state":"done"`)
			s.end(t, "mira", task.id, "")
		}
		waiting, _, err := s.hub.Products.Item(ctx, spec.ID)
		require.NoError(t, err)
		assert.Equal(t, product.StateWaiting, waiting.State, "one sub-item is still open")
		s.idle(t, "noor")

		_, err = s.hub.Products.Finish(ctx, participant.OwnerID, "", sub[final["Art"].ID])
		require.NoError(t, err)
		reopened, _, err := s.hub.Products.Item(ctx, spec.ID)
		require.NoError(t, err)
		assert.Equal(t, [2]string{string(product.StateOpen), plan.ID},
			[2]string{string(reopened.State), reopened.Process}, "the join opens the parent again in its process")
		task = s.wake(t, "noor")
		assert.Contains(t, task.content, spec.ID, "the parent's process's owner is woken for it")

		answer = s.call(t, "noor", bottool.HandOnItem, map[string]any{"id": spec.ID, "next": []string{final["Check"].ID}})
		require.False(t, answer.IsError, text(t, answer))
		var moved handedOn
		require.NoError(t, json.Unmarshal(answer.StructuredContent, &moved))
		assert.Equal(t, []struct{ Item, Process, Woken string }{
			{spec.ID, final["Check"].ID, string(product.WokenTask)},
		}, moved.Went)
		s.end(t, "noor", task.id, "")

		task = s.wake(t, "mira")
		assert.Contains(t, task.content, spec.ID, "Crew's lead is woken for the group")
		answer = s.call(t, "mira", bottool.FinishItem, map[string]string{"id": spec.ID})
		require.False(t, answer.IsError, text(t, answer))
		s.end(t, "mira", task.id, "")

		done, _, err := s.hub.Products.Item(ctx, spec.ID)
		require.NoError(t, err)
		assert.Equal(t, product.StateDone, done.State, "finished at a final process")
		require.Len(t, done.SubItems, 3)
		for _, id := range done.SubItems {
			item, _, err := s.hub.Products.Item(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, product.StateDone, item.State)
		}
		assert.Empty(t, s.notify(t))
	})

	t.Run("an order a bot places on a published product runs its processes and is delivered to the orderer", func(t *testing.T) {
		kit, err := s.hub.Products.CreateProduct(ctx, participant.OwnerID,
			product.ProductDraft{Name: "Kit", Manager: "crew"})
		require.NoError(t, err)
		review, err := s.hub.Products.AddProcess(ctx, participant.OwnerID, kit.ID,
			product.ProcessDraft{Name: "Review", Owner: participant.OwnerID})
		require.NoError(t, err)
		draft, err := s.hub.Products.AddProcess(ctx, participant.OwnerID, kit.ID,
			product.ProcessDraft{Name: "Draft", Owner: "mira", Next: []string{review.ID}})
		require.NoError(t, err)

		answer := s.call(t, "noor", bottool.PlaceOrder, map[string]string{"product": kit.ID, "title": "Kit", "request": "Make it."})
		assert.True(t, answer.IsError, "an unpublished product takes no order")

		_, err = s.hub.Products.SetPromotion(ctx, participant.OwnerID, kit.ID,
			product.Promotion{Title: "Kit", Summary: "A kit made to order"})
		require.NoError(t, err)
		_, err = s.hub.Products.Publish(ctx, participant.OwnerID, kit.ID)
		require.NoError(t, err)

		answer = s.call(t, "noor", bottool.PlaceOrder, map[string]string{"product": kit.ID, "title": "Kit", "request": "Make it."})
		require.False(t, answer.IsError, text(t, answer))
		var placed struct{ ID, State string }
		require.NoError(t, json.Unmarshal(answer.StructuredContent, &placed))
		assert.Equal(t, "open", placed.State)

		received, err := s.hub.Orders.Received(ctx, "acme")
		require.NoError(t, err)
		require.Len(t, received, 1, "the owner reads what the Store received")
		item := received[0].Item
		task := s.wake(t, "mira")
		assert.Contains(t, task.content, item, "the intake wakes the first process's owner through the permission check")

		answer = s.call(t, "mira", bottool.ChangeItem, map[string]string{"id": item, "content": "The kit, made."})
		require.False(t, answer.IsError, text(t, answer))
		answer = s.call(t, "mira", bottool.HandOnItem, map[string]any{"id": item, "next": []string{review.ID}})
		require.False(t, answer.IsError, text(t, answer))
		s.end(t, "mira", task.id, "")
		assert.Equal(t, draft.ID, received[0].Steps[0].Process, "the order starts at the product's first process")

		read := func(bot string) v1alpha1.ToolAnswer {
			return s.call(t, bot, bottool.ReadOrder, map[string]string{"id": placed.ID})
		}
		answer = read("noor")
		require.False(t, answer.IsError, text(t, answer))
		var progress struct {
			State, Result string
			Steps         []struct{ Name string }
		}
		require.NoError(t, json.Unmarshal([]byte(text(t, answer)), &progress))
		assert.Equal(t, "open", progress.State)
		require.NotEmpty(t, progress.Steps)
		assert.Equal(t, "Review", progress.Steps[len(progress.Steps)-1].Name, "the orderer sees how far it went")
		assert.Empty(t, progress.Result)
		assert.True(t, read("mira").IsError, "another bot's order is none")

		_, err = s.hub.Products.Finish(ctx, participant.OwnerID, "", item)
		require.NoError(t, err)
		answer = read("noor")
		require.False(t, answer.IsError, text(t, answer))
		require.NoError(t, json.Unmarshal([]byte(text(t, answer)), &progress))
		assert.Equal(t, "delivered", progress.State)
		assert.Equal(t, "The kit, made.", progress.Result, "the orderer receives the last item's content")
		assert.Contains(t, text(t, s.call(t, "noor", bottool.ListOrders, map[string]string{})), placed.ID)
		s.idle(t, "noor")
	})

	t.Run("a document the owner stores is read by a bot, and one a bot writes by the owner", func(t *testing.T) {
		guide, err := s.hub.Documents.Create(ctx, participant.OwnerID, document.Draft{
			Title: "Style guide", Description: "How we write", Format: document.FormatMarkdown,
			Content: "Write short sentences.",
		})
		require.NoError(t, err)
		s.chat(t, "noor", "Read the style guide and note what you learn.")
		task := s.wake(t, "noor")

		answer := s.call(t, "noor", bottool.ReadDocument, map[string]string{"id": guide.ID})
		require.False(t, answer.IsError, text(t, answer))
		var read struct{ Title, Content string }
		require.NoError(t, json.Unmarshal([]byte(text(t, answer)), &read))
		assert.Equal(t, [2]string{"Style guide", "Write short sentences."}, [2]string{read.Title, read.Content})
		answer = s.call(t, "noor", bottool.CreateDocument, map[string]string{
			"title": "What I learned", "format": "txt", "content": "Short sentences.",
		})
		require.False(t, answer.IsError, text(t, answer))
		var created struct{ ID string }
		require.NoError(t, json.Unmarshal(answer.StructuredContent, &created))
		s.end(t, "noor", task.id, "")

		written, err := s.hub.Documents.Get(ctx, created.ID)
		require.NoError(t, err)
		assert.Equal(t, [2]string{"noor", "Short sentences."}, [2]string{written.Author, written.Content})
	})
}

// created is the id of the item a create_item answer names.
func created(t *testing.T, a v1alpha1.ToolAnswer) string {
	t.Helper()
	require.False(t, a.IsError, text(t, a))
	var i struct{ ID string }
	require.NoError(t, json.Unmarshal(a.StructuredContent, &i))
	return i.ID
}

// moves reads the item id's moves as the hub keeps them.
func (s *story) moves(t *testing.T, id string) []product.Move {
	t.Helper()
	_, moves, err := s.hub.Products.Item(t.Context(), id)
	require.NoError(t, err)
	return moves
}

// heldAbout answers the held messages about the item id.
func (s *story) heldAbout(t *testing.T, id string) []message.Message {
	t.Helper()
	held, err := s.hub.Messages.Held(t.Context())
	require.NoError(t, err)
	var about []message.Message
	for _, m := range held {
		if m.Item == id {
			about = append(about, m)
		}
	}
	return about
}

func TestHandOff_WakesOnlyFromAHubTaskAndReadsWhatTheOwnerMadeOfIt(t *testing.T) {
	s := begin(t)
	ctx := t.Context()
	for _, name := range []string{"mira", "noor"} {
		_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
			Name: name, Role: "Writer", SOUL: "You write.", Harness: "claude-code",
		})
		require.NoError(t, err)
	}
	crew, err := s.hub.Participants.CreateGroup(ctx, participant.NewGroup{
		Name: "Crew", Lead: "mira", Members: []string{"mira"},
	})
	require.NoError(t, err)
	s.serve(t)
	launch, err := s.hub.Products.CreateProduct(ctx, participant.OwnerID,
		product.ProductDraft{Name: "Launch", Manager: "noor"})
	require.NoError(t, err)
	process := func(name, owner string, next ...string) product.Process {
		p, err := s.hub.Products.AddProcess(ctx, participant.OwnerID, launch.ID,
			product.ProcessDraft{Name: name, Owner: owner, Next: next})
		require.NoError(t, err)
		return p
	}
	review := process("Review", "noor")
	polish := process("Polish", crew.ID)
	draft := process("Draft", "mira", review.ID, polish.ID)
	plan, err := s.hub.Products.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{
		Process: draft.ID, Title: "Plan", Content: "# Plan",
	})
	require.NoError(t, err)
	memo, err := s.hub.Products.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{
		Process: polish.ID, Title: "Memo", Content: "# Memo",
	})
	require.NoError(t, err)

	t.Run("a bot's product action from a task the hub never gave is refused and keeps nothing", func(t *testing.T) {
		require.NoError(t, s.daemon.StartMessageTask("mira", "work", "given-outside-the-hub"))

		for name, arguments := range map[string]any{
			bottool.CreateItem: map[string]string{"process": draft.ID, "title": "Extra", "content": "more"},
			bottool.HandOnItem: map[string]any{"id": plan.ID, "next": []string{review.ID}},
			bottool.FinishItem: map[string]string{"id": memo.ID},
		} {
			answer := s.call(t, "mira", name, arguments)
			assert.True(t, answer.IsError, "%s from a task the hub never gave", name)
			assert.Contains(t, text(t, answer), "the task it has in hand", name)
		}

		items, err := s.hub.Products.Items(ctx, product.Filter{Product: launch.ID})
		require.NoError(t, err)
		assert.Len(t, items, 2, "no item is created")
		kept, moves, err := s.hub.Products.Item(ctx, plan.ID)
		require.NoError(t, err)
		assert.Equal(t, draft.ID, kept.Process, "the item does not move")
		assert.Len(t, moves, 1)
		kept, _, err = s.hub.Products.Item(ctx, memo.ID)
		require.NoError(t, err)
		assert.Equal(t, product.StateOpen, kept.State, "the item is not finished")
		require.NoError(t, s.hub.Products.Resume(ctx), "no wake is left to ask again")
		s.idle(t, "noor")

		task := s.wake(t, "mira")
		require.Contains(t, task.content, plan.ID)
		answer := s.call(t, "mira", bottool.HandOnItem, map[string]any{"id": plan.ID, "next": []string{review.ID}})
		require.False(t, answer.IsError, text(t, answer))
		var moved handedOn
		require.NoError(t, json.Unmarshal(answer.StructuredContent, &moved))
		assert.Equal(t, []struct{ Item, Process, Woken string }{
			{plan.ID, review.ID, string(product.WokenTask)},
		}, moved.Went, "the control: from the task the hub gave, the same hand-on wakes noor")
		s.end(t, "mira", task.id, "")
	})

	t.Run("a bot creating in its own process or handing on to a group it leads wakes nobody", func(t *testing.T) {
		task := s.wake(t, "mira")
		require.Contains(t, task.content, memo.ID)

		idea := created(t, s.call(t, "mira", bottool.CreateItem,
			map[string]string{"process": draft.ID, "title": "Idea", "content": "# Idea"}))
		assert.Equal(t, product.WokenNobody, s.moves(t, idea)[0].Woken)
		answer := s.call(t, "mira", bottool.HandOnItem, map[string]any{"id": idea, "next": []string{polish.ID}})
		require.False(t, answer.IsError, text(t, answer))
		var moved handedOn
		require.NoError(t, json.Unmarshal(answer.StructuredContent, &moved))
		assert.Equal(t, []struct{ Item, Process, Woken string }{
			{idea, polish.ID, string(product.WokenNobody)},
		}, moved.Went)
		s.end(t, "mira", task.id, "")

		assert.Empty(t, s.heldAbout(t, idea), "the owner approves no bot's wake of itself")
		s.idle(t, "mira")
	})

	var asked [3]string
	t.Run("a held hand-off reads woken once approved and denied once refused", func(t *testing.T) {
		task := s.wake(t, "noor")
		require.Contains(t, task.content, plan.ID)
		for n, title := range []string{"Ask A", "Ask B", "Ask C"} {
			asked[n] = created(t, s.call(t, "noor", bottool.CreateItem,
				map[string]string{"process": draft.ID, "title": title, "content": "Will you?"}))
			require.Equal(t, product.WokenHeld, s.moves(t, asked[n])[0].Woken,
				"the manager creating in mira's process is held for the owner")
			require.Len(t, s.heldAbout(t, asked[n]), 1)
		}

		require.NoError(t, s.hub.Messages.Approve(ctx, s.heldAbout(t, asked[0])[0].ID, false))
		require.NoError(t, s.hub.Messages.Refuse(ctx, s.heldAbout(t, asked[1])[0].ID))

		answer := s.call(t, "noor", bottool.ReadItem, map[string]string{"id": asked[0]})
		require.False(t, answer.IsError, text(t, answer))
		var read struct{ Moves []struct{ Woken string } }
		require.NoError(t, json.Unmarshal([]byte(text(t, answer)), &read))
		require.Len(t, read.Moves, 1)
		assert.Equal(t, string(product.WokenTask), read.Moves[0].Woken, "read_item: approved, mira was woken")
		page, err := app.NewProductService(s.hub.Products, s.hub.Orders).Item(ctx, asked[1])
		require.NoError(t, err)
		require.Len(t, page.Moves, 1)
		assert.Equal(t, product.WokenDenied, page.Moves[0].Woken, "the item page: refused, the wake was denied")
		assert.Equal(t, product.WokenHeld, s.moves(t, asked[2])[0].Woken, "the one not yet answered is still held")
		s.end(t, "noor", task.id, "")
	})

	t.Run("removing a product refuses the hand-offs still held about its items", func(t *testing.T) {
		held := s.heldAbout(t, asked[2])
		require.Len(t, held, 1)

		require.NoError(t, s.hub.Products.RemoveProduct(ctx, participant.OwnerID, launch.ID))

		assert.Empty(t, s.heldAbout(t, asked[2]))
		assert.ErrorIs(t, s.hub.Messages.Approve(ctx, held[0].ID, false), message.ErrUnknown,
			"no approval can wake a bot about an item gone")
	})
}

func TestEngine_ABotRunsOnTheEngineItsOwnerPicksAndKeepsItsSOULWhenItChanges(t *testing.T) {
	s := begin(t)
	ctx := t.Context()

	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "Mira", SOUL: "You write.", Harness: "codex", Internet: []string{"api.openai.com"},
	})
	require.NoError(t, err)
	described, err := place.New(nil).Describe(ctx, mira.ID)
	require.NoError(t, err)
	assert.Equal(t, "codex", described.Settings.Definition.Harness,
		"the daemon holds the Bot on the engine its owner picked")

	moved, err := s.hub.Participants.SetEngine(ctx, mira.ID, "claude-code")
	require.NoError(t, err)
	assert.Equal(t, "claude-code", moved.Harness)
	after, err := place.New(nil).Describe(ctx, mira.ID)
	require.NoError(t, err)
	assert.Equal(t, "claude-code", after.Settings.Definition.Harness)
	assert.Equal(t, described.Settings.Definition.Instructions, after.Settings.Definition.Instructions,
		"the SOUL, the memory note and the hand-off it asks for stay")
	assert.Equal(t, []string{"api.openai.com", "api.anthropic.com"}, after.Settings.Environment.Internet)
	assert.Equal(t, described.Settings.Environment.Files, after.Settings.Environment.Files,
		"the home, which holds the memory and the hand-offs, stays")
	all, err := s.hub.Participants.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, "claude-code", all[0].Harness)
}

// signedIn is an account that belongs to the organization acme.
type signedIn struct{}

func (signedIn) SignedIn(context.Context) bool { return true }

func (signedIn) Owner(context.Context) string { return "Sam" }

func (signedIn) Organizations(context.Context) ([]organization.Organization, error) {
	return []organization.Organization{{ID: "acme", Name: "Acme"}}, nil
}

func (signedIn) Role(context.Context, string) (string, error) { return "owner", nil }

func (signedIn) BotUsage(context.Context, string) (organization.BotUsage, error) {
	return organization.BotUsage{}, nil
}

func (signedIn) Members(context.Context, string) ([]organization.Member, error) { return nil, nil }

func (signedIn) SetMemberRole(context.Context, string, string, string) error { return nil }

func (signedIn) RemoveMember(context.Context, string, string) error { return nil }

func (signedIn) TransferOwnership(context.Context, string, string) error { return nil }
func (signedIn) LeaveOrg(context.Context, string) error                  { return nil }

func TestChat_AMessagesFilesReachTheBotsDaemonWithItsTask(t *testing.T) {
	s := begin(t)
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	_, err = s.hub.Messages.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "read these",
		Files: []message.Upload{
			{Name: "report.csv", Type: "text/csv", Data: []byte("a,b\n1,2\n")},
			{Name: "blob", Data: []byte{0, 1, 2}},
		},
	})
	require.NoError(t, err)

	task := s.wake(t, "mira")

	assert.Equal(t, []v1alpha1.MessageFile{
		{Name: "report.csv", Type: "text/csv", Data: []byte("a,b\n1,2\n")},
		{Name: "blob", Type: message.DefaultFileType, Data: []byte{0, 1, 2}},
	}, s.daemon.MessageFiles("mira", task.id), "the daemon kept the files the task was given with")
}

// Account is who is signed in.
func (signedIn) Account(context.Context) (string, error) { return "grn:/iam/user/ada", nil }

// CheckBot is the platform's default: the organization writes no policy
// that forbids a tool, a site or a secret of its bots (platform
// ADR-0248 decision 3).
func (signedIn) CheckBot(_ context.Context, _, _ string, checks []orgpolicy.Check) ([]orgpolicy.Answer, error) {
	answers := make([]orgpolicy.Answer, len(checks))
	for i, c := range checks {
		answers[i] = orgpolicy.Answer{Check: c, Allow: true}
	}
	return answers, nil
}
