package account

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// OrgCoworkBacklinks reads the nodes of the organization's Cowork whose
// body links the node id, by path (ADR-0298).
func (c *Client) OrgCoworkBacklinks(ctx context.Context, org, id string) ([]document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkBacklinksWithResponse(ctx, org, id)
	if err != nil {
		return nil, errorx.Wrap(err, "read what links the Cowork node", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]document.Node, 0, len(resp.JSON200.Nodes))
	for _, n := range resp.JSON200.Nodes {
		node, err := coworkNode(n)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}
