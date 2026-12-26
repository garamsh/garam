package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/ownaudience"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// EgressHost is a place's provider that says what each of its workspaces may reach apart from its spec:
// the agent-sandbox provider, in the workspace's EgressPolicy (specs/sandbox-capabilities). What it is
// given reaches a running workspace, whose workload stays.
type EgressHost interface {
	// Labels reads the labels of every workspace of the place, one whose spec cannot be read among them.
	Labels(ctx context.Context) (map[workspace.Name]map[string]string, error)
	// CloseInternet takes the internet off what the workspace may reach, and changes nothing else.
	CloseInternet(ctx context.Context, name workspace.Name) error
	// SetEgress has the workspace reach egress beside its spec's routes and gateway hosts.
	SetEgress(ctx context.Context, name workspace.Name, egress sandboxworkspace.Egress) error
	// Connections reads the app connections the workspace may use now.
	Connections(ctx context.Context, name workspace.Name) ([]sandboxworkspace.Connection, error)
}

var _ EgressHost = (*sandboxworkspace.Provider)(nil)

// ProviderNames reads the names of the cluster's model providers. An app connection and a model provider
// share one form of placeholder, and one policy that names both has nothing put in for the name, so a
// service of such a name is not connected.
type ProviderNames interface {
	ProviderNames(ctx context.Context) ([]string, error)
}

// readOnce is a pass's ProviderNames: it reads the cluster's providers at the first Bot that needs them,
// and answers every other Bot of the pass the same.
type readOnce struct {
	from  ProviderNames
	read  bool
	names []string
	err   error
}

func (r *readOnce) ProviderNames(ctx context.Context) ([]string, error) {
	if !r.read {
		r.names, r.err = r.from.ProviderNames(ctx)
		r.read = true
	}
	return r.names, r.err
}

// forPass is the place as one pass reads it, its model providers once.
func (p Place) forPass() Place {
	if p.Providers != nil {
		p.Providers = &readOnce{from: p.Providers}
	}
	return p
}

// DeclaredService is one service a Bot's workspace reaches with its own clients (interface 1 SVC-1).
type DeclaredService struct {
	Name string
	// Server is the URL of the service's deployment.
	Server string
	// Audience is the audience the deployment accepts, and Scope what a token for it is asked for.
	Audience string
	Scope    []string
}

// maxPathPrefix bounds a connection's path prefix, as the EgressPolicy does (specs/sandbox-capabilities).
const maxPathPrefix = 1024

// connectionOf is the app connection by which a workspace reaches service: the bot's token for it is put
// in on its server's host, below the server's path. It answers false for a server no connection can name,
// which is then unavailable to the Bot.
func connectionOf(service DeclaredService) (sandboxworkspace.Connection, bool) {
	server, err := url.Parse(service.Server)
	if err != nil || server.Scheme != "https" || server.Hostname() == "" {
		return sandboxworkspace.Connection{}, false
	}
	host := server.Hostname()
	if port := server.Port(); port != "" && port != "443" {
		host += ":" + port
	}
	if !sandboxworkspace.NamesHost(host) {
		return sandboxworkspace.Connection{}, false
	}
	connection := sandboxworkspace.Connection{Name: service.Name, Hosts: []string{host}}
	if path := strings.TrimRight(server.EscapedPath(), "/"); path != "" {
		// Ended at a segment, so the token of /org never goes to /organization.
		connection.PathPrefix = path + "/"
	}
	if len(connection.PathPrefix) > maxPathPrefix {
		return sandboxworkspace.Connection{}, false
	}
	return connection, true
}

// ServiceHosts are the hosts a request to a service at server goes to, as the workspace's connection for it
// names them, and none where no connection can name it.
func ServiceHosts(server string) []string {
	connection, _ := connectionOf(DeclaredService{Server: server})
	return connection.Hosts
}

// providersNamed are the names of declared's services that the place's cluster gives a model provider too.
func (p Place) providersNamed(ctx context.Context, declared Declared) ([]string, error) {
	if p.Providers == nil || len(declared.Services) == 0 {
		return nil, nil
	}
	providers, err := p.Providers.ProviderNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the cluster's model providers: %w", err)
	}
	var taken []string
	for _, service := range declared.Services {
		if slices.Contains(providers, service.Name) {
			taken = append(taken, service.Name)
		}
	}
	return taken, nil
}

