package tokenbroker

import (
	"context"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
)

// IssueToBox is issueToBox for the gateway of the Pod gateway, which names the box by workspace.
func (b *Broker) IssueToBox(
	ctx context.Context, box Box, connection, gateway, workspace string,
) (*tokenv1.IssueTokenResponse, error) {
	return b.issueToBox(ctx, box, connection, place{gateway: gateway, workspace: workspace})
}
