package worker

import (
	"context"
	"time"
)

// LeadRecord is the bot that workers kept were started for.
type LeadRecord struct{ Bot, Identity string }

// Leads says what keeps a lead bot's workers from a turn. It is asked
// before each turn begins and as each runs.
type Leads interface {
	// Held answers WhyLeadStopped, WhyStopSwitch or WhyUsageLimit with
	// when that ends: where only accounts that rest are left, or the
	// day's limit of the model key the lead runs on is spent. It is empty
	// where nothing holds them.
	Held(ctx context.Context, bot string) (Why, time.Time, error)
	// Identities answers the daemon's identity of every bot it holds, by
	// name, empty where it gives none. A bot it does not name is gone.
	Identities(ctx context.Context) (map[string]string, error)
	// Isolation answers how the bot's isolation stands, as
	// Draft.Isolation says it.
	Isolation(ctx context.Context, bot string) (string, error)
}
