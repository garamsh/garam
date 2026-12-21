package daemon

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/screen"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// ToolSocketDir is the directory in a workspace a Bot's controller-mode tools are reached at, one Unix
// socket per entry, named by it (interface 8's CTRL-2, ADR 0063).
const ToolSocketDir = "/run/garam-tools"

// maxSocketPath bounds a Unix socket's path, as sockaddr_un's 108 bytes hold it with its NUL.
const maxSocketPath = 107

// toolSockets serves each Bot's controller-mode entries, each at a Unix socket of a host directory of
// the Bot's workspace that the provider binds into it at ToolSocketDir (interface 3's SOCK-1). A
// call reaches the owner's client through the place's Controller, which verifies its tool token.
type toolSockets struct {
	root string
	log  *slog.Logger
	// screens starts the targets of a Bot's screen tools, and is nil where the daemon serves none.
	screens ScreenLauncher
	// round is how often a running target is checked against the Bot's declaration.
	round time.Duration
	// screenPeers are the accounts besides the daemon's that may use the screen socket.
	screenPeers []int
	// confirms holds the owner's per-task confirmations of the screen's use.
	confirms *taskConfirms

	mu sync.Mutex
	// controllers is each place's tool surface, by its namespace, made with a key of its own at the
	// place's first use, so a restart voids the tokens of the one before (interface 7's TOK-1).
	controllers map[string]*toolproxy.Controller
	// sets is each workspace's sockets, by its name.
	sets map[workspace.Name]*socketSet
}

// socketSet is the sockets of one workspace: its Bot's, and one server per controller-mode entry.
type socketSet struct {
	place    Service
	bot, uid string
	dir      string
	servers  map[string]*http.Server
	// manager runs the Bot's screen targets while its socket is served, and stop ends it.
	manager *screen.Manager
	stop    context.CancelFunc
}

func newToolSockets(root string, log *slog.Logger) *toolSockets {
	return &toolSockets{root: root, log: log, confirms: newTaskConfirms(), controllers: map[string]*toolproxy.Controller{}, sets: map[workspace.Name]*socketSet{}}
}

// dirOf is the host directory of the workspace's sockets.
func (t *toolSockets) dirOf(name workspace.Name) string {
	sum := sha256.Sum256([]byte(name))
	return filepath.Join(t.root, hex.EncodeToString(sum[:])[:12])
}

// prepare makes the workspace's socket directory, which its spec names, before the workspace is made
// or started: a bind of a directory that is missing fails. Its directories are made traversable and
// readable by any account, as SOCK-1 asks of the caller, so the workspace's own user reaches the
// sockets whatever its uid.
func (t *toolSockets) prepare(name workspace.Name) (workspace.SocketDir, error) {
	dir := t.dirOf(name)
	for _, d := range []struct {
		path string
		mode os.FileMode
	}{{t.root, 0o711}, {dir, 0o755}} {
		if err := os.MkdirAll(d.path, d.mode); err != nil {
			return workspace.SocketDir{}, fmt.Errorf("make the tool socket directory: %w", err)
		}
		// The daemon's umask may take bits off; the mode is set as SOCK-1 asks.
		if err := os.Chmod(d.path, d.mode); err != nil {
			return workspace.SocketDir{}, fmt.Errorf("set the tool socket directory's mode: %w", err)
		}
	}
	return workspace.SocketDir{Host: dir, Path: ToolSocketDir}, nil
}

// served reports whether ws binds its socket directory: a workspace made by a provider that binds
// none, or held from before the daemon served tool sockets until an acquire makes it again (ADR 0063
// decision 3), holds its controller-mode tools unavailable (WS-1).
func (t *toolSockets) served(ws workspace.Workspace) bool {
	return slices.Contains(ws.Spec.SocketDirs, workspace.SocketDir{Host: t.dirOf(ws.Name), Path: ToolSocketDir})
}

// controller is the place's tool surface of the controller mode, made at its first use.
func (t *toolSockets) controller(place Service) (*toolproxy.Controller, error) {
	namespace := place.Place().Namespace
	t.mu.Lock()
	defer t.mu.Unlock()
	if g, ok := t.controllers[namespace]; ok {
		return g, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	g, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: NewControllerSink(place), SigningKey: key, Log: t.log})
	if err != nil {
		return nil, err
	}
	t.controllers[namespace] = g
	return g, nil
}

