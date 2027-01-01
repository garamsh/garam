package enginechange_test

import (
	"fmt"
	"time"
)

const (
	// lease is how long garam gives a turn to the process it handed it to, and handOuts how often it hands one
	// out (garam ADR 0486).
	lease    = 30 * time.Second
	handOuts = 3
)

// turn is a person's turn at garam, or work that starts by itself.
type turn struct {
	name string
	// itself is whether it is work that starts by itself, which garam never hands out again once it has begun.
	itself bool
	from   time.Time

	outs     int
	until    time.Time
	run      string
	begun    bool
	answered int
	// acked is whether the poll after it acknowledged it, as it does one whose answer garam did not take.
	acked   bool
	answers map[string]bool
	// today is whether a change between two engines that are no body came before its answer. Such a change waits
	// for nothing, and may have it done twice, as without this domain.
	today bool
}

// garam hands out turns as its server does: the oldest first, one until it is answered, again once its lease is
// over, and each time under a new run.
type garam struct {
	turns []*turn
	// deafFrom and deafTo are when it takes no answer.
	deafFrom, deafTo time.Time
}

// poll acknowledges the turn done, nil for none, and hands out the oldest there is at now, and none where none is.
func (g *garam) poll(now time.Time, done *turn) *turn {
	if done != nil {
		done.acked = true
	}
	for _, t := range g.turns {
		if t.from.After(now) || t.answered > 0 || t.acked || t.begun || t.outs == handOuts || t.until.After(now) {
			continue
		}
		t.outs++
		t.until = now.Add(lease)
		t.run = fmt.Sprintf("%s/%d", t.name, t.outs)

		return t
	}

	return nil
}

// answer takes the answer of a turn, and answers whether it did.
func (g *garam) answer(now time.Time, t *turn, text string) bool {
	if !now.Before(g.deafFrom) && now.Before(g.deafTo) {
		return false
	}
	if t.answered == 0 {
		t.answered = 1
	}
	t.answers[text] = true

	return true
}
