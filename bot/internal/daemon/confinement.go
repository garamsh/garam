package daemon

import (
	"context"
	"errors"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// ErrNotConfined is an engine whose installed program was seen to do what a confined Bot is kept from.
var ErrNotConfined = errors.New("the engine on this PC does not keep a bot confined")

// confines is why the engine as it is installed now runs no confined Bot, one of the reasons of MSG-12, and
// empty where it was seen to confine one. Where it was not looked at, or did not confine one, the guard looks,
// and again until it does: the person updates it at any time. It is quick.
func (g *LoginGuard) confines(harness string) string {
	err, looked := g.opts.Engine.Confined(harness)
	switch {
	case !looked:
		g.lookConfined(harness)
		return v1alpha1.ReasonEngineUnanswered
	case err != nil:
		g.lookConfined(harness)
		return v1alpha1.ReasonEngineNotConfined
	}

	return ""
}

// confinesNow is confines before a piece of work, and has the engine itself asked whether it is still the one
// that was looked at: a program that starts another does not show its update.
func (g *LoginGuard) confinesNow(ctx context.Context, harness string) string {
	if why := g.confines(harness); why != "" {
		return why
	}
	ctx, cancel := context.WithTimeout(ctx, g.held)
	defer cancel()
	if err := g.opts.Engine.Confines(ctx, harness); err == nil {
		return ""
	}
	if why := g.confines(harness); why != "" {
		return why
	}

	return v1alpha1.ReasonEngineUnanswered
}

func (g *LoginGuard) lookConfined(harness string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.confining[harness] || g.ctx.Err() != nil {
		return
	}
	g.confining[harness] = true
	g.work.Go(func() { g.askConfines(harness) })
}

func (g *LoginGuard) askConfines(harness string) {
	for {
		was, looked := g.opts.Engine.Confined(harness)
		err := g.opts.Engine.Confines(g.ctx, harness)
		if g.ctx.Err() != nil {
			return
		}
		news := !looked || (was == nil) != (err == nil)
		g.mu.Lock()
		every := g.looks
		if err == nil {
			delete(g.confining, harness)
		}
		g.mu.Unlock()
		if news {
			if err != nil {
				g.opts.Logger.Warn("no confined Bot runs on an engine here", "harness", harness, "error", err)
			}
			g.told(harness)
		}
		if err == nil || !wait(g.ctx, every) {
			return
		}
	}
}
