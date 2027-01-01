package account

import (
	"context"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// ConnectionToken is an app connection's short access token as garam
// answers it: where it may go and the header it goes in, after Scheme.
type ConnectionToken struct {
	AccessToken  string
	ExpiresAt    time.Time
	Hosts        []string
	HeaderName   string
	HeaderScheme string
	// UserAgentComment is what the gateway appends to the User-Agent of
	// a request it puts the token in: the bot's GRN and its owner's.
	UserAgentComment string
	// Kind is how the host reads the token: Bearer.
	Kind string
}

// TokenRefusal is garam's answer other than a token: its HTTP status
// alone, never what garam said.
type TokenRefusal struct {
	Status int
}

func (r *TokenRefusal) Error() string { return fmt.Sprintf("garam answered %d", r.Status) }

// AppConnection is one of an organization's app connections as its
// member reads it: its name, its allow list and the hosts of its
// provider, empty where the deployment names no such provider.
type AppConnection struct {
	Name    string
	AllBots bool
	Bots    []string
	Hosts   []string
}

// ConnectionToken answers the access token of the organization's
// connection, asked with the registered bot's delegated token for
// iam:bot.secret-use (ADR-0346 decision 3, garam-server ADR-0374
// decision 8). An answer other than the token is a
// *TokenRefusal.
func (p RegisteredBots) ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (ConnectionToken, error) {
	api, err := p.bot(ctx, acting.Organization, acting.Slug, actionSecretUse)
	if err != nil {
		return ConnectionToken{}, err
	}
	resp, err := api.IssueRegisteredBotConnectionTokenWithResponse(ctx, acting.Organization, acting.Slug,
		platformsdk.RegisteredBotConnectionTokenRequest{Connection: connection})
	if err != nil {
		return ConnectionToken{}, errorx.Wrap(err, "ask for the connection's token", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return ConnectionToken{}, &TokenRefusal{Status: resp.HTTPResponse.StatusCode}
	}
	t := resp.JSON200
	return ConnectionToken{AccessToken: t.AccessToken, ExpiresAt: t.ExpiresAt, Hosts: t.Hosts,
		HeaderName: t.Header.Name, HeaderScheme: t.Header.Scheme, UserAgentComment: t.UserAgentComment, Kind: t.Kind}, nil
}

// ConnectionNames answers the name of every connection of the
// organization, as the signed-in member reads them.
func (p RegisteredBots) ConnectionNames(ctx context.Context, organization string) ([]string, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListConnectionsWithResponse(ctx, organization)
	if err != nil {
		return nil, errorx.Wrap(err, "list the app connections", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	names := make([]string, 0, len(resp.JSON200.Connections))
	for _, c := range resp.JSON200.Connections {
		names = append(names, c.Name)
	}
	return names, nil
}

// AppConnections answers the organization's app connections as the
// signed-in member reads them, each with the hosts of its provider, but
// for those whose service garam calls itself: it gives no token of one.
func (p RegisteredBots) AppConnections(ctx context.Context, organization string) ([]AppConnection, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	providers, err := api.ListConnectionProvidersWithResponse(ctx, organization)
	if err != nil {
		return nil, errorx.Wrap(err, "list the app connection providers", errorx.KindUnavailable)
	}
	if providers.JSON200 == nil {
		return nil, refusal(providers.HTTPResponse, providers.Body)
	}
	hosts := map[string][]string{}
	for _, pr := range providers.JSON200.Providers {
		hosts[pr.Id] = pr.Hosts
	}
	resp, err := api.ListConnectionsWithResponse(ctx, organization)
	if err != nil {
		return nil, errorx.Wrap(err, "list the app connections", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]AppConnection, 0, len(resp.JSON200.Connections))
	for _, c := range resp.JSON200.Connections {
		if c.Tools != nil && *c.Tools {
			continue
		}
		all = append(all, AppConnection{Name: c.Name, AllBots: c.AllowList.AllBots, Bots: c.AllowList.Bots,
			Hosts: hosts[c.Provider]})
	}
	return all, nil
}
