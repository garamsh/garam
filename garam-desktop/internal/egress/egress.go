// Package egress runs the PC's egress gateway, sluice, on its own as
// the owner's process, and keeps the owner's HTTP secrets and model keys
// in it (bot ADR 0096 decision 5). The app starts `sluice` with its
// control socket, its state and its keys in a folder of the owner's of
// mode 0700, which makes its key the first time; it then sets the
// gateway's whole table on each change, each bot a workspace known by
// its own two sockets (package egresssocket), each value sealed to a
// key the gateway answers, and reads the gateway's records of model
// usage. The control socket is the owner's own, so no certificate is
// held or renewed for it (decision 7). A registered bot's workspace
// also names the Sandbox the token broker knows it by and a broker
// secret for each app connection its organization allows it
// (ADR-0346).
package egress

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/garamsh/sluice/egressapi"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// Caller is the caller every secret of the table names: the gateway runs
// for garam alone, so one caller names them all.
const Caller = "garam"

// SandboxNamespace is the namespace of the Sandbox a registered bot's
// workspace names, which the token broker knows the workspace by: a PC
// has no Kubernetes, so the name is the desktop's own (ADR-0346
// decision 2).
const SandboxNamespace = "garam-desktop"

// App is one app connection a bot may use: one an organization allows a
// registered bot, or a service the desktop exchanges for itself for any
// bot of the PC, a personal one too. The gateway asks the token broker
// for its access token where the bot sends the connection's stand-in to
// one of its hosts (ADR-0346 decision 5).
type App struct {
	// Bot is the local bot, and Registration the uid of its workspace's
	// Sandbox: the id of its active registration on this PC, or the GRN
	// garam holds a personal bot by.
	Bot          string
	Registration string
	Organization string
	Connection   string
	// Hosts are the provider's hosts, in the gateway's hosts grammar.
	Hosts []string
	// OwnersHosts says that this PC's settings name Hosts, and not an
	// organization, so that they may be on the owner's own network, at the
	// addresses the owner confirmed (ADR-0449).
	OwnersHosts bool
}

// AppStandIn is what a bot writes as the whole value of the header an
// app connection's token goes in. None holds another: each ends in }}.
func AppStandIn(connection string) string { return "{{connection:" + connection + "}}" }

// AppSecretName is the gateway's name of the broker secret of an
// organization's connection, one DNS label for every name either holds.
func AppSecretName(organization, connection string) string {
	sum := sha256.Sum256([]byte("app connection\x00" + organization + "\x00" + connection))
	return appSecret + hex.EncodeToString(sum[:20])
}

// appSecret begins every AppSecretName, and no secret.GatewayName.
const appSecret = "c"

var (
	// ErrNotRunning is a step that needs the gateway while it does not
	// run.
	ErrNotRunning = errorx.NewWithCode(errorx.KindUnavailable, "egress.not_running",
		"the egress gateway does not run", nil)
	// ErrSite is a secret's site the gateway does not take: an address
	// rather than a host name, or a name not in lowercase.
	ErrSite = errorx.NewWithCode(errorx.KindInvalidArgument, "egress.site",
		"the egress gateway takes a lowercase host name with an optional port, and no address", nil)
	// ErrRefused is a table the gateway refused; it keeps the one it had.
	ErrRefused = errorx.NewWithCode(errorx.KindInvalidArgument, "egress.refused", "the egress gateway refused the change", nil)
	// ErrUnreachable is a gateway that did not answer, or whose answer
	// could not be read.
	ErrUnreachable = errorx.NewWithCode(errorx.KindUnavailable, "egress.unreachable", "the egress gateway did not answer", nil)
	// ErrOtherRelease is a gateway in garam's Linux of another release than
	// the app's, which is given nothing it did not have.
	ErrOtherRelease = errorx.NewWithCode(errorx.KindUnavailable, "egress.other_release",
		"the egress gateway is of another release than the app", nil)
	// ErrNoKey is a gateway that answers no key to seal a value to.
	ErrNoKey = errorx.NewWithCode(errorx.KindFailedPrecondition, "egress.no_key",
		"the egress gateway holds no key to seal a secret to", nil)
)

// callLimit bounds one call of the gateway's control API, and the calls
// for the bots' CAs together: a gateway that takes a call and never
// answers would hold every later change of a secret back.
const callLimit = 10 * time.Second

