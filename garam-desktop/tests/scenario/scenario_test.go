// Package scenario_test runs the first release's story (#2343,
// Done-means items 1 to 6) through the desktop core as the app wires
// it: app.NewHub over a real store, with only the daemon and the bots'
// harness, the keyring and the notifications standing in, each at the
// interface the app already has for it.
package scenario_test

import (
	"bytes"
	"context"
	"database/sql"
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

	"github.com/garamsh/garam/bot/api/hubtool"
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
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/card"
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
	// removals are the Bots whose folders were checked or asked to go and
	// the Bots deleted, in that order.
	removals []string
	// refused are the removals, as removals names them, the daemon
	// answers with this error instead, and permanent the Bots whose
	// folders were asked to be removed for good.
	refused   map[string]v1alpha1.Error
	permanent []string
	// serveWork, where set, answers the requests it takes for itself.
	serveWork func(http.ResponseWriter, *http.Request) bool
}

// record notes the message each PUT of one gives.
func (d *daemon) record(next http.Handler) http.Handler {
	messages := v1alpha1.Prefix + "/objects/Bot/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		served := d.serveWork
		d.mu.Unlock()
		if served != nil && served(w, r) {
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, messages)
		what := ""
		if name, found := strings.CutSuffix(rest, "/folders/remove"); ok && found {
			what = "folders " + name
			d.noteRemoval(name, r)
		} else if name, found := strings.CutSuffix(rest, "/folders/check"); ok && found {
			what = "check " + name
		} else if ok && r.Method == http.MethodDelete && !strings.Contains(rest, "/") {
			what = "bot " + rest
		}
		if what != "" {
			d.removed(what)
			if refusal, refused := d.refusal(what); refused {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(refusal)
				return
			}
		}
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

func (d *daemon) removed(what string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removals = append(d.removals, what)
}

// noteRemoval keeps that name's folders were asked to go for good,
// where they were.
func (d *daemon) noteRemoval(name string, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var removal v1alpha1.FolderRemoval
	if json.Unmarshal(body, &removal) != nil || !removal.Permanent {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.permanent = append(d.permanent, name)
}

// refuse has the daemon answer the removal what with err.
func (d *daemon) refuse(what string, err v1alpha1.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.refused == nil {
		d.refused = map[string]v1alpha1.Error{}
	}
	d.refused[what] = err
}

func (d *daemon) refusal(what string) (v1alpha1.Error, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	err, refused := d.refused[what]
	return err, refused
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
	// db is what the hub keeps.
	db *sql.DB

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
		Account: signedIn{}, Automations: filepath.Join(t.TempDir(), "automations"),
	}
	set(&parts)
	hub, err := app.NewHub(t.Context(), db, "Ada", parts)
	require.NoError(t, err)
	_, err = hub.Organizations.Follow(t.Context())
	require.NoError(t, err)
	return &story{hub: hub, daemon: d, clock: c, connector: serveConnector(t), db: db}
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
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: to, Body: body, Own: true,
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
	app.NewReplyNotifier(s.hub.Messages, send, once, nil).Run(t.Context(),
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
		assert.Equal(t, permission.Settings{MailsPerHour: 30, WakeDepth: 8, Wakes: 32}, settings,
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
			{ID: reply.ID, Chat: "mira", Thread: "mira", Title: "mira replied", Body: "Open garam to read it."},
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
			{ID: id, Chat: "mira", Thread: "mira", Title: "mira wrote to you", Body: "Open garam to read it."},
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

	t.Run("a bot reaches another by mail alone, which waits for the owner's grant and wakes nobody", func(t *testing.T) {
		start := s.chat(t, "mira", "Ask noor to review the plan.")
		task := s.wake(t, "mira")
		require.Equal(t, start.ID, task.id)

		denied := s.call(t, "mira", bottool.SendChat, map[string]string{"to": "noor", "text": "Will you review the plan?"})
		assert.True(t, denied.IsError, "a bot does not chat a bot")
		assert.Contains(t, text(t, denied), "denied")

		held, state := sent(t, s.call(t, "mira", bottool.SendMail, map[string]string{
			"to": "noor", "text": "Will you review the plan?",
		}))
		assert.Equal(t, message.StateHeld, state, "sharing the PC grants nothing: the mail waits for the owner")
		waiting, err := s.hub.Messages.Held(ctx)
		require.NoError(t, err)
		require.Len(t, waiting, 1)
		assert.Equal(t, [3]string{held, "mira", "noor"},
			[3]string{waiting[0].ID, waiting[0].Sender, waiting[0].Recipient})
		require.NoError(t, s.hub.Messages.Approve(ctx, held, true))
		s.idle(t, "noor")
		inbox, err := s.hub.Messages.Inbox(ctx, "noor")
		require.NoError(t, err)
		require.Len(t, inbox, 1)
		assert.Equal(t, held, inbox[0].ID, "approved, the mail waits in noor's inbox")

		again, state := sent(t, s.call(t, "mira", bottool.SendMail, map[string]string{
			"to": "noor", "text": "And one more thing.",
		}))
		assert.Equal(t, message.StateSent, state, "approved for good, the next mail goes")
		s.end(t, "mira", task.id, "")
		s.idle(t, "noor")
		require.NoError(t, s.hub.Messages.MarkRead(ctx, "noor", held))
		require.NoError(t, s.hub.Messages.MarkRead(ctx, "noor", again))
		s.idle(t, "mira")
	})

	t.Run("a scheduled automation fires as the owner's chat to its bot", func(t *testing.T) {
		made, err := s.hub.Automations.Create(ctx, automation.Draft{
			Spec: automation.Spec{
				Bot: "noor", Schedule: &automation.Schedule{Every: automation.EveryMinutes, Interval: 15}, On: true,
				Allow: automation.Allow{Tools: []string{"list_inbox"}},
			},
			Instruction: "Check your inbox.",
		})
		require.NoError(t, err)
		require.NoError(t, s.hub.Automations.Fire(ctx))
		s.idle(t, "noor")

		// The place keeps a login for claude-code, so noor runs on a
		// subscription, and its due time sends as another's does.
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
		allowed := s.call(t, "noor", "list_inbox", map[string]string{})
		assert.False(t, allowed.IsError, "a tool on the allow list is called: %s", text(t, allowed))
		refused := s.call(t, "noor", "list_contacts", map[string]string{})
		assert.True(t, refused.IsError, "a tool off the allow list is refused")
		assert.Contains(t, text(t, refused), "allow list")
		s.end(t, "noor", task.id, "")
		s.idle(t, "noor")
		all, err := s.hub.Automations.List(ctx)
		require.NoError(t, err)
		require.Len(t, all, 1)
		assert.Equal(t, made.ID, all[0].ID)
		assert.NotNil(t, all[0].Status.LastFiredAt, "the firing is recorded")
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
		asked := s.call(t, "noor", hubtool.AskInChat, map[string]string{
			"kind": "connector", "question": "May I use Notes?", "connector": notes.ID,
		})
		require.False(t, asked.IsError, text(t, asked))
		s.end(t, "noor", task.id, "")
		cards, err := s.hub.Cards.OpenCards(ctx)
		require.NoError(t, err)
		require.Len(t, cards, 1, "the owner is asked")
		assert.Equal(t, [2]string{"noor", string(card.KindConnector)},
			[2]string{cards[0].Bot, string(cards[0].Kind)})
		_, err = s.hub.Cards.Answer(ctx, cards[0].ID, cards[0].Revision,
			card.Answer{Action: card.Accept, Pick: card.AllowAlways}, "Give")
		require.NoError(t, err)
		task = s.wake(t, "noor")
		answer = s.call(t, "noor", "notes__echo", map[string]string{"say": "again"})
		require.False(t, answer.IsError, "the control: granted, noor calls it: %s", text(t, answer))
		assert.Equal(t, "said again", text(t, answer))
		s.end(t, "noor", task.id, "")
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

func (signedIn) KeyringLocked(context.Context) bool { return false }

func (signedIn) Owner(context.Context) string { return "Sam" }

func (signedIn) Organizations(context.Context) ([]organization.Organization, error) {
	return []organization.Organization{{ID: "acme", Name: "Acme"}}, nil
}

func (signedIn) Role(context.Context, string) (string, error) { return "owner", nil }

func (signedIn) BotUsage(context.Context, string) (organization.BotUsage, error) {
	return organization.BotUsage{}, nil
}

func (signedIn) Members(context.Context, string) ([]organization.Member, error) { return nil, nil }

func (signedIn) LeaveOrg(context.Context, string) error { return nil }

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
