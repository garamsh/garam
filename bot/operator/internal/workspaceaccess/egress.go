package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// EgressHost is a place's provider that says what each of its workspaces may reach apart from its spec:
// the agent-sandbox provider, in the workspace's EgressPolicy (specs/sandbox-capabilities). What it is
// given reaches a running workspace, whose workload stays.
type EgressHost interface {
	// SetEgress has the workspace reach egress beside its spec's routes and gateway hosts.
	SetEgress(ctx context.Context, name workspace.Name, egress sandboxworkspace.Egress) error
	// Connections reads the app connections the workspace may use now.
	Connections(ctx context.Context, name workspace.Name) ([]sandboxworkspace.Connection, error)
}

// ProviderNames reads the names of the cluster's model providers. An app connection and a model provider
// share one form of placeholder, and one policy that names both has nothing put in for the name, so a
// service of such a name is not connected.
type ProviderNames interface {
	ProviderNames(ctx context.Context) ([]string, error)
}

// DeclaredService is one service a Bot's workspace reaches with its own clients (interface 1 SVC-1).
type DeclaredService struct {
	Name string
	// Server is the URL of the service's deployment.
	Server string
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
	connection := sandboxworkspace.Connection{Name: service.Name, Hosts: []string{host}}
	if path := strings.TrimRight(server.EscapedPath(), "/"); path != "" {
		// Ended at a segment, so the token of /org never goes to /organization.
		connection.PathPrefix = path + "/"
	}
	return connection, len(connection.PathPrefix) <= maxPathPrefix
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

// egressOf is what declared's workspaces at place may reach: the hosts it names, the connection of each
// service it declares, and the internet unless it is Listed or confined (INET-1). The internet is given
// only where the cluster announces internet-egress, and left as it is while the announcement is not read.
// A place whose cluster does not announce egress gives none of them.
func egressOf(ctx context.Context, place Place, declared Declared) (sandboxworkspace.Egress, error) {
	if !place.serves(capabilityEgress) {
		return sandboxworkspace.Egress{}, nil
	}
	egress := sandboxworkspace.Egress{Hosts: declared.Hosts}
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

// giveEgress writes what the Bot's workspace at t may reach, where its place says it. A cluster that holds
// no EgressPolicy definition has no gateway that reads one, so its workspace is given none.
func (s *service) giveEgress(ctx context.Context, t target, bot Bot, declared Declared) error {
	if t.place.EgressHost == nil {
		return nil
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
// reaches a running workspace without the Bot acquiring it again. A Bot it cannot read, or a workspace it
// cannot write, is left for the next pass.
func (s *service) syncEgress(ctx context.Context) {
	for _, provider := range slices.Sorted(maps.Keys(s.cfg.Places)) {
		place := s.cfg.Places[provider]
		if place.EgressHost == nil {
			continue
		}
		all, err := place.Provider.List(ctx)
		if err != nil {
			s.cfg.Log.Warn("the egress pass cannot list a provider's workspaces", "provider", provider, "error", err)
			continue
		}
		for _, ws := range all {
			o, ok := s.ownerOf(ws)
			if !ok || !s.stillServed(ctx, o.bot) {
				continue
			}
			log := s.cfg.Log.With("namespace", o.bot.Namespace, "bot", o.bot.Name, "attachment", o.attachment)
			declared, exists, err := s.cfg.Bots.Bot(ctx, o.bot)
			if err != nil {
				log.Warn("the egress pass cannot read a Bot", "error", err)
				continue
			}
			if !exists || declared.UID != o.uid {
				continue
			}
			t := target{name: ws.Name, provider: provider, place: place}
			if err := s.giveEgress(ctx, t, o.bot, declared); err != nil {
				log.Warn("the egress pass cannot write what a workspace may reach", "error", err)
			}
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
