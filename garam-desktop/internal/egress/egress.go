// Package egress runs the PC's egress gateway, sluice, on its own as
// the owner's process, and keeps the owner's HTTP secrets and model keys
// in it (bot ADR 0096 decision 5). The app starts `sluice` with its
// control socket, its state and its keys in a folder of the owner's of
// mode 0700, which makes its key the first time; it then sets the
// gateway's whole table on each change, each bot a workspace known by
// its own two sockets (package egresssocket), each value sealed to a
// key the gateway answers, and reads the gateway's records of model
// usage. The control socket is the owner's own, so no certificate is
// held or renewed for it (decision 7).
package egress

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// Caller is the caller every secret of the table names: the gateway runs
// for garam alone, so one caller names them all.
const Caller = "garam"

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
	// ErrNoKey is a gateway that answers no key to seal a value to.
	ErrNoKey = errorx.NewWithCode(errorx.KindFailedPrecondition, "egress.no_key",
		"the egress gateway holds no key to seal a secret to", nil)
)

// forbidden are the prefixes no destination of a bot's may resolve
// into: the private, shared and link-local networks a PC's LAN is on.
// The gateway refuses loopback and the PC's own addresses whatever the
// table says.
var forbidden = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
}

// Gateway is the secret.Gateway of the PC's egress gateway in dir,
// which Process runs. It is ready once the gateway answers.
type Gateway struct {
	dir    string
	client *egressapi.Client
	// mu holds one table set at a time, so the destination lists the
	// daemon reads follow the table the gateway took.
	mu sync.Mutex
}

var _ secret.Gateway = (*Gateway)(nil)

// New returns the Gateway of the gateway whose folder is dir.
func New(dir string) *Gateway {
	return &Gateway{dir: dir, client: egressapi.NewClient(egresssocket.Control(dir))}
}

// Ready implements secret.Gateway: the gateway answers on its control
// socket.
func (g *Gateway) Ready(ctx context.Context) (bool, error) {
	if _, err := os.Stat(egresssocket.Control(g.dir)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if _, err := g.client.Health(ctx); err != nil {
		return false, nil
	}
	return true, nil
}

// Set implements secret.Gateway: it seals each copy's value to the
// first key the gateway answers, sets the table of every bot given a
// copy, and then writes each such bot's files and removes the others'
// (bot files): its destination list, so the daemon sends a bot's
// requests to the gateway for the sites its table holds alone, its
// model keys, which the daemon hands the bot's engine, and the CA the
// gateway makes for it, which the bot trusts.
func (g *Gateway) Set(ctx context.Context, copies []secret.Copy) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	keys, err := g.client.Keys(ctx)
	if err != nil {
		return called(err)
	}
	if len(keys) == 0 {
		return ErrNoKey
	}
	table, files, err := tableOf(g.dir, keys[0], copies)
	if err != nil {
		return err
	}
	if err := g.client.SetTable(ctx, table); err != nil {
		return called(err)
	}
	return g.writeFiles(ctx, files)
}

// botFiles are what the desktop writes beside a bot's sockets for the
// daemon (package egresssocket).
type botFiles struct {
	hosts  []string
	models []egresssocket.Model
}

// tableOf is the table of copies of the gateway in dir, each value
// sealed to key, and each bot's files, by bot.
func tableOf(dir string, key egressapi.Key, copies []secret.Copy) (egressapi.Table, map[string]*botFiles, error) {
	table := egressapi.Table{Forbidden: slices.Clone(forbidden), Workspaces: []egressapi.Workspace{}}
	byBot := map[string]*egressapi.Workspace{}
	files := map[string]*botFiles{}
	var bots []string
	for _, c := range copies {
		for _, site := range c.Binding.Sites {
			if _, err := egressapi.ParseDestination(site); err != nil {
				return egressapi.Table{}, nil, errorx.Wrap(ErrSite, site)
			}
		}
		s, err := sealedSecret(key, c)
		if err != nil {
			return egressapi.Table{}, nil, err
		}
		table.Secrets = append(table.Secrets, s)
		w := byBot[c.Bot]
		if w == nil {
			bots = append(bots, c.Bot)
			w = &egressapi.Workspace{ID: egresssocket.ID(c.Bot), Socket: egresssocket.Proxy(dir, c.Bot),
				LLMSocket: egresssocket.LLM(dir, c.Bot), Hosts: []string{}}
			byBot[c.Bot] = w
			files[c.Bot] = &botFiles{}
		}
		w.Bindings = append(w.Bindings, egressapi.Binding{Placeholder: c.Binding.Placeholder, Secret: s.SecretRef})
		if c.LLM != nil {
			// A model key is put in at the LLM listener alone, and its host
			// is not intercepted: the bot reaches it through its LLM socket.
			files[c.Bot].models = append(files[c.Bot].models, egresssocket.Model{
				Provider: string(c.LLM.Provider), Secret: c.Binding.Gateway, Placeholder: c.Binding.Placeholder,
			})
			continue
		}
		for _, site := range c.Binding.Sites {
			if !slices.Contains(w.Hosts, site) {
				w.Hosts = append(w.Hosts, site)
			}
		}
	}
	for _, bot := range bots {
		w := byBot[bot]
		table.Workspaces = append(table.Workspaces, *w)
		files[bot].hosts = slices.Clone(w.Hosts)
	}
	return table, files, nil
}

