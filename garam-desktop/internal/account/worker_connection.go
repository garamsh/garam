package account

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

// WorkerConnection is an app connection whose service garam calls
// itself, which is what a bot's workers can be given: its name, its
// provider and whom its allow list names. It carries nothing else.
type WorkerConnection struct {
	Name     string
	Provider string
	AllBots  bool
	Bots     []string
}

// WorkerConnections answers the organization's connections a worker can
// be given, as the signed-in member reads them. One for a person's own
// asking alone is none of them.
func (p RegisteredBots) WorkerConnections(ctx context.Context, organization string) ([]WorkerConnection, error) {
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
	var out []WorkerConnection
	for _, c := range resp.JSON200.Connections {
		if c.Tools == nil || !*c.Tools || c.PersonOnly != nil && *c.PersonOnly {
			continue
		}
		out = append(out, WorkerConnection{
			Name: c.Name, Provider: c.Provider, AllBots: c.AllowList.AllBots, Bots: c.AllowList.Bots,
		})
	}
	return out, nil
}
