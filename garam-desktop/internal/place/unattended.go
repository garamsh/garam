package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// RunsUnattended says whether the Bot name may be run with nobody
// having pressed anything: the daemon reports, as it is asked, that its
// engine runs on an API key (ADR-0377). A sign-in the daemon reports as
// a subscription, does not report or names by a word this client does
// not know, and a Bot the place does not hold, all answer false.
func (c *Client) RunsUnattended(ctx context.Context, name string) (bool, error) {
	if err := c.Check(ctx); err != nil {
		return false, err
	}
	path := objectPath(v1alpha1.KindBot, name)
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return false, err
	}
	if a.status == http.StatusNotFound {
		return false, nil
	}
	if a.status != http.StatusOK {
		return false, a.failure(http.MethodGet, path)
	}
	var entry v1alpha1.Entry
	if err := json.Unmarshal(a.body, &entry); err != nil {
		return false, fmt.Errorf("read the Bot %s: %w", name, err)
	}
	return entry.AuthKind == v1alpha1.AuthKindAPIKey, nil
}