// Gateway is the secret.Gateway of the PC's egress gateway in dir,
// which Process runs. It is ready once the gateway answers.
type Gateway struct {
	dir string
	// linux is the way to a gateway in garam's Linux, empty for one that
	// this PC runs itself (linux.go).
	linux  bridge.Folder
	client *egressapi.Client
	// limit is callLimit.
	limit time.Duration
	// mu holds one table set at a time, so the destination lists the
	// daemon reads follow the table the gateway took, and guards what the
	// table was last made of.
	mu sync.Mutex
	// copies are the copies Set was last given, and set whether it was
	// given any yet: the apps alone never set a table that would forget
	// the owner's secrets before the hub gives them.
	copies []secret.Copy
	set    bool
	// took says that the gateway took a table of them. Until it did, it
	// may hold what an app before this one gave.
	took bool
	apps []App
	// sides are the errands' bots and workers Set was last given, by
	// whose they are.
	sides map[string][]string
	// listed says that the lists of model keys made of copies are the
	// hub's: the last Set succeeded, and no UnlistModelKeys came since.
	listed bool
	// confirmed are the addresses the owner confirmed for a host.
	confirmed Confirmed
	// notTaken is told that garam's Linux may still hold what was to be
	// taken back, and is nil where nothing is told (linux.go).
	notTaken func()
}

var _ secret.Gateway = (*Gateway)(nil)

// Confirmed are the addresses inside a network that the owner confirmed
// for host (ADR-0449).
type Confirmed func(ctx context.Context, host string) ([]netip.Addr, error)

// New returns the Gateway of the gateway whose folder is dir. Inside a
// network it reaches a host at the addresses confirmed answers alone.
func New(dir string, confirmed Confirmed) *Gateway {
	return &Gateway{dir: dir, limit: callLimit, client: egressapi.NewClient(egresssocket.Control(dir)), confirmed: confirmed}
}