// kept answers whether declared's workspaces at place are kept from the internet: its Bot is Listed or
// confined, or the cluster does not announce egress or the internet.
func (p Place) kept(declared Declared) bool {
	return declared.HostsAlone || !p.serves(capabilityEgress) || p.internet() == sandboxworkspace.InternetOff
}

// egressOf is what declared's workspaces at place may reach: the hosts it names, the connection of each
// service it declares, and the internet unless it is Listed or confined (INET-1). The internet is given
// only where the cluster announces internet-egress, and left as it is while the announcement is not read.
// A place whose cluster does not announce egress gives none of them.
func egressOf(ctx context.Context, place Place, declared Declared) (sandboxworkspace.Egress, error) {
	if !place.serves(capabilityEgress) {
		return sandboxworkspace.Egress{}, nil
	}
	var egress sandboxworkspace.Egress
	for _, host := range declared.Hosts {
		if sandboxworkspace.NamesHost(host) {
			egress.Hosts = append(egress.Hosts, host)
		}
	}
	taken, err := place.providersNamed(ctx, declared)
	if err != nil {
		return sandboxworkspace.Egress{}, err
	}
	for _, service := range declared.Services {
		if slices.Contains(taken, service.Name) {
			continue
		}
		if connection, ok := connectionOf(service); ok {
			egress.Connections = append(egress.Connections, connection)
		}
	}
	if !declared.HostsAlone {
		egress.Internet = place.internet()
	}
	return egress, nil
}

// internet is what the place gives a workspace whose Bot may reach the internet.
func (p Place) internet() sandboxworkspace.Internet {
	if p.AnnouncedInternet == nil {
		return sandboxworkspace.InternetHeld
	}
	switch announced, read := p.AnnouncedInternet(); {
	case !read:
		return sandboxworkspace.InternetHeld
	case announced:
		return sandboxworkspace.InternetOn
	default:
		return sandboxworkspace.InternetOff
	}
}

// closeInternet takes the internet off the Bot's workspace at t where its place keeps it from it. It is done
// before anything else of the egress is read or written, so no other failure leaves the workspace open.
func closeInternet(ctx context.Context, t target, declared Declared) error {
	if t.place.EgressHost == nil || !t.place.kept(declared) {
		return nil
	}
	return t.place.EgressHost.CloseInternet(ctx, t.name)
}

// unnamed holds, for each Bot that names hosts no EgressPolicy can name, the ones last logged, so a pass
// logs them again only where they changed.
type unnamed struct {
	mu   sync.Mutex
	said map[Bot]unnamedHosts
}

type unnamedHosts struct {
	uid   string
	hosts []string
}

func newUnnamed() *unnamed { return &unnamed{said: map[Bot]unnamedHosts{}} }

// note answers the hosts of declared that no EgressPolicy can name, and none where they are the last ones
// noted for the Bot.
func (u *unnamed) note(bot Bot, declared Declared) []string {
	hosts := slices.DeleteFunc(slices.Clone(declared.Hosts), sandboxworkspace.NamesHost)
	slices.Sort(hosts)
	u.mu.Lock()
	defer u.mu.Unlock()
	last := u.said[bot]
	if len(hosts) == 0 {
		delete(u.said, bot)
		return nil
	}
	if last.uid == declared.UID && slices.Equal(last.hosts, hosts) {
		return nil
	}
	u.said[bot] = unnamedHosts{uid: declared.UID, hosts: hosts}
	return hosts
}

// withoutUnissued is declared less the services the token broker issues no token for, which are held
// unavailable (interface 1 SVC-2): one that names no scope, and one whose audience is among
// ServiceAudiences.
func (s *service) withoutUnissued(ctx context.Context, declared Declared) (Declared, error) {
	if len(declared.Services) == 0 {
		return declared, nil
	}
	issuer, err := s.credentials.issuerURL(ctx)
	if err != nil {
		return Declared{}, fmt.Errorf("read the API server's issuer: %w", err)
	}
	own := append([]string{s.cfg.Audience}, s.cfg.ServiceAudiences...)
	declared.Services = slices.DeleteFunc(slices.Clone(declared.Services), func(service DeclaredService) bool {
		return len(service.Scope) == 0 || ownaudience.Holds(own, issuer, service.Audience)
	})
	return declared, nil
}

