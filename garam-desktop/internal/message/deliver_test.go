package message_test

import (
	"context"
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

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantdaemon "github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// hub is the app over the reference daemon, with the bot mira.
type hub struct {
	api    *reference.Server
	socket string
	path   string
	// lost drops the answer of that many gives, which the daemon took.
	lost int
	// inputs is what each task was given, by its identifier.
	inputs sync.Map
	// old makes the daemon one that takes no files.
	old bool
	// carried is the files each task was given, by its identifier.
	carried sync.Map
	message.Service
	participants participant.Service
	permissions  permission.Service
	close        func()
}

// Give gives through the daemon, and answers as one whose answer was
// lost on the way back while lost lasts.
func (h *hub) Give(ctx context.Context, bot, id, content string, files []message.Upload) error {
	err := daemon.New(place.New(nil), nil).Give(ctx, bot, id, content, files)
	h.inputs.Store(id, content)
	h.carried.Store(id, files)
	if h.lost > 0 {
		h.lost--
		return message.ErrUnreachable
	}
	return err
}

func (h *hub) Carries(ctx context.Context) error {
	if h.old {
		return message.ErrFilesUnsupported
	}
	return daemon.New(place.New(nil), nil).Carries(ctx)
}

func (h *hub) Fits(content string) bool {
	return daemon.New(place.New(nil), nil).Fits(content)
}

func (h *hub) Read(ctx context.Context, bot, id string) (message.Result, error) {
	return daemon.New(place.New(nil), nil).Read(ctx, bot, id)
}

func (h *hub) Take(ctx context.Context, bot, id string) error {
	return daemon.New(place.New(nil), nil).Take(ctx, bot, id)
}

// start opens the app over what an earlier start kept.
func (h *hub) start(t *testing.T) {
	t.Helper()
	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	h.close = func() { _ = db.Close() }
	t.Cleanup(h.close)
	participants := participant.NewService(participantsqlite.New(db), participantdaemon.New(place.New(nil)))
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	kept := sqlite.New(db)
	h.participants = participants
	h.permissions = permission.NewService(permissionsqlite.New(db), participants, kept, time.Now)
	h.Service = message.NewService(kept, participants, h.permissions, h, time.Now)
	all, err := participants.List(t.Context())
	require.NoError(t, err)
	if len(all) == 1 {
		_, err = participants.CreateBot(t.Context(), participant.NewBot{Name: "mira", Role: "Lead", Harness: "claude-code"})
		require.NoError(t, err)
	}
}

// listen starts a reference daemon on a socket of its own.
func listen(t *testing.T) (*reference.Server, string) {
	t.Helper()
	// A socket's path is short.
	dir, err := os.MkdirTemp("", "msg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	// Each reading of the clock is a second later than the last and later than the hub's own, so that what
	// the daemon reports orders after what the hub kept before it.
	var ticks atomic.Int64
	base := time.Now()
	api := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Now: func() time.Time {
		return base.Add(time.Duration(ticks.Add(1)) * time.Second)
	}})
	server := &http.Server{Handler: api.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return api, socket
}

func newHub(t *testing.T) *hub {
	t.Helper()
	h := &hub{path: filepath.Join(t.TempDir(), "hub.db")}
	h.api, h.socket = listen(t)
	t.Setenv(v1alpha1.SocketEnv, h.socket)
	h.start(t)
	return h
}

func (h *hub) send(t *testing.T, body string) message.Message {
	t.Helper()
	m, err := h.ask(t, "mira", body)
	require.NoError(t, err)
	return m
}

// ask is the owner's chat.
func (h *hub) ask(t *testing.T, bot, body string) (message.Message, error) {
	t.Helper()
	return h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: bot, Body: body,
	})
}

func (h *hub) deliver(t *testing.T) []message.Message {
	t.Helper()
	replies, err := h.Deliver(t.Context())
	require.NoError(t, err)
	return replies
}

// said is the conversation as sender, text and task state.
func (h *hub) said(t *testing.T) [][3]string {
	t.Helper()
	all, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	said := make([][3]string, 0, len(all))
	for _, e := range all {
		said = append(said, [3]string{e.Sender, e.Body, string(e.Task)})
	}
	return said
}

