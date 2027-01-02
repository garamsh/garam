package worker

import (
	"context"
	"time"
)

// Leads says what keeps a lead bot's workers from a turn. It is asked
// before each turn begins and as each runs.
type Leads interface {
	// Held answers WhyLeadStopped, WhyStopSwitch or WhyUsageLimit with
	// when that ends: where only accounts that rest are left, or the
	// day's limit of the model key the lead runs on is spent. It is empty
	// where nothing holds them.
	Held(ctx context.Context, bot string) (Why, time.Time, error)
	// Gone says whether the daemon no longer holds the bot.
	Gone(ctx context.Context, bot string) (bool, error)
}
