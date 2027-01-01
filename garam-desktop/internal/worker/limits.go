package worker

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of workers (ADR-0505 decisions 11 and 12). At a limit
// nothing is dropped.
const (
	// MaxHeld is how many workers a bot holds at once, those dismissed
	// apart.
	MaxHeld = 30
	// MaxStartsAnHour is how many a bot starts in an hour.
	MaxStartsAnHour = 60
	// MaxTurn is how long one turn lasts.
	MaxTurn = 6 * time.Hour
)

// Errors of the limits.
var (
	ErrTooMany  = errorx.New(errorx.KindResourceExhausted, "the bot holds as many workers as it may: dismiss one first")
	ErrTooOften = errorx.New(errorx.KindResourceExhausted, "the bot has started as many workers this hour as it may")
)

// mayStart answers whether the bot that has held, its workers, may
// start one more at now.
func mayStart(held []Worker, now time.Time) error {
	holding, started := 0, 0
	for _, w := range held {
		if w.State != StateDismissed {
			holding++
		}
		if now.Sub(w.Created) < time.Hour {
			started++
		}
	}
	switch {
	case holding >= MaxHeld:
		return ErrTooMany
	case started >= MaxStartsAnHour:
		return ErrTooOften
	}
	return nil
}