func (h *hub) waiting(t *testing.T, id string) bool {
	t.Helper()
	result, err := h.Read(t.Context(), "mira", id)
	if errors.Is(err, message.ErrGone) {
		return false
	}
	require.NoError(t, err)
	return !result.Ended
}

func TestDeliver_GivesOneTaskAtATimeInOrder(t *testing.T) {
	h := newHub(t)
	first := h.send(t, "one")
	second := h.send(t, "two")

	h.deliver(t)
	h.deliver(t)

	assert.True(t, h.waiting(t, first.ID))
	assert.False(t, h.waiting(t, second.ID))
	assert.Equal(t, [][3]string{{"owner", "one", "given"}, {"owner", "two", "pending"}}, h.said(t))

	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, "done one"))
	replies := h.deliver(t)
	h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, first.ID, replies[0].RepliedTo)
	assert.True(t, h.waiting(t, second.ID))
	assert.Equal(t, [][3]string{
		{"owner", "one", "done"}, {"owner", "two", "given"}, {"mira", "done one", ""},
	}, h.said(t))
	_, err := h.Read(t.Context(), "mira", first.ID)
	assert.ErrorIs(t, err, message.ErrGone, "the result was taken")
}

func TestDeliver_WaitsWhileTheDaemonIsUnreachable(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "one")
	t.Setenv(v1alpha1.SocketEnv, h.socket+".gone")

	h.deliver(t)

	assert.Equal(t, [][3]string{{"owner", "one", "pending"}}, h.said(t))
	t.Setenv(v1alpha1.SocketEnv, h.socket)
	h.deliver(t)
	assert.True(t, h.waiting(t, m.ID))
}

func TestDeliver_KeepsAResultOfWhileTheAppWasClosedOnce(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "one")
	h.deliver(t)
	h.close()
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, "while you were out"))

	h.start(t)
	first := h.deliver(t)
	h.close()
	h.start(t)
	again := h.deliver(t)

	assert.Len(t, first, 1)
	assert.Empty(t, again)
	assert.Equal(t, [][3]string{{"owner", "one", "done"}, {"mira", "while you were out", ""}}, h.said(t))
}

func TestDeliver_ShowsAFailedTaskAsFailed(t *testing.T) {
	for _, outcome := range []string{v1alpha1.OutcomeFailed, v1alpha1.OutcomeCancelled} {
		t.Run(outcome, func(t *testing.T) {
			h := newHub(t)
			m := h.send(t, "one")
			h.deliver(t)
			require.NoError(t, h.api.FinishMessage("mira", m.ID, outcome, ""))

			assert.Empty(t, h.deliver(t))
			assert.Equal(t, [][3]string{{"owner", "one", "failed"}}, h.said(t))
		})
	}
}

func TestDeliver_TakesAGiveWhoseAnswerWasLostAsGiven(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "one")
	h.lost = 1
	h.deliver(t)
	assert.Equal(t, [][3]string{{"owner", "one", "pending"}}, h.said(t))

	h.deliver(t)

	assert.Equal(t, [][3]string{{"owner", "one", "given"}}, h.said(t))
	assert.True(t, h.waiting(t, m.ID))
}

func TestDeliver_FailsATaskOfABotTheDaemonDoesNotHold(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	// Another daemon, which was never told of mira.
	_, other := listen(t)
	t.Setenv(v1alpha1.SocketEnv, other)

	_, err := h.Deliver(t.Context())

	require.ErrorIs(t, err, message.ErrGone)
	assert.ErrorContains(t, err, "not_found")
	assert.Equal(t, [][3]string{{"owner", "one", "failed"}}, h.said(t))
	h.deliver(t)
}

func TestSend_TakesWhatTheDaemonReadsInOneRequest(t *testing.T) {
	// What the request holds besides the text, and the room kept for the
	// longest sender and the line about unread mail.
	const wrapping = len(`{"content":""}`) + len(`From: `) + participant.IDMax + len(` (a bot)\n\n`) +
		len(`\n\n(Unread mail in your inbox: 2147483647)`)
	longest := strings.Repeat("a", v1alpha1.MaxBody-wrapping)
	// Each is written as six bytes.
	escaped := strings.Repeat("<", (v1alpha1.MaxBody-wrapping)/6+1)
	h := newHub(t)

	_, err := h.ask(t, "mira", longest+"a")
	assert.ErrorIs(t, err, message.ErrBody)
	_, err = h.ask(t, "mira", escaped)
	assert.ErrorIs(t, err, message.ErrBody)
	h.send(t, longest)
	h.deliver(t)

	said := h.said(t)
	require.Len(t, said, 1)
	assert.Equal(t, "given", said[0][2])
}

