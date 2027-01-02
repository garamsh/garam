package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/screen"
)

// ScreenEntry is the name of the screen tools' socket in a Bot's tool socket directory (SOCK-1): the
// engine is given it as one of its MCP servers (bot ADR 0106 decision 3). The daemon serves it, and
// a Bot may not declare a tool of its own by this name.
const ScreenEntry = "screen"

// DefaultScreenRound is how often a running screen target is checked against the Bot's declaration:
// the desktop's round, within which an organization's forbid reaches the Bot (garam ADR 0366).
const DefaultScreenRound = 30 * time.Second

// ScreenLauncher starts the browser a Bot's screen target is, with the hosts it reaches and no
// others, and answers it as a target. The daemon holds it as long as the Bot's declaration keeps the
// target on.
type ScreenLauncher interface {
	Launch(ctx context.Context, bot, uid string, hosts []string) (screen.Target, error)
}

// ScreenClearer is a ScreenLauncher that can empty the profile of a Bot's browser (SCREEN-7).
type ScreenClearer interface {
	Clear(ctx context.Context, bot, uid string) error
}

// ScreenResumer is a ScreenLauncher whose browsers run on while the daemon is replaced.
type ScreenResumer interface {
	// Running holds the browsers that ran on since the daemon before.
	Running(ctx context.Context) []RunningScreen
}

// RunningScreen is a browser that runs with nobody driving it, and is the Bot's of that identity.
type RunningScreen struct {
	Bot, UID string
	Hosts    []string
	// Note is what was kept with it (screen.Manager.Adopt).
	Note json.RawMessage
	// Take answers it as a target, and End ends it. One of them is called.
	Take func(ctx context.Context) (screen.Target, error)
	End  func()
}

// ForbidAnnotation is the annotation of a Bot's declaration that lists, comma separated, the
// connectors whose tool calls an organization's decision forbids it (garam ADR 0366): the screen's
// is ScreenConnector. The desktop writes it as it narrows the declaration, and the daemon reads it at
// each call and each round, so a forbid closes the Bot's session within one round.
const ForbidAnnotation = v1alpha1.ForbidAnnotation

// ScreenConnector is the connector name the screen browser's tool calls are decided by.
const ScreenConnector = v1alpha1.ScreenConnector

// taskConfirms holds the owner's confirmations of the screen's use, one per task (garam ADR 0366): a
// task the owner has not confirmed has no screen call answered. It is held in memory alone. A
// browser that runs on over a restart brings its task's back, and a restart asks again otherwise.
type taskConfirms struct {
	mu sync.Mutex
	// tasks are the confirmed tasks, by the Bot's uid and the task's name (taskOf).
	tasks map[[2]string]struct{}
	// next holds the Bots whose next task is confirmed in advance: the person gave it at the PC.
	next map[string]struct{}
}

func newTaskConfirms() *taskConfirms {
	return &taskConfirms{tasks: map[[2]string]struct{}{}, next: map[string]struct{}{}}
}

// confirmed reports whether the Bot's task in hand is confirmed. A task that has none is not, and a
// task that is the first since the Bot was confirmed ahead takes that confirmation.
func (c *taskConfirms) confirmed(uid, task string) bool {
	if c == nil || task == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := [2]string{uid, task}
	if _, ok := c.tasks[key]; ok {
		return true
	}
	if _, ok := c.next[uid]; ok {
		delete(c.next, uid)
		c.tasks[key] = struct{}{}
		return true
	}
	return false
}

// granted reports whether the Bot's task was confirmed, and gives it no confirmation made ahead.
func (c *taskConfirms) granted(uid, task string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.tasks[[2]string{uid, task}]

	return ok
}

// confirm confirms the task now in hand of the Bot, and ahead confirms its next one instead where it
// has none in hand.
func (c *taskConfirms) confirm(uid, task string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if task == "" {
		c.next[uid] = struct{}{}
		return
	}
	c.tasks[[2]string{uid, task}] = struct{}{}
}

// ConfirmScreenTask is the owner's confirmation that the Bot may use the screen for the task it has in
// hand, or for its next where it has none (a task given at the PC). It reports whether the Bot is one
// the daemon serves screen tools of.
func (s *accessServer) ConfirmScreenTask(bot string) (bool, error) {
	if s.tools == nil {
		return false, nil
	}
	return s.tools.confirmTask(bot)
}

// screenSource is the Bot's declaration as the screen tools' source: what it declares on, now, and
// the owner's confirmation of the task it works. Its chats work the same targets, each by its own call
// (screen.CallerOf), and one turn holds them at a time.
type screenSource struct {
	place    Service
	bot, uid string
	holder   *screenHolder
	launcher ScreenLauncher
	confirms *taskConfirms
}