// giveEgress writes what the Bot's workspace at t may reach, where its place says it. A host no policy can
// name is left out, as the API server refuses the whole policy for it, and logged. A cluster that holds no
// EgressPolicy definition has no gateway that reads one, so its workspace is given none.
func (s *service) giveEgress(ctx context.Context, t target, bot Bot, declared Declared) error {
	if t.place.EgressHost == nil {
		return nil
	}
	declared, err := s.withoutUnissued(ctx, declared)
	if err != nil {
		return err
	}
	if hosts := s.unnamed.note(bot, declared); len(hosts) > 0 {
		s.cfg.Log.Warn("hosts the Bot names are no names an EgressPolicy takes, and are not reached",
			"namespace", bot.Namespace, "bot", bot.Name, "hosts", hosts)
	}
	egress, err := egressOf(ctx, t.place, declared)
	if err != nil {
		return err
	}
	err = t.place.EgressHost.SetEgress(ctx, t.name, egress)
	if errors.Is(err, sandboxworkspace.ErrNoEgressPolicies) {
		s.cfg.Log.Warn("the cluster holds no EgressPolicy definition, so what the Bot declares it may reach is not applied",
			"namespace", bot.Namespace, "bot", bot.Name, "error", err)
		return nil
	}
	return err
}

// syncEgress gives every served Bot's workspaces what the Bot declares now, so a changed declaration
// reaches a running workspace without the Bot acquiring it again. The ones to be kept from the internet are
// closed before any is given anything, so a pass that ends at its deadline has closed them first. A workspace
// is found by its labels alone, so one whose spec cannot be read is closed too. A Bot it cannot read, or a
// workspace it cannot write, is left for the next pass.
func (s *service) syncEgress(ctx context.Context) {
	for _, provider := range slices.Sorted(maps.Keys(s.cfg.Places)) {
		place := s.cfg.Places[provider].forPass()
		if place.EgressHost == nil {
			continue
		}
		all, err := place.EgressHost.Labels(ctx)
		if err != nil {
			s.cfg.Log.Warn("the egress pass cannot list a provider's workspaces", "provider", provider, "error", err)
			continue
		}
		s.eachDeclared(ctx, all, func(name workspace.Name, _ Bot, declared Declared) error {
			return closeInternet(ctx, target{name: name, provider: provider, place: place}, declared)
		})
		s.eachDeclared(ctx, all, func(name workspace.Name, bot Bot, declared Declared) error {
			return s.giveEgress(ctx, target{name: name, provider: provider, place: place}, bot, declared)
		})
	}
}

// eachDeclared has write act on each workspace of all, which holds each one's labels, whose Bot is served,
// with what the Bot declares now.
func (s *service) eachDeclared(ctx context.Context, all map[workspace.Name]map[string]string,
	write func(workspace.Name, Bot, Declared) error,
) {
	for _, name := range slices.Sorted(maps.Keys(all)) {
		o, ok := s.ownerOf(name, all[name])
		if !ok || !s.stillServed(ctx, o.bot) {
			continue
		}
		log := s.cfg.Log.With("namespace", o.bot.Namespace, "bot", o.bot.Name, "attachment", o.attachment)
		declared, exists, err := s.cfg.Bots.Bot(ctx, o.bot)
		if err != nil {
			log.Warn("the egress pass cannot read a Bot", "error", err)
			continue
		}
		if !exists || declared.UID != o.uid || declared.NotFromGaram {
			continue
		}
		if err := write(name, o.bot, declared); err != nil {
			log.Warn("the egress pass cannot write what a workspace may reach", "error", err)
		}
	}
}

// connected are the declared services the workspace at t may use now, and the placeholder of each, read
// from what the workspace is given and not from what the Bot declares.
func connected(ctx context.Context, t target, declared Declared) (map[string]string, error) {
	if t.place.EgressHost == nil || len(declared.Services) == 0 {
		return nil, nil
	}
	held, err := t.place.EgressHost.Connections(ctx, t.name)
	if err != nil {
		return nil, fmt.Errorf("read what the workspace may use: %w", err)
	}
	var services map[string]string
	for _, connection := range held {
		if !slices.ContainsFunc(declared.Services, func(s DeclaredService) bool { return s.Name == connection.Name }) {
			continue
		}
		if services == nil {
			services = map[string]string{}
		}
		services[connection.Name] = connection.Placeholder()
	}
	return services, nil
}