func TestSend_RefusesWhatIsNoMessage(t *testing.T) {
	h := newHub(t)
	_, err := h.ask(t, "mira", "")
	assert.ErrorIs(t, err, message.ErrBody)
	_, err = h.ask(t, "nobody", "hello")
	assert.ErrorIs(t, err, participant.ErrUnknown)
	_, err = h.Send(t.Context(), message.Draft{Sender: participant.OwnerID, Recipient: "mira", Body: "hello"})
	assert.ErrorIs(t, err, message.ErrKind)
	assert.Empty(t, h.said(t))
}

func TestDeliver_KeepsABotsResultForABotAsMail(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.act(t, start, message.KindChat, "noor", "do it", "")
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("noor", asked.ID, v1alpha1.OutcomeDone, "did it"))

	replies := h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, message.KindMail, replies[0].Kind)
	require.Len(t, h.inbox(t, "mira"), 1)
	assert.Equal(t, "did it", h.inbox(t, "mira")[0].Body)
	assert.Equal(t, asked.Chain, replies[0].Chain)
	assert.Equal(t, asked.Depth+1, replies[0].Depth)
	h.deliver(t)
	assert.False(t, h.content(t, "mira", replies[0].ID), "a result wakes no bot")
	carry, err := h.ask(t, "noor", "carry on")
	require.NoError(t, err)
	answer, err := h.act(t, carry, message.KindChat, "mira", "done", asked.ID)
	require.NoError(t, err)
	assert.Equal(t, message.StateSent, answer.State, "the result is not the one reply")
}

func TestDeliver_ShowsABotsResultForABotInTheirConversation(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.act(t, start, message.KindChat, "noor", "what is it", "")
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("noor", asked.ID, v1alpha1.OutcomeDone, "it is this"))

	replies := h.deliver(t)

	require.Len(t, replies, 1)
	require.Equal(t, message.KindMail, replies[0].Kind)
	all, err := h.Conversation(t.Context(), "mira", "noor")
	require.NoError(t, err)
	got := make([][4]string, 0, len(all))
	for _, e := range all {
		got = append(got, [4]string{e.Sender, e.Body, e.RepliedTo, string(e.Task)})
	}
	assert.Equal(t, [][4]string{
		{"mira", "what is it", "", "done"}, {"noor", "it is this", asked.ID, ""},
	}, got)
	assert.Equal(t, h.between(t, "mira", "noor"), h.between(t, "noor", "mira"))
	assert.Equal(t, [][2]string{{"noor", "it is this"}, {participant.OwnerID, "start"}},
		h.conversations(t, "mira"))
	h.deliver(t)
	assert.False(t, h.content(t, "mira", replies[0].ID), "the result still wakes nobody")
}

func TestDeliver_TellsATaskHowMuchMailIsUnread(t *testing.T) {
	h := newHub(t)
	var mail []message.Message
	for _, body := range []string{"one", "two", "three"} {
		m, err := h.Send(t.Context(), message.Draft{
			Kind: message.KindMail, Sender: participant.OwnerID, Recipient: "mira", Body: body,
		})
		require.NoError(t, err)
		mail = append(mail, m)
	}
	require.NoError(t, h.MarkRead(t.Context(), "mira", mail[1].ID))
	asked := h.send(t, "look")

	h.deliver(t)

	given, ok := h.inputs.Load(asked.ID)
	require.True(t, ok)
	assert.Equal(t, "From: owner (the owner)\n\nlook\n\n(Unread mail in your inbox: 2)", given,
		"read mail is not counted")
}

func TestDeliver_TellsATaskWhoSentItTheOwnerOrABot(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.act(t, start, message.KindChat, "noor", "what is it", "")
	require.NoError(t, err)

	h.deliver(t)

	fromOwner, ok := h.inputs.Load(start.ID)
	require.True(t, ok)
	assert.Equal(t, "From: owner (the owner)\n\nstart", fromOwner)
	fromBot, ok := h.inputs.Load(asked.ID)
	require.True(t, ok)
	assert.Equal(t, "From: mira (a bot)\n\nwhat is it", fromBot)
}