// Ready implements secret.Gateway: the gateway answers on its control
// socket. A socket nobody listens on is one a gateway that ended left.
func (g *Gateway) Ready(ctx context.Context) (bool, error) {
	if g.linux == "" {
		// Where the path is too long for a socket, a call says no more than
		// that it is invalid.
		if _, err := os.Stat(egresssocket.Control(g.dir)); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	_, err := g.client.Health(ctx)
	if g.notRunning(err) {
		return false, nil
	}
	return err == nil, called(err)
}

// Set implements secret.Gateway: it seals each copy's value to the
// first key the gateway answers, sets the table of every bot given a
// copy, and then writes each such bot's files and removes the others'
// (bot files): its destination list, so the daemon sends a bot's
// requests to the gateway for the sites its table holds alone, its
// model keys, which the daemon hands the bot's engine, and the CA the
// gateway makes for it, which the bot trusts. A side, an errand's bot or
// a worker, has the list of model keys of the bot it is of, and a link to
// that bot's LLM socket for its own, but where that bot's key is a
// cloud's: then it has a copy of the key and no LLM socket.
func (g *Gateway) Set(ctx context.Context, copies []secret.Copy, sides map[string][]string) (secret.LeftOut, error) {
	return g.setAll(ctx, copies, sides, true)
}

// SetUnlisted implements secret.Gateway.
func (g *Gateway) SetUnlisted(ctx context.Context, copies []secret.Copy, sides map[string][]string) (secret.LeftOut, error) {
	return g.setAll(ctx, copies, sides, false)
}

func (g *Gateway) setAll(ctx context.Context, copies []secret.Copy, sides map[string][]string, listed bool) (secret.LeftOut, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	// They are kept before anything can fail, so that no SetApps puts a
	// copy left out of them back, and what they take away is told of.
	g.copies, g.sides, g.set = slices.Clone(copies), sides, true
	if err := g.unlist(ctx); err != nil {
		g.unmet(ctx, g.apps)
		return nil, err
	}
	left, err := g.setTable(ctx, g.apps)
	if err != nil {
		return nil, err
	}
	if !listed {
		return left, nil
	}
	g.listed = true
	return left, g.mark(ctx)
}

// Drop implements secret.Gateway.
func (g *Gateway) Drop(ctx context.Context, id, bot string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.set {
		// What the gateway holds is what an app before gave it.
		return false, g.empty(ctx)
	}
	g.copies = slices.DeleteFunc(slices.Clone(g.copies), func(c secret.Copy) bool { return c.Bot == bot && c.Binding.Secret == id })
	err := g.setAgain(ctx, g.apps)
	if errors.Is(err, ErrNotRunning) {
		// One that starts holds nothing, and no other has the copy.
		return false, nil
	}
	return true, err
}

// Pause implements secret.Gateway. The values are those Set was given.
func (g *Gateway) Pause(ctx context.Context, spent map[string]time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.set {
		return nil
	}
	copies, due := slices.Clone(g.copies), len(spent) > 0
	for i, c := range copies {
		if until := spent[c.Binding.Gateway]; c.LLM != nil && !until.Equal(c.SpentUntil) {
			copies[i].SpentUntil, due = until, true
		}
	}
	if !due {
		return nil
	}
	g.copies = copies
	if err := g.setAgain(ctx, g.apps); !errors.Is(err, ErrNotRunning) {
		return err
	}
	return nil
}

// Leave implements secret.Gateway.
func (g *Gateway) Leave(ctx context.Context, names []string, spent map[string]time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.took {
		return nil
	}
	left := func(grant string) bool {
		name := secretOf(grant)
		// The token of an app connection is the app's to answer each time.
		return slices.Contains(names, name) || strings.HasPrefix(name, appSecret) || pausedUntil(grant, spent[name])
	}
	if !g.lost(grantedFile) && holdsOnly(g.dir, grantedFile, left) {
		return endOthers(g.dir, grantedFile, left)
	}
	return g.empty(ctx)
}

// empty has no gateway hold what an app before this one gave it. No
// bot's file changes, so a request that needs a secret is refused and
// goes nowhere else. Set gives back what the bots have.
func (g *Gateway) empty(ctx context.Context) error {
	err := g.put(ctx, egressapi.Table{Forbidden: []netip.Prefix{}, Workspaces: g.bare()})
	switch {
	case g.notRunning(err):
		// One that starts holds nothing. What a Linux that is off held is
		// not held against the one that starts next.
		err = nil
		if g.linux != "" {
			err = errors.Join(writeHeld(g.dir, grantedFile, []string{}), writeHeld(g.dir, addressesFile, []string{}))
		}
	case err == nil:
		err = errors.Join(writeHeld(g.dir, grantedFile, []string{}), writeHeld(g.dir, addressesFile, []string{}))
	default:
		g.mayStillHold()
	}
	return errors.Join(called(err), endOthers(g.dir, grantedFile, nothing))
}

// bare are the workspaces of the bots that any generation has a CA for,
// with nothing in them. The gateway forgets the CA of a workspace its
// table does not have, and would make another, which no process of the
// bot's that runs by then trusts. A file that is not read costs its bot
// that alone. One whose LLM socket is a link to its bot's names none.
func (g *Gateway) bare() []egressapi.Workspace {
	workspaces := []egressapi.Workspace{}
	seen := map[string]bool{}
	for _, dir := range append([]string{g.dir}, generations(filepath.Dir(g.dir))...) {
		files, _ := filepath.Glob(filepath.Join(egresssocket.Sockets(dir), "*"+caSuffix))
		for _, file := range files {
			id := strings.TrimSuffix(filepath.Base(file), caSuffix)
			if seen[id] || !g.said(filepath.Base(file)) {
				continue
			}
			seen[id] = true
			if dir != g.dir {
				// The generation it is of may be gone by the next time.
				if err := copyFile(file, filepath.Join(egresssocket.Sockets(g.dir), id+caSuffix)); err != nil {
					slog.Warn("a bot's CA is not kept", "error", err)
				}
			}
			workspace := g.workspace(id)
			if g.linked(id) {
				// The gateway refuses a table that has it make a socket where
				// the link is.
				workspace.LLMSocket = ""
			}
			workspaces = append(workspaces, workspace)
		}
	}
	return workspaces
}

// linked says whether the LLM socket of the workspace id is a link that
// linkLLM made. The copy of a Linux's files has the link as a file, and
// no socket.
func (g *Gateway) linked(id string) bool {
	info, err := os.Lstat(filepath.Join(egresssocket.Sockets(g.dir), id+llmSuffix))
	return err == nil && (g.linux != "" || info.Mode()&fs.ModeSymlink != 0)
}

func copyFile(from, to string) error {
	raw, err := os.ReadFile(from) //nolint:gosec // in the gateway's folder
	if err != nil {
		return err
	}
	return os.WriteFile(to, raw, 0o600)
}

// workspace is the workspace id with its sockets and nothing in it.
func (g *Gateway) workspace(id string) egressapi.Workspace {
	at := filepath.Join(egresssocket.Sockets(g.dir), id)
	if g.linux != "" {
		at = path.Join(linuxSockets, id)
	}
	return egressapi.Workspace{ID: id, Socket: at + ".proxy", LLMSocket: at + llmSuffix, Hosts: []string{}}
}

// notRunning says whether err is of a gateway that does not run. One in
// garam's Linux may, whatever the way to it answers, unless that Linux is
// known to be off: what the gateway held is in memory and went with it.
func (g *Gateway) notRunning(err error) bool {
	if g.linux != "" {
		return err != nil && g.linux.Off()
	}
	return notRunning(err)
}

// notRunning says whether err is of a gateway that does not run.
func notRunning(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, fs.ErrNotExist)
}

// setAgain sets the table of the copies Set was last given and apps, and
// marks the lists of model keys as written only where Set did.
func (g *Gateway) setAgain(ctx context.Context, apps []App) error {
	// Set answered which copies are left out.
	if _, err := g.setTable(ctx, apps); err != nil {
		return err
	}
	if !g.listed {
		return nil
	}
	return g.mark(ctx)
}

// UnlistModelKeys implements secret.Gateway.
func (g *Gateway) UnlistModelKeys(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.unlist(ctx)
}

