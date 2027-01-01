package app

import (
	"context"
	"database/sql"
	"log/slog"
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
	// ready puts on a bot the tools it has in the run that ctx names; nil
	// puts none.
	ready func(ctx context.Context, bot string) error
}

// readyWithin is how long a turn waits for the bot's tools in its run.
// Where they do not come the bot goes on with the ones it had.
const readyWithin = 10 * time.Second

var _ message.Runs = (*lateRuns)(nil)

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
	if err := l.service.Begin(ctx, bot, turn, start); err != nil {
		return err
	}
	if l.ready == nil {
		return nil
	}
	if err := l.tools(ctx, bot, turn); err != nil {
		slog.WarnContext(ctx, "the bot's tools in its run were not put on it", "bot", bot, "error", err)
	}
	return nil
}

// tools puts on bot the tools it has in the run of turn.
func (l *lateRuns) tools(ctx context.Context, bot, turn string) error {
	ctx, err := l.service.In(ctx, bot, turn)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, readyWithin)
	defer cancel()
	return l.ready(ctx, bot)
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