// screenHolder is the turn that holds a Bot's screen. It is held in memory alone, so a daemon that starts
// again finds the screen free.
type screenHolder struct {
	mu   sync.Mutex
	turn screen.Turn
}

// caller is the Bot the call of ctx is from: the screen's own, or a chat of it.
func (s screenSource) caller(ctx context.Context) (AccessBot, string, bool) {
	who, ok := screen.CallerOf(ctx)
	if !ok {
		who = screen.Caller{Bot: s.bot, UID: s.uid}
	}
	bot, ok, err := s.place.AccessBot(who.Bot)
	if err != nil || !ok || bot.UID != who.UID || who.Bot != s.bot && (bot.Shares == nil || bot.Shares.UID != s.uid) {
		return AccessBot{}, "", false
	}

	return bot, who.Bot, true
}

// runs reports whether the task of turn is still in hand of the Bot name.
func (s screenSource) runs(turn screen.Turn) bool {
	bot, ok, err := s.place.AccessBot(turn.Bot)

	return err != nil || ok && bot.UID == turn.UID && taskOf(bot) == turn.Task
}

// Take has the turn of the call hold the screen, unless another Bot's turn holds it (screen.Shared).
func (s screenSource) Take(ctx context.Context, inHand bool) (screen.Turn, func(), bool) {
	bot, name, ok := s.caller(ctx)
	if !ok || taskOf(bot) == "" {
		return screen.Turn{}, nil, false
	}
	turn := screen.Turn{Bot: name, UID: bot.UID, Task: taskOf(bot)}
	s.holder.mu.Lock()
	defer s.holder.mu.Unlock()
	held := s.holder.turn
	// A Bot has one task at a time, so its own earlier turn is over.
	if held != (screen.Turn{}) && held.UID != turn.UID && (inHand || s.runs(held)) {
		return screen.Turn{}, nil, false
	}
	s.holder.turn = turn

	return turn, func() {
		s.holder.mu.Lock()
		defer s.holder.mu.Unlock()
		if held != turn && s.holder.turn == turn {
			s.holder.turn = screen.Turn{}
		}
	}, true
}

// Over reports whether turn has ended (screen.Shared).
func (s screenSource) Over(turn screen.Turn) bool { return !s.runs(turn) }

// held reports whether a turn that runs holds the screen.
func (s screenSource) held() bool {
	s.holder.mu.Lock()
	defer s.holder.mu.Unlock()

	return s.holder.turn != (screen.Turn{}) && s.runs(s.holder.turn)
}

// permitted reports whether the Bot's tool-call decision allows its connector: the declaration's
// forbid list does not name it, and the declaration is still the one the socket was made for.
func (s screenSource) permitted(ctx context.Context, connector string) bool {
	own, ok, err := s.place.AccessBot(s.bot)
	if err != nil || !ok || own.UID != s.uid || slices.Contains(own.Forbidden, connector) {
		return false
	}
	bot, _, ok := s.caller(ctx)

	return ok && !slices.Contains(bot.Forbidden, connector)
}

// Confirmed reports whether the owner confirmed the task the Bot now works for its use of the
// screen (garam ADR 0366): by SCREEN-10, or by the owner having given the task's own message at this
// computer (MSG-19).
func (s screenSource) Confirmed(ctx context.Context) bool {
	bot, _, ok := s.caller(ctx)
	if !ok {
		return false
	}
	// A confirmation made ahead is for this task and is taken, whether or not its message confirms it too.
	ahead := s.confirms.confirmed(bot.UID, taskOf(bot))
	return bot.ScreenConfirmed || ahead
}

// Granted is the task in hand where the owner has confirmed it. It is read as notes are written, so it takes no
// confirmation of a next task: that is for the task's own first call (Confirmed).
func (s screenSource) Granted(context.Context) string {
	bot, ok, err := s.place.AccessBot(s.bot)
	if err != nil || !ok || bot.UID != s.uid || !s.confirms.granted(s.uid, taskOf(bot)) {
		return ""
	}
	return taskOf(bot)
}

// taskOf names the Bot's task in hand for its confirmation: by its message, since a task that runs on is another
// host's under an identifier of its own.
func taskOf(bot AccessBot) string { return cmp.Or(bot.Message, bot.Task) }

// Grant confirms the task as the daemon before had it confirmed.
func (s screenSource) Grant(task string) { s.confirms.confirm(s.uid, task) }

// Idle reports whether the Bot has no task in hand.
func (s screenSource) Idle(context.Context) bool {
	bot, ok, err := s.place.AccessBot(s.bot)
	return err == nil && ok && bot.UID == s.uid && bot.Resting && !s.held()
}

func (s screenSource) current() ([]declaration.ScreenTarget, bool) {
	bot, ok, err := s.place.AccessBot(s.bot)
	if err != nil || !ok || bot.UID != s.uid {
		return nil, false
	}
	return bot.ScreenTargets, true
}

