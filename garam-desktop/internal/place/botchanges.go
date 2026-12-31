package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// BotChange is a line of the daemon's record of changes of one bot
// (CHG-2). The record is for reference and proves nothing (CHG-3).
type BotChange = v1alpha1.BotChange

// botChangesSince is the release that keeps the record (CHG-1).
const botChangesSince = "0.63.0"

// BotChanges reads the recorded changes of bot, the newest first. A
// daemon older than botChangesSince is ErrUnsupported.
func (c *Client) BotChanges(ctx context.Context, bot string) ([]BotChange, error) {
	if err := c.requires(ctx, botChangesSince); err != nil {
		return nil, err
	}
	path := v1alpha1.Prefix + "/bot-changes?bot=" + url.QueryEscape(bot)
	a, err := sendBody(ctx, http.MethodGet, path, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	if a.status != http.StatusOK {
		return nil, a.failure(http.MethodGet, path)
	}
	var list v1alpha1.List[BotChange]
	if err := json.Unmarshal(a.body, &list); err != nil {
		return nil, fmt.Errorf("read the changes of %s: %w", bot, err)
	}
	return list.Items, nil
}
