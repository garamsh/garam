//go:build !windows

// The daemon these stand the app against names who calls it by the
// socket's peer credentials, which Windows gives nobody, so it cannot
// run there; the app offers no bot there either (ADR-0477).

package account_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	botaccesssqlite "github.com/garamsh/garam/garam-desktop/internal/botaccess/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantdaemon "github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// mark is in every word of the chat's work, and in nothing else.
const mark = "kept-on-this-pc"

// working is a daemon and a roster of the bot mira, whose daemon says
// what it works on.
type working struct{}

func (working) Bots(context.Context) ([]place.Bot, error) {
	bot := place.Bot{Name: "mira", Available: &place.Availability{Status: "True"}}
	bot.Activity.Current = &v1alpha1.CurrentTask{Summary: mark + " summary"}
	return []place.Bot{bot}, nil
}

func (working) Members(context.Context) ([]presence.Member, error) {
	return []presence.Member{{Name: "mira", GRN: "grn:acme/iam/bot/reg-1", Registered: true}}, nil
}

// registeredWith stands every bot in an organization, so that each open
// of its chat is told to it.
type registeredWith struct{}

func (registeredWith) Standing(context.Context, string) (string, botaccess.Standing, error) {
	return "acme", botaccess.Registered, nil
}

func (registeredWith) Showing(context.Context, string) ([]string, error) { return nil, nil }

// told keeps what the organization is told of an open.
type told struct{ entries []string }

func (t *told) Trace(_ context.Context, e botaccess.Entry) error {
	body, err := json.Marshal(e)
	t.entries = append(t.entries, string(body))
	return err
}

