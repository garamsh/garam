package worker

import (
	"context"
	"time"
)

// Leads says what keeps a lead bot's workers from a turn.
type Leads interface {
	// Held answers WhyLeadStopped, WhyStopSwitch or, where only accounts
	// that rest are left, WhyUsageLimit with when one is back. It is
	// empty where nothing holds them.
	Held(ctx context.Context, bot string) (Why, time.Time, error)
}