func (s screenSource) Targets(context.Context) []screen.Info {
	targets, _ := s.current()
	out := make([]screen.Info, 0, len(targets))
	for _, t := range targets {
		hosts := make([]string, 0, len(t.Hosts))
		for _, h := range t.Hosts {
			hosts = append(hosts, h.Host)
		}
		out = append(out, screen.Info{Kind: t.Kind, Hosts: hosts})
	}
	return out
}

func (s screenSource) Start(ctx context.Context, info screen.Info) (screen.Target, error) {
	return s.launcher.Launch(ctx, s.bot, s.uid, info.Hosts)
}

// Clear empties the Bot's profile, where the launcher can (SCREEN-7).
func (s screenSource) Clear(ctx context.Context, _ screen.Info) error {
	c, ok := s.launcher.(ScreenClearer)
	if !ok {
		return screen.ErrNoClear
	}
	return c.Clear(ctx, s.bot, s.uid)
}

// ScreenHub holds one screen.Manager for each Bot that has screen targets, which the Bot's tool socket
// and the owner's Screen calls (interface 12's SCREEN-1 to SCREEN-9) share: a take over made by the
// owner is what the Bot's next call finds, and the owner's confirmation of a task is what its next
// call is answered by. It runs each manager's round until it is closed.
type ScreenHub struct {
	launcher ScreenLauncher
	round    time.Duration
	log      *slog.Logger
	confirms *taskConfirms

	mu      sync.Mutex
	entries map[string]*hubEntry
	closed  bool
}

type hubEntry struct {
	uid     string
	manager *screen.Manager
	stop    context.CancelFunc
}

// NewScreenHub makes a hub that starts targets through launcher and checks the running ones against the
// Bots' declarations every round (DefaultScreenRound where zero).
func NewScreenHub(launcher ScreenLauncher, round time.Duration) *ScreenHub {
	if round <= 0 {
		round = DefaultScreenRound
	}
	return &ScreenHub{launcher: launcher, round: round, log: slog.New(slog.DiscardHandler), confirms: newTaskConfirms(), entries: map[string]*hubEntry{}}
}

// manager is the Bot's manager, made at its first use. The declaration is the permission: a Bot that no
// longer declares a target on has none, and the source answers no target for it. The decision of the
// organization is asked at each call and each round: a connector the declaration lists forbidden is
// stopped, and the round closes what runs.
func (h *ScreenHub) manager(place Service, bot, uid string) *screen.Manager {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e, ok := h.entries[bot]; ok {
		if e.uid == uid {
			return e.manager
		}
		e.stop()
		delete(h.entries, bot)
	}
	src := screenSource{place: place, bot: bot, uid: uid, launcher: h.launcher, confirms: h.confirms, holder: &screenHolder{}}
	m := screen.NewManager(src, src.permitted).Log(h.log)
	ctx, stop := context.WithCancel(context.Background())
	if h.closed {
		stop()
	}
	go m.Run(ctx, h.round)
	h.entries[bot] = &hubEntry{uid: uid, manager: m, stop: stop}
	return m
}

// screenHome is the Bot whose manager the Bot name works: its own, or for a chat the Bot's it works for.
func screenHome(name string, bot AccessBot) (string, string) {
	if bot.Shares != nil {
		return bot.Shares.Name, bot.Shares.UID
	}

	return name, bot.UID
}

// drop ends the Bot's manager, and the browsers it runs.
func (h *ScreenHub) drop(bot string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e, ok := h.entries[bot]; ok {
		e.stop()
		delete(h.entries, bot)
	}
}

// Resume has the Bots of place go on with the browsers that ran on since the daemon before. One of a Bot that is
// gone, or that declares no such target on now or one of other hosts, ends. done is called for each.
func (h *ScreenHub) Resume(ctx context.Context, place Service, done func()) {
	resumer, ok := h.launcher.(ScreenResumer)
	if !ok {
		return
	}
	var resuming sync.WaitGroup
	for _, running := range resumer.Running(ctx) {
		resuming.Go(func() {
			defer done()
			if err := h.resume(ctx, place, running); err != nil {
				h.log.Warn("a browser that ran on is ended", "bot", running.Bot, "error", err)
			}
		})
	}
	resuming.Wait()
}

func (h *ScreenHub) resume(ctx context.Context, place Service, running RunningScreen) error {
	bot, ok, err := place.AccessBot(running.Bot)
	declared := slices.ContainsFunc(bot.ScreenTargets, func(t declaration.ScreenTarget) bool {
		return t.Kind == declaration.ScreenBrowser && slices.EqualFunc(t.Hosts, running.Hosts, func(h declaration.EgressPermission, name string) bool { return h.Host == name })
	})
	if err != nil || !ok || bot.UID != running.UID || !declared {
		running.End()
		return errors.Join(err, errors.New("the Bot declares it no more"))
	}
	target, err := running.Take(ctx)
	if err != nil {
		return err
	}
	if err := h.manager(place, running.Bot, running.UID).Adopt(ctx, declaration.ScreenBrowser, target, running.Note); err != nil {
		return errors.Join(err, target.Close())
	}

	return nil
}

