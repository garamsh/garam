package clusterconnection

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/connector/internal/report"
)

const reportsPath = prefix + "/clusters/self/reports"

var _ report.Garam = (*Client)(nil)

// Report sends one encoded report (REP-1).
func (c *Client) Report(ctx context.Context, bearer string,
	encoded []byte) error {
	response, _, err := c.postJSON(ctx, reportsPath, bearer,
		json.RawMessage(encoded))
	if err != nil {
		return err
	}
	return statusError(response)
}
