package daemon

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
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
	// screens holds the managers of the Bots' screen tools, and is nil where the daemon serves none.
	screens *ScreenHub
	// screenPeers are the accounts besides the daemon's that may use the screen socket.
	screenPeers []int

	mu sync.Mutex
	// controllers is each place's tool surface, by its namespace, made with a key of its own at the
	// place's first use, so a restart voids the tokens of the one before (interface 7's TOK-1).
	controllers map[string]*toolproxy.Controller
	// sets is each workspace's sockets, by its name.
	sets map[workspace.Name]*socketSet
	// ended is set once the sockets take no new call, for the daemon's stop.
	ended bool
}

// socketSet is the sockets of one workspace: its Bot's, and one server per controller-mode entry.
type socketSet struct {
	place    Service
	bot, uid string
	dir      string
	servers  map[string]*toolServer
}

// toolServer serves one entry at its socket. Where the server ends and the socket stays, a call waits in the
// Bot's workspace for a daemon that listens there again; without the socket the Bot has the tool no more.
type toolServer struct {
	*http.Server
	socket string
}

// remove ends the server and the entry with it.
func (s *toolServer) remove() error { return errors.Join(s.Close(), os.Remove(s.socket)) }

// newSocket is the name a socket is made at before it takes its entry's, which no entry has.
const newSocket = ".new"

func newToolSockets(root string, log *slog.Logger) *toolSockets {
	return &toolSockets{root: root, log: log, controllers: map[string]*toolproxy.Controller{}, sets: map[workspace.Name]*socketSet{}}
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
			_ = set.close(nil)
		}
		set = &socketSet{place: c.place, bot: c.name, uid: c.bot.UID, dir: t.dirOf(ws), servers: map[string]*toolServer{}}
		t.sets[ws] = set
	}
	screens := t.screens != nil && len(c.bot.ScreenTargets) > 0
	if screens && slices.Contains(entries, ScreenEntry) {
		return nil, fmt.Errorf("the tool name %s is the daemon's screen tools, and a Bot that declares screen targets cannot name a tool of its own so", ScreenEntry)
	}
	if err := set.close(keeping(entries, screens)); err != nil {
		return nil, err
	}
	tools := make([]access.Tool, 0, len(entries)+1)
	for _, entry := range entries {
		if err := t.add(set, entry, func() (*toolServer, error) { return t.listen(g, set, entry) }); err != nil {
			return nil, err
		}
		// What the owner's client serves is reached by a run's way (WAY-1). The screen's socket admits
		// no token, so it is not.
		tools = append(tools, access.Tool{Name: entry, Socket: path.Join(ToolSocketDir, entry), Way: true})
	}
	if screens {
		if err := t.add(set, ScreenEntry, func() (*toolServer, error) { return t.listenScreen(set, c.place) }); err != nil {
			return nil, err
		}
		tools = append(tools, access.Tool{Name: ScreenEntry, Socket: path.Join(ToolSocketDir, ScreenEntry)})
	}
	slices.SortFunc(tools, func(a, b access.Tool) int { return strings.Compare(a.Name, b.Name) })
	return tools, nil
}

// add has set serve entry by listen where it does not yet. Once the sockets take no new call, only the entry's
// socket is left there, at which a call waits for the next daemon. t.mu is held.
func (t *toolSockets) add(set *socketSet, entry string, listen func() (*toolServer, error)) error {
	if _, ok := set.servers[entry]; ok {
		return nil
	}
	server, err := listen()
	if err != nil {
		return err
	}
	if t.ended {
		_ = server.Close()
	}
	set.servers[entry] = server

	return nil
}

// listen serves entry's surface at its socket in the directory of set, which any account of the workspace may
// connect to (SOCK-1): the tool token, not the socket, is what admits a call (CTRL-2).
func (t *toolSockets) listen(g *toolproxy.Controller, set *socketSet, entry string) (*toolServer, error) {
	return listenOn(filepath.Join(set.dir, entry), g.Socket(entry), 0o666, nil)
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

// issueOf is issue of a token of the caller's way, which it opens for run where it is not open
// (interface 7's WAY-1).
func (t *toolSockets) issueOf(ctx context.Context, c caller, entry, way, run string) (access.Token, error) {
	g, err := t.controller(c.place)
	if err != nil {
		return access.Token{}, err
	}
	bot := toolproxy.Bot{Namespace: c.place.Place().Namespace, Name: c.name, UID: c.bot.UID}
	token, life, err := g.IssueOf(ctx, bot, entry, way, run)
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
			_ = set.close(nil)
			if t.screens != nil {
				t.screens.drop(set.bot)
			}
			if err := os.RemoveAll(set.dir); err != nil {
				t.log.Warn("remove a gone Bot's tool sockets", "bot", set.bot, "error", err)
			}
			delete(t.sets, name)
		default:
			if err := set.close(keeping(bot.ControllerTools, t.screens != nil && len(bot.ScreenTargets) > 0)); err != nil {
				t.log.Warn("remove the socket of a tool the Bot declares no more", "bot", set.bot, "error", err)
			}
		}
	}
}

// finish takes no new call at any socket, and returns once the calls in hand have ended or ctx has.
func (t *toolSockets) finish(ctx context.Context) {
	t.mu.Lock()
	t.ended = true
	var servers []*toolServer
	for _, set := range t.sets {
		servers = slices.AppendSeq(servers, maps.Values(set.servers))
	}
	t.mu.Unlock()
	var ending sync.WaitGroup
	for _, server := range servers {
		ending.Go(func() { _ = server.Shutdown(ctx) })
	}
	ending.Wait()
}

// closeAll ends every server, and leaves the sockets and their directories: a workspace binds its directory
// as it is, so one made again would not be the one its workspace holds.
func (t *toolSockets) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, set := range t.sets {
		for entry, server := range set.servers {
			_ = server.Close()
			delete(set.servers, entry)
		}
	}
}

// close ends each entry not among keep, those an earlier daemon served among them.
func (s *socketSet) close(keep []string) error {
	var failed []error
	for entry, server := range s.servers {
		if !slices.Contains(keep, entry) {
			failed = append(failed, server.remove())
			delete(s.servers, entry)
		}
	}
	left, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	for _, file := range left {
		if !slices.Contains(keep, file.Name()) {
			failed = append(failed, os.Remove(filepath.Join(s.dir, file.Name())))
		}
	}

	return errors.Join(append(failed, err)...)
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
	if t.screens == nil {
		return false, nil
	}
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
	t.screens.confirm(place, bot, b)
	return true, nil
}
