package account

import (
	"context"
	"slices"

	"github.com/garamsh/garam/lib/errorx"
)

// OrgKey is an organization's API key as the desktop shows it: its name,
// its provider, the cluster it is registered on and the models it
// allows. It holds no value, and no route of the desktop takes one: an
// organization registers its keys on its own cluster (ADR-0324).
type OrgKey struct {
	Name          string   `json:"name"`
	Provider      string   `json:"provider"`
	Cluster       string   `json:"cluster"`
	AllowedModels []string `json:"allowedModels"`
}

// OrgKeys lists org's API keys by name, read only, in the order the
// platform answers them.
func (c *Client) OrgKeys(ctx context.Context, org string) ([]OrgKey, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListModelKeysWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the organization's API keys", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	keys := make([]OrgKey, 0, len(resp.JSON200.Keys))
	for _, k := range resp.JSON200.Keys {
		keys = append(keys, OrgKey{
			Name: k.Name, Provider: string(k.Provider), Cluster: k.Cluster, AllowedModels: slices.Clone(k.AllowedModels),
		})
	}
	return keys, nil
}