// sealedSecret is c as the gateway's secret: an HTTP secret put in as
// it is, or a model key with its LLM settings, its value sealed to key
// under every other field of it.
func sealedSecret(key egressapi.Key, c secret.Copy) (egressapi.Secret, error) {
	s := egressapi.Secret{SecretRef: egressapi.SecretRef{Caller: Caller, Name: c.Binding.Gateway}, Hosts: slices.Clone(c.Binding.Sites), KeyID: key.ID}
	if c.LLM != nil {
		models := slices.Clone(c.LLM.AllowedModels)
		slices.Sort(models)
		s.Provider = egressapi.ProviderLLM
		s.LLM = &egressapi.LLM{Provider: string(c.LLM.Provider), AllowedModels: models, Limits: egressapi.LLMLimits{
			RequestsPerMinute: int64(c.LLM.Limits.RequestsPerMinute), TokensPerDay: int64(c.LLM.Limits.TokensPerDay),
		}}
	}
	info, err := s.Fields().Info(sealed.ValueLabel)
	if err != nil {
		return egressapi.Secret{}, errorx.Wrap(ErrRefused, err.Error())
	}
	s.Sealed, err = sealed.Seal(key.PublicKey, info, []byte(c.Value))
	if err != nil {
		return egressapi.Secret{}, errorx.Wrap(ErrRefused, "seal "+c.Binding.Gateway+": "+err.Error())
	}
	return s, nil
}

// botFileSuffixes end the names of the files egresssocket names for a
// bot beside its sockets.
var botFileSuffixes = []string{".hosts", ".models", ".ca"}

// writeFiles writes each bot's files of files, with the CA the gateway
// answers for it, and removes every other bot's files in the gateway's
// folder.
func (g *Gateway) writeFiles(ctx context.Context, files map[string]*botFiles) error {
	keep := map[string]bool{}
	var failed []error
	for bot, f := range files {
		for _, path := range []string{egresssocket.HostsFile(g.dir, bot), egresssocket.ModelsFile(g.dir, bot), egresssocket.CAFile(g.dir, bot)} {
			keep[filepath.Base(path)] = true
		}
		failed = append(failed, egresssocket.WriteHosts(g.dir, bot, f.hosts), egresssocket.WriteModels(g.dir, bot, f.models),
			g.writeCA(ctx, bot))
	}
	entries, err := os.ReadDir(egresssocket.Sockets(g.dir))
	if err != nil {
		return errors.Join(append(failed, err)...)
	}
	for _, e := range entries {
		if keep[e.Name()] || !slices.ContainsFunc(botFileSuffixes, func(s string) bool { return strings.HasSuffix(e.Name(), s) }) {
			continue
		}
		if err := os.Remove(filepath.Join(egresssocket.Sockets(g.dir), e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// writeCA writes the CA the gateway answers for bot's workspace beside
// its sockets, and removes the one there where the gateway holds none.
func (g *Gateway) writeCA(ctx context.Context, bot string) error {
	ca, err := g.client.Authority(ctx, egresssocket.ID(bot))
	var answered *egressapi.Error
	if errors.As(err, &answered) && answered.Status == http.StatusNotFound {
		if err := os.Remove(egresssocket.CAFile(g.dir, bot)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err != nil {
		return called(err)
	}
	return egresssocket.WriteCA(g.dir, bot, ca)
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
		return errorx.Wrap(ErrRefused, answered.Error())
	}
	return errorx.Wrap(ErrUnreachable, err.Error())
}

// errorOf names what failed in a step of the gateway's start.
func errorOf(step string, err error) error {
	return fmt.Errorf("%s: %w", step, err)
}