// serve listens at a socket of each of entries in ws's directory, where none listens yet, and closes
// the socket of an entry no longer among them. It answers each entry as WS-1 names it.
func (t *toolSockets) serve(c caller, ws workspace.Name, entries []string) ([]access.Tool, error) {
	g, err := t.controller(c.place)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	set, ok := t.sets[ws]
	if !ok || set.uid != c.bot.UID {
		if ok {
			set.close(nil)
		}
		set = &socketSet{place: c.place, bot: c.name, uid: c.bot.UID, dir: t.dirOf(ws), servers: map[string]*http.Server{}}
		t.sets[ws] = set
	}
	screens := t.screens != nil && len(c.bot.ScreenTargets) > 0
	if screens && slices.Contains(entries, ScreenEntry) {
		return nil, fmt.Errorf("the tool name %s is the daemon's screen tools, and a Bot that declares screen targets cannot name a tool of its own so", ScreenEntry)
	}
	set.close(keeping(entries, screens))
	tools := make([]access.Tool, 0, len(entries)+1)
	for _, entry := range entries {
		if _, ok := set.servers[entry]; !ok {
			server, err := t.listen(g, set.dir, entry)
			if err != nil {
				return nil, err
			}
			set.servers[entry] = server
		}
		tools = append(tools, access.Tool{Name: entry, Socket: path.Join(ToolSocketDir, entry)})
	}
	if screens {
		if _, ok := set.servers[ScreenEntry]; !ok {
			server, err := t.listenScreen(set, c.place)
			if err != nil {
				return nil, err
			}
			set.servers[ScreenEntry] = server
		}
		tools = append(tools, access.Tool{Name: ScreenEntry, Socket: path.Join(ToolSocketDir, ScreenEntry)})
	}
	slices.SortFunc(tools, func(a, b access.Tool) int { return strings.Compare(a.Name, b.Name) })
	return tools, nil
}

// listen serves entry's surface at its socket in dir, which any account of the workspace may
// connect to (SOCK-1): the tool token, not the socket, is what admits a call (CTRL-2).
func (t *toolSockets) listen(g *toolproxy.Controller, dir, entry string) (*http.Server, error) {
	return listenOn(filepath.Join(dir, entry), g.Socket(entry), 0o666, nil)
}

// issue is a tool token of the caller's controller-mode entry, issued by the place's own issuer (interface
// 8's CTRL-1).
func (t *toolSockets) issue(ctx context.Context, c caller, entry string) (access.Token, error) {
	g, err := t.controller(c.place)
	if err != nil {
		return access.Token{}, err
	}
	token, life, err := g.Issue(ctx, toolproxy.Bot{Namespace: c.place.Place().Namespace, Name: c.name, UID: c.bot.UID}, entry)
	if err != nil {
		return access.Token{}, err
	}
	return access.Token{Token: token, ExpiresIn: int64(life / time.Second)}, nil
}

// prune closes the sockets of each workspace whose Bot is gone or made again, and removes their
// directory, and those of each entry its Bot no longer declares in the controller mode.
func (t *toolSockets) prune() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for name, set := range t.sets {
		bot, ok, err := set.place.AccessBot(set.bot)
		switch {
		case err != nil:
			continue
		case !ok || bot.UID != set.uid:
			set.close(nil)
			if err := os.RemoveAll(set.dir); err != nil {
				t.log.Warn("remove a gone Bot's tool sockets", "bot", set.bot, "error", err)
			}
			delete(t.sets, name)
		default:
			set.close(keeping(bot.ControllerTools, t.screens != nil && len(bot.ScreenTargets) > 0))
		}
	}
}

// closeAll closes every socket, and leaves the directories: a workspace binds its directory as it
// is, so one made again would not be the one its workspace holds.
func (t *toolSockets) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, set := range t.sets {
		set.close(nil)
	}
}

// close closes the socket of each entry not among keep. Closing a Unix listener removes its socket.
func (s *socketSet) close(keep []string) {
	for entry, server := range s.servers {
		if !slices.Contains(keep, entry) {
			_ = server.Close()
			delete(s.servers, entry)
			if entry == ScreenEntry && s.stop != nil {
				s.stop()
				s.stop, s.manager = nil, nil
			}
		}
	}
}

// keeping is entries, and the screen socket where the Bot has one.
func keeping(entries []string, screens bool) []string {
	if !screens {
		return entries
	}
	return append(slices.Clone(entries), ScreenEntry)
}

// confirmTask confirms the screen's use for the task in hand of the Bot named, or its next one.
func (t *toolSockets) confirmTask(bot string) (bool, error) {
	t.mu.Lock()
	var place Service
	for _, set := range t.sets {
		if set.bot == bot {
			place = set.place
		}
	}
	t.mu.Unlock()
	if place == nil {
		return false, nil
	}
	b, ok, err := place.AccessBot(bot)
	if err != nil || !ok {
		return false, err
	}
	t.confirms.confirm(b.UID, b.Task)
	return true, nil
}
