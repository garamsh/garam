package place

import (
	"context"
	"fmt"
	"time"
)

// removal is the time STOP-3 gives the daemon to take a stopped Bot
// from its host.
const removal = 5 * time.Second

// Restart stops the Bot name at once and starts it again, cutting off
// its current task. The daemon has no restart of its own, so the start
// waits until the stop has reached the Bot's host: an earlier one could
// leave the host never seeing the Bot stopped.
func (c *Client) Restart(ctx context.Context, name string) error {
	if _, err := c.Stop(ctx, name, StopNow); err != nil {
		return err
	}
	if err := c.sleep(ctx, removal); err != nil {
		return fmt.Errorf("%s is stopped and was not started again: %w", name, err)
	}
	if err := c.startAgain(ctx, name); err != nil {
		return fmt.Errorf("%s is stopped and was not started again: %w", name, err)
	}
	return nil
}
