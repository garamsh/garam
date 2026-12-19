package account

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

var _ tokenbroker.Platform = RegisteredBots{}

// ConnectionToken implements tokenbroker.Garam: the access token of the
// organization's connection, asked with the registered bot's own
// credential (ADR-0346 decision 3). An answer other than the token is a
// *tokenbroker.Refusal of its status, which carries none of its body.
func (p RegisteredBots) ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (tokenbroker.Token, error) {
	api, err := p.bot(acting.Token)
	if err != nil {
		return tokenbroker.Token{}, err
	}
	resp, err := api.IssueRegisteredBotConnectionTokenWithResponse(ctx, acting.Organization, acting.Slug,
		platformsdk.RegisteredBotConnectionTokenRequest{Connection: connection})
	if err != nil {
		return tokenbroker.Token{}, errorx.Wrap(err, "ask for the connection's token", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return tokenbroker.Token{}, &tokenbroker.Refusal{Status: resp.HTTPResponse.StatusCode}
	}
	t := resp.JSON200
	return tokenbroker.Token{AccessToken: t.AccessToken, ExpiresAt: t.ExpiresAt, Hosts: t.Hosts,
		Header: tokenbroker.Header{Name: t.Header.Name, Scheme: t.Header.Scheme}}, nil
}

// Connections implements tokenbroker.Platform: the organization's app
// connections as the signed-in member reads them, each with the hosts
// of its provider.
func (p RegisteredBots) Connections(ctx context.Context, organization string) ([]tokenbroker.Connection, error) {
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
	all := make([]tokenbroker.Connection, 0, len(resp.JSON200.Connections))
	for _, c := range resp.JSON200.Connections {
		all = append(all, tokenbroker.Connection{Name: c.Name, AllBots: c.AllowList.AllBots, Bots: c.AllowList.Bots,
			Hosts: hosts[c.Provider]})
	}
	return all, nil
}
