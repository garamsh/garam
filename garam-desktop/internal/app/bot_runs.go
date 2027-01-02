package app

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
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
	// puttings holds the turn whose tools were put on a bot last: a bot's
	// ID to its *putting.
	puttings sync.Map
	// wraps are ReadTurns's, called before the runs were made.
	wraps []func(botrun.Turns) botrun.Turns
}

// putting is a turn's tools being put on its bot, which are or came to
// nothing once done is closed.
type putting struct {
	turn string
	done chan struct{}
	// failed says that they came to nothing.
	failed bool
}

// missingTools tells a bot that it may miss tools it has, as a cluster's
// bot is told.
const missingTools = "garam could not say which tools of your organization's connections you have now, or whether you have " +
	"email, so some tools may be missing. Where your work needs one that you do not have, say so, and do not reach that " +
	"service another way."

const (
	// readyWithin is how long a turn waits for the bot's tools in its run.
	// Where they do not come the bot goes on with the ones it had.
	readyWithin = 10 * time.Second
	// heldWithin is how much of that the other bots' turns wait with it.
	heldWithin = time.Second
)

var (
	_ message.Runs       = (*lateRuns)(nil)
	_ registeredbot.Runs = (*lateRuns)(nil)
)

// make has the runs told to platform, where it is told of any.
func (l *lateRuns) make(db *sql.DB, platform registeredbot.Platform, registered registeredbot.Service, messages message.Service, now func() time.Time) {
	if p, ok := platform.(botrun.Platform); ok {
		l.service = botrun.NewService(botrunsqlite.New(db), p, registered, messages, now)
		for _, wrap := range l.wraps {
			l.service.ReadTurns(wrap)
		}
	}
}

// ReadTurns is botrun.Service's, also of runs that are not made yet.
func (l *lateRuns) ReadTurns(wrap func(botrun.Turns) botrun.Turns) {
	if l.service == nil {
		l.wraps = append(l.wraps, wrap)
		return
	}
	l.service.ReadTurns(wrap)
}

// Begin implements message.Runs.
func (l *lateRuns) Begin(ctx context.Context, bot, turn string, start message.RunStart) error {
	if l.service == nil {
		return nil
	}
	if err := l.service.Begin(ctx, bot, turn, start); err != nil {
		return err
	}
	// A side Bot's run gives its bot no tools: what is put on the bot is
	// what it may use in a turn of its own.
	if l.ready == nil || start.Lane != "" {
		return nil
	}
	select {
	case <-l.put(ctx, bot, turn):
		return nil
	case <-time.After(heldWithin):
		return message.ErrRunAsked
	}
}

// put starts putting on bot the tools it has in the run of turn, once for
// each turn, and answers what is closed when that ended.
func (l *lateRuns) put(ctx context.Context, bot, turn string) <-chan struct{} {
	if last, ok := l.puttings.Load(bot); ok && last.(*putting).turn == turn {
		return last.(*putting).done
	}
	p := &putting{turn: turn, done: make(chan struct{})}
	l.puttings.Store(bot, p)
	go func(ctx context.Context) {
		defer close(p.done)
		ctx, cancel := context.WithTimeout(ctx, readyWithin)
		defer cancel()
		in, err := l.service.In(ctx, bot, turn)
		// A bot with no run has no connections of an organization to miss.
		inRun := err != nil || botrun.Of(in) != ""
		if err == nil {
			err = l.ready(in, bot)
		}
		if err != nil {
			p.failed = inRun
			slog.WarnContext(ctx, "the bot's tools in its run were not put on it", "bot", bot, "error", err)
		}
	}(context.WithoutCancel(ctx))
	return p.done
}

// told is what bot is told as turn begins: that it may miss tools, where
// they were not put on it.
func (l *lateRuns) told(bot, turn string) string {
	last, ok := l.puttings.Load(bot)
	if !ok || last.(*putting).turn != turn {
		return ""
	}
	p := last.(*putting)
	select {
	case <-p.done:
		if p.failed {
			return missingTools
		}
	default:
	}
	return ""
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

// Leave implements worker.Runs.
func (l *lateRuns) Leave(ctx context.Context, bot, turn string) error {
	if l.service == nil {
		return nil
	}
	return l.service.Leave(ctx, bot, turn)
}

// SplitOf implements bottool.WorkerOrigins.
func (l *lateRuns) SplitOf(ctx context.Context, bot, turn string) (string, error) {
	if l.service == nil {
		return "", nil
	}
	return l.service.SplitOf(ctx, bot, turn)
}
