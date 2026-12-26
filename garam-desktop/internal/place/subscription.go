package place

import (
	"context"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// DeclaresSubscription says whether the Bot name is declared to reach
// its model by a subscription, which a key given to it does not change.
func (c *Client) DeclaresSubscription(ctx context.Context, name string) (bool, error) {
	d, err := c.Describe(ctx, name)
	if err != nil {
		return false, err
	}
	return d.object.Spec.Agent.Auth == declared.AuthSubscription, nil
}
