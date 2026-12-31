package toolproxy

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

// ErrTooManyWays is a bot that has as many ways open as it may.
var ErrTooManyWays = errors.New("the bot has too many ways open")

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
	// until is when its last token expires.
	until time.Time
}

// extend opens bot's way name, or keeps it open, until until, and answers its opening.
func (w *ways) extend(bot, name string, now, until time.Time) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prune(now)
	held, ok := w.open[bot][name]
	if !ok {
		if len(w.open[bot]) >= maxWays {
			return "", ErrTooManyWays
		}
		held.opening = rand.Text()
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

// has is whether opening is of a way of bot that is open.
func (w *ways) has(bot, opening string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, held := range w.open[bot] {
		if held.opening == opening {
			return true
		}
	}

	return false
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
