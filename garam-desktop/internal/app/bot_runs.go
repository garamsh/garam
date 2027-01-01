package app

import (
	"context"
	"database/sql"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	botrunsqlite "github.com/garamsh/garam/garam-desktop/internal/botrun/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// lateRuns is the runs of this PC's bots, which are made after the
// messages and the registrations that name them. A PC whose garam is
// told of none has none made.
type lateRuns struct {
	service botrun.Service
}

var (
	_ message.Runs       = (*lateRuns)(nil)
	_ registeredbot.Runs = (*lateRuns)(nil)
)

// make has the runs told to platform, where it is told of any.
func (l *lateRuns) make(db *sql.DB, platform registeredbot.Platform, registered registeredbot.Service, messages message.Service, now func() time.Time) {
	if p, ok := platform.(botrun.Platform); ok {
		l.service = botrun.NewService(botrunsqlite.New(db), p, registered, messages, now)
	}
}

// Begin implements message.Runs.
func (l *lateRuns) Begin(ctx context.Context, bot, turn string, start message.RunStart) error {
	if l.service == nil {
		return nil
	}
	return l.service.Begin(ctx, bot, turn, start)
}

// Outside implements message.Runs.
func (l *lateRuns) Outside(ctx context.Context, bot, turn string) error {
	if l.service == nil {
		return nil
	}
	return l.service.Outside(ctx, bot, turn)
}

// In is botrun.Service's.
func (l *lateRuns) In(ctx context.Context, bot, turn string) (context.Context, error) {
	if l.service == nil {
		return ctx, nil
	}
	return l.service.In(ctx, bot, turn)
}

// Apart is botrun.Service's.
func (l *lateRuns) Apart(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error {
	if l.service == nil {
		return f(ctx)
	}
	return l.service.Apart(ctx, bot, outside, f)
}

// InHand is botrun.Service's.
func (l *lateRuns) InHand(ctx context.Context, bot string) (context.Context, error) {
	if l.service == nil {
		return ctx, nil
	}
	return l.service.InHand(ctx, bot)
}

// Pass is botrun.Service's.
func (l *lateRuns) Pass(ctx context.Context) error {
	if l.service == nil {
		return nil
	}
	return l.service.Pass(ctx)
}
