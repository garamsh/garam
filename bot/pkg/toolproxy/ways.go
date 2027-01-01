package toolproxy

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

// ErrOtherRun is a way that is open asked for as another run's.
var ErrOtherRun = errors.New("the way is open for another run")

// ErrTooManyWays is a bot that has as many ways open as it may.
var ErrTooManyWays = errors.New("the bot has too many ways open")

// ErrNoWay is a token asked for by the way a bot has open, where it has none, or more than one.
var ErrNoWay = errors.New("the bot has no one way open")

// maxWays bounds the ways of one bot open at a time.
const maxWays = 16

// ways holds the ways open now, by their bot's UID and their name. A token of a way is taken only
// while its way is here, so one that was ended, or that a start before opened, opens nothing.
type ways struct {
	mu   sync.Mutex
	open map[string]map[string]way
}

// way is one open way. Its opening is drawn as it is opened, so a name opened again after its end
// does not take the tokens of before.
type way struct {
	opening string
	// run is the controller's name of the run the way is of, empty where it gave none.
	run string
	// until is when its last token expires.
	until time.Time
}

// extend opens bot's way name of run, or keeps it open, until until, and answers its opening.
func (w *ways) extend(bot, name, run string, now, until time.Time) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prune(now)
	held, ok := w.open[bot][name]
	if !ok {
		if len(w.open[bot]) >= maxWays {
			return "", ErrTooManyWays
		}
		held.opening, held.run = rand.Text(), run
	}
	if held.run != run {
		return "", ErrOtherRun
	}
	if until.After(held.until) {
		held.until = until
	}
	if w.open == nil {
		w.open = map[string]map[string]way{}
	}
	if w.open[bot] == nil {
		w.open[bot] = map[string]way{}
	}
	w.open[bot][name] = held

	return held.opening, nil
}

// has is whether opening is of a way of bot that is open, and the run the way is of.
func (w *ways) has(bot, opening string) (run string, open bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, held := range w.open[bot] {
		if held.opening == opening {
			return held.run, true
		}
	}

	return "", false
}

// runOf is the one run bot's open ways are of, no run's name where they name none, and false where they
// are of several, or some of one and some of none.
func (w *ways) runOf(bot string, now time.Time) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prune(now)
	run, first := "", true
	for _, held := range w.open[bot] {
		if !first && run != held.run {
			return "", false
		}
		run, first = held.run, false
	}

	return run, true
}

// only is bot's one open way, and false where it has none, or more than one.
func (w *ways) only(bot string, now time.Time) (way, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prune(now)
	if len(w.open[bot]) != 1 {
		return way{}, false
	}
	for _, held := range w.open[bot] {
		return held, true
	}

	return way{}, false
}

// end ends bot's way name.
func (w *ways) end(bot, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.open[bot], name)
	if len(w.open[bot]) == 0 {
		delete(w.open, bot)
	}
}

// endAll ends every way of bot.
func (w *ways) endAll(bot string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.open, bot)
}

// endRun ends the ways of bot that are of run, and answers whether one was open.
func (w *ways) endRun(bot, run string, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prune(now)
	ended := false
	for name, held := range w.open[bot] {
		if held.run == run {
			delete(w.open[bot], name)
			ended = true
		}
	}
	if len(w.open[bot]) == 0 {
		delete(w.open, bot)
	}

	return ended
}

// prune drops the ways whose last token has expired. Its caller holds mu.
func (w *ways) prune(now time.Time) {
	for bot, held := range w.open {
		for name, one := range held {
			if !now.Before(one.until) {
				delete(held, name)
			}
		}
		if len(held) == 0 {
			delete(w.open, bot)
		}
	}
}
