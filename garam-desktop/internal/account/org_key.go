package account

import (
	"context"
	"slices"

	"github.com/garamsh/garam/lib/errorx"
)

// OrgKey is an organization's model route as the desktop shows it: its
// name, its provider, the cluster that holds it, the models it allows
// and whether the cluster has its key. The route and its key are
// registered on the organization's own cluster, so it holds no value,
// and no route of the desktop takes one (ADR-0324, ADR-0341).
type OrgKey struct {
	Name          string   `json:"name"`
	Provider      string   `json:"provider"`
	Cluster       string   `json:"cluster"`
	AllowedModels []string `json:"allowedModels"`
	// Ready is True where the cluster took the route and holds its key,
	// False where it does not, and Unknown where it has not said.
	Ready string `json:"ready"`
	// Reason is mvmd's word for the state, KeyMissing or Rejected where
	// the route cannot be used, and Message what the cluster said of it.
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// OrgKeys lists org's model routes by name, read only, in the order the
// platform answers them.
func (c *Client) OrgKeys(ctx context.Context, org string) ([]OrgKey, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListModelRoutesWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the organization's model routes", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	keys := make([]OrgKey, 0, len(resp.JSON200.Routes))
	for _, r := range resp.JSON200.Routes {
		key := OrgKey{
			Name: r.Name, Provider: string(r.Provider), Cluster: r.InstanceName,
			AllowedModels: slices.Clone(r.AllowedModels), Ready: string(r.Ready.Status),
		}
		if r.Ready.Reason != nil {
			key.Reason = *r.Ready.Reason
		}
		if r.Ready.Message != nil {
			key.Message = *r.Ready.Message
		}
		keys = append(keys, key)
	}
	return keys, nil
}