// workHub is the hub of the bot mira over a reference daemon.
func workHub(t *testing.T) (message.Service, participant.Service, *reference.Server, *botaccessParts) {
	t.Helper()
	dir, err := os.MkdirTemp("", "work-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	server := &http.Server{Handler: daemon.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), participantdaemon.New(place.New(nil)))
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	_, err = participants.CreateBot(t.Context(), participant.NewBot{Name: "mira", Role: "Lead", Harness: "claude-code"})
	require.NoError(t, err)
	kept := messagesqlite.New(db)
	permissions := permission.NewService(permissionsqlite.New(db), participants, kept, time.Now)
	messages := message.NewService(kept, participants, permissions, messagedaemon.New(place.New(nil)), time.Now)
	parts := &botaccessParts{told: &told{}}
	parts.access = botaccess.NewService(botaccesssqlite.New(db), registeredWith{}, parts.told, time.Now)
	return messages, participants, daemon, parts
}

type botaccessParts struct {
	access botaccess.Service
	told   *told
}

func TestWork_NoWordOfAChatOrItsStepsReachesGaramOrTheLog(t *testing.T) {
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	garam := newFake()
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		headers, _ := json.Marshal(req.Header)
		sent = append(sent, req.Method+" "+req.URL.String()+" "+string(headers)+" "+string(b))
		if req.URL.Path != "/api/v1/me/runner" {
			req.Body = io.NopCloser(bytes.NewReader(b))
			garam.ServeHTTP(w, req)
			return
		}
		w.Header().Set("Content-Type", asJSON)
		_, _ = io.WriteString(w, `{"revision":1,"refused":[],"errands":false}`)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	messages, participants, daemon, parts := workHub(t)
	screen := app.NewAccessedMessageService(messages, app.Opens{Access: parts.access, Participants: participants})
	// report runs presence over the hub as the app does, one pass.
	report := func() {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		service := presence.NewService(working{}, working{}, app.NewPresenceWork(messages, nil),
			app.NewPresenceRunner(account.RegisteredBots{Client: client}, func() {}, func() {}), nil,
			func(context.Context, time.Duration) error { cancel(); return context.Canceled }, time.Now)
		service.Run(ctx, func(err error) { slog.Error("presence", "error", err) })
		require.NoError(t, service.Quit(t.Context()))
	}

	asked, err := screen.CheckTasks(t.Context(), "mira", mark+" asked")
	require.NoError(t, err)
	_, err = messages.Deliver(t.Context())
	require.NoError(t, err)
	require.NoError(t, daemon.StartMessageTask("mira", mark+" task", asked.ID))
	require.NoError(t, messages.NameWork(t.Context(), "mira", asked.ID, mark+" name", nil, nil))
	require.NoError(t, daemon.ReportStep("mira", v1alpha1.StepContent{
		ID: "one", Name: "Bash", Command: mark + " command", Output: mark + " output", State: v1alpha1.StepRunning,
	}))
	_, err = screen.Conversation(t.Context(), "mira")
	require.NoError(t, err)
	steps, err := screen.WorkSteps(t.Context(), asked.ID)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	require.Contains(t, steps[0].Output, mark)
	report()
	require.NoError(t, daemon.FinishMessage("mira", asked.ID, v1alpha1.OutcomeDone, mark+" answer"))
	replies, err := messages.Deliver(t.Context())
	require.NoError(t, err)
	require.Len(t, replies, 1)
	_, err = screen.Conversation(t.Context(), "mira")
	require.NoError(t, err)
	report()

	all := strings.Join(sent, "\n")
	assert.Contains(t, all, `"status":"working"`, "presence went")
	assert.NotContains(t, all, mark)
	assert.NotEmpty(t, parts.told.entries, "the opens were told")
	assert.NotContains(t, strings.Join(parts.told.entries, "\n"), mark)
	assert.NotContains(t, logged.String(), mark)
}

// mailHub is the hub's part of what carries mira's mail with its
// organization, over the hub's messages as the app carries it.
type mailHub struct {
	registeredbot.Hub
	messages     message.Service
	participants participant.Service
	received     string
}

func (h *mailHub) Correspondent(ctx context.Context, org string) (string, error) {
	return "org:" + org, h.participants.EnsureCorrespondent(ctx, "org:"+org, org)
}

func (h *mailHub) Receive(ctx context.Context, bot, from, body, standing string) (message.Message, error) {
	m, err := h.messages.Receive(ctx, bot, from, body, standing)
	h.received = m.ID
	return m, err
}

func (h *mailHub) Replies(ctx context.Context, from string) ([]message.Message, error) {
	mail, err := h.messages.Inbox(ctx, from)
	all := make([]message.Message, len(mail))
	for i, m := range mail {
		all[i] = m.Message
	}
	return all, err
}

// mailPlatform is the organization's part, which keeps the replies sent.
type mailPlatform struct {
	registeredbot.Platform
	waiting []registeredbot.Mail
	replied []string
}

func (p *mailPlatform) Mail(context.Context, string, string) ([]registeredbot.Mail, error) {
	waiting := p.waiting
	p.waiting = nil
	return waiting, nil
}

func (*mailPlatform) Take(context.Context, string, string, string) error { return nil }

func (p *mailPlatform) Reply(_ context.Context, _, _, _, body string) error {
	p.replied = append(p.replied, body)
	return nil
}

// mailRows are the rows of mira's registration and of its mail.
type mailRows struct {
	registeredbot.Repository
	remotes map[string]string
}

func (*mailRows) List(context.Context) ([]registeredbot.Registration, error) {
	return []registeredbot.Registration{{
		ID: "r1", Organization: "acme", Slug: "reg-1", Bot: "mira", State: registeredbot.StateActive,
	}}, nil
}

func (*mailRows) Delivered(context.Context, string, string) (bool, error) { return false, nil }

func (r *mailRows) AddMail(_ context.Context, _, local, remote string, _ bool) error {
	r.remotes[local] = remote
	return nil
}

func (r *mailRows) Remote(_ context.Context, _, local string) (string, bool, error) {
	remote, ok := r.remotes[local]
	return remote, ok, nil
}

func (*mailRows) ReplyTold(context.Context, string, string) (bool, error) { return false, nil }

func TestWork_AReplyToAnOrganizationsMailCarriesItsWordsAlone(t *testing.T) {
	messages, participants, daemon, _ := workHub(t)
	hub := &mailHub{messages: messages, participants: participants}
	platform := &mailPlatform{waiting: []registeredbot.Mail{{ID: "remote-1", Person: "grn:root/iam/user/u2", Body: "How did it go?"}}}
	carrier := registeredbot.NewService(&mailRows{remotes: map[string]string{}}, platform, hub,
		noOrganizations{}, time.Now, registeredbot.PC{})
	_, err := messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: mark + " asked",
	})
	require.NoError(t, err)
	require.NoError(t, carrier.Deliver(t.Context()))
	_, err = messages.Deliver(t.Context())
	require.NoError(t, err)
	conversation, err := messages.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	chat := conversation[0].ID
	require.NoError(t, daemon.StartMessageTask("mira", mark+" task", chat))
	require.NoError(t, daemon.ReportStep("mira", v1alpha1.StepContent{
		ID: "one", Name: "Bash", Command: mark + " command", Output: mark + " output", State: v1alpha1.StepDone,
	}))
	// As the bot's send tool sends it, from the work it has in hand.
	_, err = messages.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: "mira", Recipient: "org:acme", Body: "It went well.",
		RepliedTo: hub.received, Task: chat,
	})
	require.NoError(t, err)
	require.NoError(t, daemon.FinishMessage("mira", chat, v1alpha1.OutcomeDone, mark+" answer"))
	_, err = messages.Deliver(t.Context())
	require.NoError(t, err)
	require.NoError(t, carrier.Deliver(t.Context()))

	assert.Equal(t, []string{"It went well."}, platform.replied)
}