// confirm is the owner's confirmation of the screen's use for the Bot's task in hand, or for its next.
func (h *ScreenHub) confirm(place Service, name string, bot AccessBot) {
	h.confirms.confirm(bot.UID, taskOf(bot))
	of, uid := screenHome(name, bot)
	h.manager(place, of, uid).Note(context.Background())
}

// Close ends every manager. A browser that runs in a runner of its own runs on for the next daemon.
func (h *ScreenHub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for bot, e := range h.entries {
		e.manager.Leave()
		e.stop()
		delete(h.entries, bot)
	}
}

// listenScreen serves the Bot's screen tools at the screen socket of its directory, which any account of
// the workspace may reach (SOCK-1): the socket is the Bot's own, as its directory is. A target is
// started at its first call, and a round closes the one the declaration no longer keeps on.
func (t *toolSockets) listenScreen(set *socketSet, place Service) (*toolServer, error) {
	// The manager is found at each call: a chat's is its Bot's, which may end while the chat's socket stays.
	screens := func(w http.ResponseWriter, r *http.Request) {
		bot, ok, err := place.AccessBot(set.bot)
		if err != nil || !ok || bot.UID != set.uid {
			http.Error(w, "the place does not hold the bot", http.StatusNotFound)
			return
		}
		of, uid := screenHome(set.bot, bot)
		t.screens.manager(place, of, uid).HandlerFor(screen.Caller{Bot: set.bot, UID: set.uid}).ServeHTTP(w, r)
	}
	// An admitted call waits for its task as the controller-mode tools' do (controllerSink.AwaitTask).
	knowing := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := place.AwaitTask(r.Context(), set.bot); err != nil {
			w.Header().Set("Retry-After", "1")
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		}
		screens(w, r)
	})

	return listenOn(filepath.Join(set.dir, ScreenEntry), knowing, screenMode(t.screenPeers), screenAllowed(t.screenPeers))
}

// screenMode is the mode of the screen socket: the daemon's account alone reaches it where no other
// account is named, and the named ones' reach it by a mode that lets them connect, where the peer's uid
// is what admits them.
func screenMode(peers []int) os.FileMode {
	if len(peers) == 0 {
		return 0o600
	}
	return 0o666
}

// screenAllowed is the accounts the screen socket admits: the daemon's own and the named ones.
func screenAllowed(peers []int) []int { return append([]int{os.Geteuid()}, peers...) }

// listenOn serves handler at a Unix socket at socket, with mode. Where allowed is not nil, a
// connection of an account it does not list is refused (T-4).
func listenOn(socket string, handler http.Handler, mode os.FileMode, allowed []int) (*toolServer, error) {
	// It is made beside the socket an earlier daemon left and takes its place at once: a tool whose socket is
	// missing is one the Bot has no more (harnessproxy.StartSocket).
	made := filepath.Join(filepath.Dir(socket), newSocket)
	if len(socket) > maxSocketPath || len(made) > maxSocketPath {
		return nil, fmt.Errorf("the tool socket %s is longer than a Unix socket's path holds", socket)
	}
	if err := os.Remove(made); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the earlier tool socket: %w", err)
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: made, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen at the tool socket: %w", err)
	}
	listener.SetUnlinkOnClose(false)
	if err := errors.Join(os.Chmod(made, mode), os.Rename(made, socket)); err != nil {
		return nil, errors.Join(fmt.Errorf("put the tool socket in place: %w", err), listener.Close(), os.Remove(made))
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	if allowed != nil {
		inner := handler
		server.ConnContext = v1alpha1.ConnContext
		server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !v1alpha1.Admitted(r.Context(), allowed) {
				http.Error(w, "this account may not reach the tool socket", http.StatusForbidden)
				return
			}
			inner.ServeHTTP(w, r)
		})
	}
	// Close and Shutdown close only a listener Serve has taken, so the server is answered once it accepts.
	taken := make(chan struct{})
	announced := &announcedListener{Listener: listener, announce: sync.OnceFunc(func() { close(taken) })}
	go func() { _ = server.Serve(announced) }()
	<-taken

	return &toolServer{Server: server, socket: socket}, nil
}

// announcedListener announces its first Accept, which Serve calls after
// taking the listener, or its Close where Serve ends before that.
type announcedListener struct {
	net.Listener
	announce func()
}

func (l *announcedListener) Accept() (net.Conn, error) {
	l.announce()
	return l.Listener.Accept()
}

func (l *announcedListener) Close() error {
	defer l.announce()
	return l.Listener.Close()
}