// unlist takes back that the lists of model keys are written, so the
// daemon runs no bot on the owner's login in place of a key it was not
// told of.
func (g *Gateway) unlist(ctx context.Context) error {
	g.listed = false
	return g.unmark(ctx)
}

// mark says that the lists of model keys are written.
func (g *Gateway) mark(ctx context.Context) error {
	return g.give(ctx, egresssocket.ModelsListedFile(g.dir), egresssocket.MarkModelsListed(g.dir))
}

func (g *Gateway) unmark(ctx context.Context) error {
	return g.take(ctx, egresssocket.ModelsListedFile(g.dir))
}

// SetApps gives the gateway every app connection each registered bot is
// allowed, in place of those it kept, beside the copies Set was last
// given. Before Set was given any, it only keeps them for Set.
func (g *Gateway) SetApps(ctx context.Context, apps []App) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	apps = slices.Clone(apps)
	if g.set {
		return g.setAgain(ctx, apps)
	}
	g.apps = apps
	return nil
}

// Again gives the gateway the table it was last given anew, with the
// addresses confirmed now. Where this app gave none yet, what an app
// before it gave goes if it holds an address that is confirmed no more.
func (g *Gateway) Again(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.set {
		kept := g.stillConfirmed(ctx)
		if !g.lost(addressesFile) && holdsOnly(g.dir, addressesFile, kept) {
			return endOthers(g.dir, addressesFile, kept)
		}
		return g.empty(ctx)
	}
	if err := g.setAgain(ctx, g.apps); !errors.Is(err, ErrNotRunning) {
		return err
	}
	return nil
}

