package daemon

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// chatScreen is a place whose bot ada declares the browser, with a chat of hers, and the screen sockets of
// both served by one hub.
type chatScreen struct {
	t         *testing.T
	s         *accessServer
	place     *onePlace
	svc       *service
	launcher  *screenLauncher
	ada, chat string // their screen sockets
}

func newChatScreen(t *testing.T) *chatScreen {
	t.Helper()
	s, place, _, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	c := &chatScreen{t: t, s: s, place: place, svc: svc.(*service), launcher: &screenLauncher{target: &screenTarget{}}}
	c.svc.opts.SharingProvider = "container"
	_, _, err := svc.PutObject(v1alpha1.KindBot, "chat", []byte(chatOf("chat", "ada", chatAgent, chatTemplate)), Precondition{})
	require.NoError(t, err)
	s.tools.log = slog.New(slog.DiscardHandler)
	s.tools.screens = hubOf(t, c.launcher, time.Hour)
	c.ada, c.chat = c.socket("ada"), c.socket("chat")

	return c
}

// socket serves the screen socket of the bot name and answers its path.
func (c *chatScreen) socket(name string) string {
	c.t.Helper()
	bot, ok, err := c.svc.AccessBot(name)
	require.NoError(c.t, err)
	require.True(c.t, ok)
	set := &socketSet{place: c.place, bot: name, uid: bot.UID, dir: shortDir(c.t)}
	server, err := c.s.tools.listenScreen(set, c.place)
	require.NoError(c.t, err)
	c.t.Cleanup(func() { _ = server.Close() })

	return filepath.Join(set.dir, ScreenEntry)
}

// shortDir is a folder whose path a Unix socket's fits in.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "screen")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// task puts the task id in hand of the bot name, none where id is empty.
func (c *chatScreen) task(name, id string) {
	c.svc.mu.Lock()
	defer c.svc.mu.Unlock()
	a, ok := c.svc.activity[name]
	if !ok {
		a = &activity{ended: map[string]time.Time{}}
		c.svc.activity[name] = a
	}
	a.currentID = id
}

func (c *chatScreen) confirm(name, task string) {
	c.t.Helper()
	c.task(name, task)
	bot, _, err := c.svc.AccessBot(name)
	require.NoError(c.t, err)
	c.s.tools.screens.confirm(c.place, name, bot)
}

func (c *chatScreen) open(socket string) string {
	c.t.Helper()
	text, isErr := screenCall(c.t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	if !isErr {
		return ""
	}

	return text
}

// A chat works the browser of the bot it is a chat of, and one turn holds it until that turn ends, cut short
// or not, or the daemon starts again (SCREEN-13).
func TestScreenSocket_OneTurnOfABotAndItsChatsHoldsTheBrowser_SCREEN13(t *testing.T) {
	c := newChatScreen(t)
	c.confirm("ada", "task-a")
	c.confirm("chat", "task-c")

	require.Empty(t, c.open(c.chat))
	assert.Equal(t, []string{"allowed.test"}, c.launcher.hosts.Load())
	assert.Equal(t, "ada", c.launcher.bot.Load(), "the browser is the bot's")
	assert.Contains(t, c.open(c.ada), "in-use")
	require.Empty(t, c.open(c.chat), "the holder goes on")

	c.task("chat", "")
	require.Empty(t, c.open(c.ada), "a turn that is over lets it go")
	c.confirm("chat", "task-c2")
	assert.Contains(t, c.open(c.chat), "in-use")

	c.s.tools.screens = hubOf(t, c.launcher, time.Hour)
	c.confirm("chat", "task-c2")
	assert.Empty(t, c.open(c.chat), "a daemon that starts again holds nothing")
}

// The owner's confirmation is of the one turn it was made for (bot ADR 0156).
func TestScreenSocket_AConfirmationOfOneChatIsNoOthers(t *testing.T) {
	c := newChatScreen(t)
	c.confirm("ada", "task-a")
	c.task("chat", "task-c")
	assert.Contains(t, c.open(c.chat), "not-confirmed")
	require.Empty(t, c.open(c.ada), "the unconfirmed call took no hold")

	c = newChatScreen(t)
	c.confirm("chat", "task-c")
	c.task("ada", "task-a")
	assert.Contains(t, c.open(c.ada), "not-confirmed")
}

// The profile is not emptied while the bot or a chat of it holds a task (SCREEN-7).
func TestScreenCalls_AChatsTaskKeepsTheProfile_SCREEN7(t *testing.T) {
	c := newChatScreen(t)
	h := &handler{svc: c.svc}
	require.NoError(t, h.screenIdle("ada"), "control")
	c.task("chat", "task-c")
	require.ErrorIs(t, h.screenIdle("ada"), ErrBotBusy)
	c.task("chat", "")
	c.task("ada", "task-a")
	require.ErrorIs(t, h.screenIdle("chat"), ErrBotBusy)
}

// A worker has no screen, whatever its declaration says.
func TestAccessBot_AWorkerHasNoScreen(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	_, _, err := svc.PutObject(v1alpha1.KindBot, "hand", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"hand","annotations":{"`+v1alpha1.SandboxAnnotation+`":"true"}},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}],"worksFor":{"bot":"ada","as":"Worker"}`+screenBot("true")+`}}`), Precondition{})
	require.NoError(t, err)

	worker, ok, err := svc.AccessBot("hand")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Empty(t, worker.ScreenTargets)
}