// HoldNoModelKeys implements secret.Gateway: it removes every bot's
// list of model keys and marks the lists as written, in a folder it
// makes where the gateway never ran.
func (g *Gateway) HoldNoModelKeys(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := os.MkdirAll(egresssocket.Sockets(g.dir), 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	if err := g.removeFiles(ctx, func(name string) bool { return strings.HasSuffix(name, modelsSuffix) }); err != nil {
		return err
	}
	return g.mark(ctx)
}

// setTable sets the table of g.copies and apps and writes the bots'
// files, and answers the copies the gateway would not take, which the
// table leaves out. It keeps apps unless the gateway refused them: one
// that did not answer may hold them.
func (g *Gateway) setTable(ctx context.Context, apps []App) (secret.LeftOut, error) {
	keys, err := g.keys(ctx)
	if g.notRunning(err) {
		// The bots may still come to a gateway of before.
		others := g.endOthers(ctx, g.wanted(apps))
		if others == nil {
			others = ErrNotRunning
		}
		return nil, errors.Join(called(err), others)
	}
	if err != nil {
		g.unmet(ctx, apps)
		return nil, called(err)
	}
	if len(keys) == 0 {
		g.unmet(ctx, apps)
		return nil, ErrNoKey
	}
	table, files, left := tableOf(g.workspace, keys[0], withSides(g.copies, g.sides), apps, g.addresses(ctx))
	for bot, sides := range g.sides {
		for _, side := range sides {
			// A worker with secrets of its own has a workspace, which binds
			// no model key: it names no LLM socket, so that the gateway
			// makes none where the link is.
			for i := range table.Workspaces {
				if table.Workspaces[i].ID == egresssocket.ID(side) {
					table.Workspaces[i].LLMSocket = ""
				}
			}
			f := files[bot]
			if f == nil || len(f.models) == 0 || f.models[0].Cloud != nil {
				// A side has the cloud of withSides, and no link.
				continue
			}
			// The gateway counts use by the workspace a request came for, so
			// a side's model request comes by its bot's own socket.
			if files[side] == nil {
				files[side] = &botFiles{}
			}
			files[side].models, files[side].of = f.models, bot
		}
	}
	grants, addresses := grantsOf(table), addressesOf(table)
	table, err = g.mayGive(ctx, table, grants, addresses)
	if err != nil {
		return nil, g.withheld(ctx, grants, err)
	}
	if err := errors.Join(g.willHold(grantedFile, grants), g.willHold(addressesFile, addresses)); err != nil {
		g.unmet(ctx, apps)
		return nil, err
	}
	err = called(g.put(ctx, table))
	if !errors.Is(err, ErrRefused) {
		g.apps = apps
	}
	if err != nil {
		if g.holdsRevoked(ctx, among(grants)) {
			g.mayStillHold()
		}
		return nil, err
	}
	g.took = true
	return left, errors.Join(g.writeFiles(ctx, files), writeHeld(g.dir, grantedFile, grants),
		writeHeld(g.dir, addressesFile, addresses), g.endOthers(ctx, among(grants)))
}

// endOthers ends each generation beside g's that grants something kept
// does not hold, or that holds an address confirmed no more.
func (g *Gateway) endOthers(ctx context.Context, kept func(grant string) bool) error {
	return errors.Join(endOthers(g.dir, grantedFile, kept), endOthers(g.dir, addressesFile, g.stillConfirmed(ctx)))
}

// stillConfirmed says of a line of addressesOf whether the owner
// confirms its address now. One that cannot be read is taken to be: the
// table is given again once it can.
func (g *Gateway) stillConfirmed(ctx context.Context) func(line string) bool {
	return func(line string) bool {
		host, address, _ := strings.Cut(line, " ")
		all, err := g.confirmed(ctx, host)
		return err != nil || slices.ContainsFunc(all, func(a netip.Addr) bool { return a.String() == address })
	}
}

// withSides is copies with one of each cloud's key for the sides of a
// bot that runs on it. A key the LLM listener puts in is reached by the
// bot's own socket instead, and a bot has the one or the other.
func withSides(copies []secret.Copy, sides map[string][]string) []secret.Copy {
	all := slices.Clone(copies)
	for _, c := range copies {
		if c.LLM == nil || c.LLM.Direct == nil {
			continue
		}
		for _, side := range sides[c.Bot] {
			c.Bot = side
			all = append(all, c)
		}
	}
	return all
}

// wanted says of a grant whether its secret is one of g.copies or apps
// that is not paused.
func (g *Gateway) wanted(apps []App) func(grant string) bool {
	names := map[string]bool{}
	for _, c := range g.copies {
		names[c.Binding.Gateway] = c.Missing == "" && c.SpentUntil.IsZero()
	}
	for _, a := range apps {
		names[AppSecretName(a.Organization, a.Connection)] = true
	}
	return func(grant string) bool { return names[secretOf(grant)] }
}

func (g *Gateway) keys(ctx context.Context) ([]egressapi.Key, error) {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	return g.client.Keys(ctx)
}

func (g *Gateway) put(ctx context.Context, table egressapi.Table) error {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	if g.linux != "" {
		return g.replace(ctx, table)
	}
	return g.client.SetTable(ctx, table)
}

// botFiles are what the desktop writes beside a bot's sockets for the
// daemon (package egresssocket).
type botFiles struct {
	// hosts are those the daemon sends to the bot's proxy socket. A model
	// key's is none of them, though the gateway's workspace has it: the
	// bot reaches it by its LLM socket, or as one without a gateway.
	hosts  []string
	models []egresssocket.Model
	// of is the bot this side works for, whose LLM socket it has a link
	// to; empty for any other.
	of string
}

// tableOf is the table of copies and apps, each value sealed to key, and
// each bot's files, by bot. empty makes the workspace of an id with
// nothing in it. The gateway takes a table whole or not at all, so a copy
// it would refuse is left out, with why, and a bot's model key left out
// is told to the daemon as one it has no use of. An app that would take
// its workspace past the gateway's bounds on hosts or bindings is left
// out too, so that it never costs the owner's secrets their table.
// addresses are those a host may be at inside a network, never nil.
func tableOf(empty func(id string) egressapi.Workspace, key egressapi.Key, copies []secret.Copy, apps []App, addresses func(host string) []string) (egressapi.Table, map[string]*botFiles, secret.LeftOut) {
	left := secret.LeftOut{}
	table := egressapi.Table{Forbidden: []netip.Prefix{}, Workspaces: []egressapi.Workspace{}}
	byBot := map[string]*egressapi.Workspace{}
	files := map[string]*botFiles{}
	filesOf := func(bot string) *botFiles {
		if files[bot] == nil {
			files[bot] = &botFiles{}
		}
		return files[bot]
	}
	var bots []string
	workspace := func(bot string) *egressapi.Workspace {
		w := byBot[bot]
		if w == nil {
			bots = append(bots, bot)
			made := empty(egresssocket.ID(bot))
			w = &made
			byBot[bot] = w
			filesOf(bot)
		}
		return w
	}
	for _, c := range copies {
		if c.Missing != "" {
			// The daemon is told of it, and the gateway has nothing to put in.
			f := filesOf(c.Bot)
			f.models = append(f.models, egresssocket.Model{Provider: string(c.Binding.Model), Missing: missingWord(c.Missing)})
			continue
		}
		s, err := sealedSecret(key, c, addresses)
		if err == nil {
			err = copyFits(byBot[c.Bot], c, s)
		}
		if err != nil {
			left.Add(c.Binding.Secret, fmt.Errorf("the secret %s: %w", c.Binding.Secret, err))
			if c.LLM != nil {
				f := filesOf(c.Bot)
				f.models = append(f.models, egresssocket.Model{Provider: string(c.LLM.Provider), Missing: egresssocket.MissingRefused})
			}
			continue
		}
		if !slices.ContainsFunc(table.Secrets, func(have egressapi.Secret) bool { return have.SecretRef == s.SecretRef }) {
			table.Secrets = append(table.Secrets, s)
		}
		w := workspace(c.Bot)
		w.Bindings = append(w.Bindings, egressapi.Binding{Placeholder: c.Binding.Placeholder, Secret: s.SecretRef, Paused: pauseOf(c)})
		if c.LLM != nil {
			// A model key is put in at the LLM listener alone, which
			// refuses a host the workspace does not have, but for a
			// cloud the engine asks itself, through the bot's proxy
			// socket.
			w.Hosts = addHosts(w.Hosts, c.Binding.Sites)
			files[c.Bot].models = append(files[c.Bot].models, modelOf(c))
			if c.LLM.Direct != nil {
				files[c.Bot].hosts = addHosts(files[c.Bot].hosts, c.Binding.Sites)
			}
			continue
		}
		w.Hosts = addHosts(w.Hosts, c.Binding.Sites)
		addInternal(w, c.Binding.Sites, addresses)
		files[c.Bot].hosts = addHosts(files[c.Bot].hosts, c.Binding.Sites)
	}
	brokered := map[egressapi.SecretRef]bool{}
	for _, a := range apps {
		if !appFits(byBot[a.Bot], a) {
			continue
		}
		ref := egressapi.SecretRef{Caller: Caller, Name: AppSecretName(a.Organization, a.Connection)}
		if !brokered[ref] {
			brokered[ref] = true
			table.Secrets = append(table.Secrets, egressapi.Secret{
				SecretRef: ref, Hosts: slices.Clone(a.Hosts), Provider: egressapi.ProviderBroker, Connection: a.Connection,
			})
		}
		w := workspace(a.Bot)
		w.Sandbox = &egressapi.Sandbox{Namespace: SandboxNamespace, Name: w.ID, UID: a.Registration}
		w.Bindings = append(w.Bindings, egressapi.Binding{Placeholder: AppStandIn(a.Connection), Secret: ref})
		w.Hosts = addHosts(w.Hosts, a.Hosts)
		if a.OwnersHosts {
			addInternal(w, a.Hosts, addresses)
		}
		files[a.Bot].hosts = addHosts(files[a.Bot].hosts, a.Hosts)
	}
	for _, bot := range bots {
		table.Workspaces = append(table.Workspaces, *byBot[bot])
	}
	return table, files, left
}

// spentReason is what the gateway answers a request with a key whose
// tokens of the day the bot used up. The bot's engine reads it.
const spentReason = "the bot used up the tokens a day that its owner lets it use of this key"

// pauseOf is the pause of c's binding, nil where the bot has tokens left.
func pauseOf(c secret.Copy) *egressapi.Pause {
	if c.LLM == nil || c.SpentUntil.IsZero() {
		return nil
	}
	return &egressapi.Pause{Reason: spentReason, Until: c.SpentUntil}
}

// modelOf is the model key c as the daemon hands it the bot's engine.
func modelOf(c secret.Copy) egresssocket.Model {
	m := egresssocket.Model{Provider: string(c.LLM.Provider), Secret: c.Binding.Gateway, Placeholder: c.Binding.Placeholder, Runs: c.LLM.Runs}
	if d := c.LLM.Direct; d != nil {
		m.Cloud = &egresssocket.Cloud{API: string(d.API), BaseURL: d.BaseURL, Region: d.Region, Project: d.Project}
	}
	return m
}

// missingWord is why in the words the daemon reads.
func missingWord(why secret.Missing) string {
	if why == secret.MissingValue {
		return egresssocket.MissingValue
	}
	return egresssocket.MissingRefused
}

// copyFits answers why the gateway would refuse the table for c, whose
// secret is s, in w, nil for a workspace not made yet: the gateway's own
// check refuses s alone, or w would go past MaxHosts or MaxBindings.
func copyFits(w *egressapi.Workspace, c secret.Copy, s egressapi.Secret) error {
	alone := egressapi.Table{Secrets: []egressapi.Secret{s}, Workspaces: []egressapi.Workspace{}}
	if _, err := alone.Check(); err != nil {
		return errorx.Wrap(ErrRefused, unquoted(err.Error()))
	}
	if w == nil {
		w = &egressapi.Workspace{}
	}
	if len(w.Bindings) >= egressapi.MaxBindings || len(addHosts(slices.Clone(w.Hosts), c.Binding.Sites)) > egressapi.MaxHosts {
		return errorx.Wrap(ErrRefused, "the bot has more secrets or sites than the gateway takes for one")
	}
	return nil
}

// addresses answers the addresses inside a network that the owner
// confirmed for a host, as the gateway reads them. It never answers
// nil, by which the gateway would take every address: a host with none,
// and one whose addresses cannot be read, has an empty list.
func (g *Gateway) addresses(ctx context.Context) func(host string) []string {
	return func(host string) []string {
		all, err := g.confirmed(ctx, host)
		if err != nil {
			slog.Warn("a site's confirmed addresses could not be read", "error", err)
			all = nil
		}
		texts := make([]string, 0, len(all))
		for _, a := range all[:min(len(all), egressapi.MaxAddresses)] {
			texts = append(texts, a.String())
		}
		return texts
	}
}

// addInternal lets w reach each of sites that the owner named exactly
// at its addresses too, each with its port: 443 where the site has
// none, as the gateway reads it. Any other destination is reached at a
// public address alone (ADR-0442 decision 8, ADR-0454).
func addInternal(w *egressapi.Workspace, sites []string, addresses func(host string) []string) {
	for _, site := range sites {
		if strings.HasPrefix(site, "*.") {
			continue
		}
		host, _, named := strings.Cut(site, ":")
		if !named {
			site += ":443"
		}
		w.Internal = addHosts(w.Internal, []string{site})
		if w.InternalAddresses == nil {
			w.InternalAddresses = map[string][]string{}
		}
		w.InternalAddresses[site] = addresses(host)
	}
}

// addHosts adds each of hosts to have that it lacks.
func addHosts(have, hosts []string) []string {
	for _, h := range hosts {
		if !slices.Contains(have, h) {
			have = append(have, h)
		}
	}
	return have
}

// appFits says whether a can be bound in w, nil for a workspace not
// made yet: its hosts are 1 to MaxHosts destinations the gateway takes,
// its connection a name it takes, and w stays within MaxHosts and
// MaxBindings with it.
func appFits(w *egressapi.Workspace, a App) bool {
	if len(a.Hosts) == 0 || len(a.Hosts) > egressapi.MaxHosts || a.Connection == "" || a.Registration == "" ||
		len(a.Connection) > egressapi.MaxConnection || len(AppStandIn(a.Connection)) > egressapi.MaxPlaceholder ||
		strings.ContainsFunc(a.Connection, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return false
	}
	for _, h := range a.Hosts {
		if _, err := egressapi.ParseDestination(h); err != nil {
			return false
		}
	}
	if w == nil {
		return true
	}
	return len(w.Bindings) < egressapi.MaxBindings && len(addHosts(slices.Clone(w.Hosts), a.Hosts)) <= egressapi.MaxHosts
}

// sealedSecret is c as the gateway's secret: an HTTP secret put in as
// it is, a cloud's key, or a model key with its LLM settings, its value
// sealed to key under every field of it that a seal binds. An HTTP
// secret is put in wherever a request of the bot's holds its stand-in
// in a header, as the owner names its sites and no header (sluice ADR
// 0036). A cloud's key is put in below its path, and only as the bearer
// of Authorization, which is how the engine sends it. The owner's limit
// of a day is the app's to hold (ADR-0444), so the gateway is given
// none. The seal binds no address.
func sealedSecret(key egressapi.Key, c secret.Copy, addresses func(host string) []string) (egressapi.Secret, error) {
	s := egressapi.Secret{SecretRef: egressapi.SecretRef{Caller: Caller, Name: c.Binding.Gateway}, Hosts: slices.Clone(c.Binding.Sites)}
	if c.LLM != nil && c.LLM.Direct != nil {
		s.PathPrefix = c.LLM.Direct.PathPrefix
		s.Header = &egressapi.Header{Name: "Authorization", Scheme: "Bearer"}
	} else if c.LLM != nil {
		models := slices.Clone(c.LLM.AllowedModels)
		slices.Sort(models)
		s.Provider = egressapi.ProviderLLM
		s.LLM = &egressapi.LLM{Provider: string(c.LLM.Provider), AllowedModels: models, BasePath: c.LLM.BasePath}
		s.Addresses = []string{}
		for _, site := range c.Binding.Sites {
			host, _, _ := strings.Cut(site, ":")
			s.Addresses = addHosts(s.Addresses, addresses(host))
		}
	} else {
		s.Anywhere = true
	}
	// Before the seal, which refuses one too and in the gateway's
	// words.
	for _, site := range c.Binding.Sites {
		if _, err := egressapi.ParseDestination(site); err != nil {
			return egressapi.Secret{}, ErrSite
		}
	}
	sealedOne, err := s.Seal(key.PublicKey, egressapi.Value(c.Value), "")
	if err != nil {
		return egressapi.Secret{}, errorx.Wrap(ErrRefused, "seal "+c.Binding.Gateway+": "+unquoted(err.Error()))
	}
	return sealedOne, nil
}

// botFileSuffixes end the names of the files egresssocket names for a
// bot beside its sockets.
var botFileSuffixes = []string{".hosts", modelsSuffix, caSuffix}

// modelsSuffix ends the name of a bot's list of model keys, caSuffix
// that of its CA and llmSuffix that of its LLM socket.
const (
	modelsSuffix = ".models"
	caSuffix     = ".ca"
	llmSuffix    = ".llm"
)

// writeFiles writes each bot's files of files, with the CA the gateway
// answers for it, and removes every other bot's files in the gateway's
// folder. Where one was not written it takes the mark of the lists of
// model keys back.
func (g *Gateway) writeFiles(ctx context.Context, files map[string]*botFiles) error {
	if err := g.writeEach(ctx, files); err != nil {
		return errors.Join(err, g.unmark(ctx))
	}
	return nil
}

// writeEach is writeFiles without the mark.
func (g *Gateway) writeEach(ctx context.Context, files map[string]*botFiles) error {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	keep := map[string]bool{}
	var failed []error
	for bot, f := range files {
		for _, path := range []string{egresssocket.HostsFile(g.dir, bot), egresssocket.ModelsFile(g.dir, bot), egresssocket.CAFile(g.dir, bot)} {
			keep[filepath.Base(path)] = true
		}
		if f.of != "" {
			keep[filepath.Base(egresssocket.LLM(g.dir, bot))] = true
			failed = append(failed, g.linkLLM(ctx, bot, f.of))
		}
		failed = append(failed,
			g.give(ctx, egresssocket.HostsFile(g.dir, bot), egresssocket.WriteHosts(g.dir, bot, f.hosts)),
			g.give(ctx, egresssocket.ModelsFile(g.dir, bot), egresssocket.WriteModels(g.dir, bot, f.models)),
			g.writeCA(ctx, bot))
	}
	failed = append(failed, g.removeLinks(ctx, keep), g.removeFiles(ctx, func(name string) bool {
		return !keep[name] && slices.ContainsFunc(botFileSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
	}))
	return errors.Join(failed...)
}

// linkLLM makes bot's LLM socket a link to that of the bot of.
func (g *Gateway) linkLLM(ctx context.Context, bot, of string) error {
	path := egresssocket.LLM(g.dir, bot)
	if g.linux != "" {
		return g.give(ctx, path, os.WriteFile(path, []byte(egresssocket.ID(of)), 0o600))
	}
	target := filepath.Base(egresssocket.LLM(g.dir, of))
	if at, err := os.Readlink(path); err == nil && at == target {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Symlink(target, path)
}

// removeLinks removes each link of linkLLM that keep does not name.
func (g *Gateway) removeLinks(ctx context.Context, keep map[string]bool) error {
	entries, err := os.ReadDir(egresssocket.Sockets(g.dir))
	if err != nil {
		return err
	}
	links := map[string]bool{}
	for _, e := range entries {
		link := e.Type() == fs.ModeSymlink || g.linux != "" && strings.HasSuffix(e.Name(), llmSuffix)
		links[e.Name()] = link && !keep[e.Name()]
	}
	return g.removeFiles(ctx, func(name string) bool { return links[name] })
}

// removeFiles removes each file of the gateway's sockets' folder whose
// name gone picks.
func (g *Gateway) removeFiles(ctx context.Context, gone func(name string) bool) error {
	entries, err := os.ReadDir(egresssocket.Sockets(g.dir))
	if err != nil {
		return err
	}
	var failed []error
	for _, e := range entries {
		if !gone(e.Name()) {
			continue
		}
		failed = append(failed, g.take(ctx, filepath.Join(egresssocket.Sockets(g.dir), e.Name())))
	}
	return errors.Join(failed...)
}

// writeCA writes the CA the gateway answers for bot's workspace beside
// its sockets, and removes the one there where the gateway holds none.
func (g *Gateway) writeCA(ctx context.Context, bot string) error {
	ca, err := g.client.Authority(ctx, egresssocket.ID(bot))
	var answered *egressapi.Error
	if errors.As(err, &answered) && answered.Status == http.StatusNotFound {
		return g.take(ctx, egresssocket.CAFile(g.dir, bot))
	}
	if err != nil {
		return called(err)
	}
	return g.give(ctx, egresssocket.CAFile(g.dir, bot), egresssocket.WriteCA(g.dir, bot, ca))
}

// called reads a control API call's failure: a refusal the gateway
// answered as ErrRefused with what it said, which never quotes a value,
// and any other as ErrUnreachable.
func called(err error) error {
	if err == nil {
		return nil
	}
	var answered *egressapi.Error
	if errors.As(err, &answered) && answered.Status < 500 {
		return errorx.Wrap(ErrRefused, unquoted(answered.Error()))
	}
	// The address of a call and of its socket name the owner's folder, as
	// other failures may.
	var call *url.Error
	if errors.As(err, &call) {
		err = call.Err
	}
	var dial *net.OpError
	if errors.As(err, &dial) {
		err = dial.Err
	}
	return errorx.Wrap(ErrUnreachable, unquoted(err.Error()))
}

// quoted is a value the gateway's check quotes, or the path of a socket.
var quoted = regexp.MustCompile(`"[^"]*"|/[^ ,]*`)

// unquoted is message without the owner's sites and paths in it, as it
// goes to the log.
func unquoted(message string) string { return quoted.ReplaceAllString(message, "…") }

// errorOf names what failed in a step of the gateway's start.
func errorOf(step string, err error) error {
	return fmt.Errorf("%s: %w", step, err)
}
