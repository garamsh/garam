package enginechange_test

import (
	"errors"
	"fmt"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

const (
	// working is how many seconds a turn takes its engine, and renewing how often its way is kept open meanwhile.
	working  = 8
	renewing = 3
	// answers is how often it posts an answer that garam does not take.
	answers = 3
)

var (
	// errGone unwinds a process that was killed.
	errGone = errors.New("the process is gone")
	errAway = errors.New("the connector is away")
)

// live is the bot's program as internal/bot runs it: it polls garam, ends the ways of before, opens one for the run
// and asks again until it has it, gives the turn to the engine, answers it, and ends the way. Its next poll
// acknowledges the turn, also one whose answer garam did not take.
func (w *world) live(p *process, yield func(struct{}) bool) {
	defer func() {
		if r := recover(); r != nil && r != errGone { //nolint:errorlint // it is the very value
			panic(r)
		}
	}()
	name := p.id
	check := func() {
		if p.id == "" {
			panic(errGone)
		}
	}
	wait := func(seconds int) {
		for range seconds {
			if !yield(struct{}{}) {
				panic(errGone)
			}
			check()
		}
	}
	do := func(step func()) {
		before := w.in
		w.in = theProcess
		w.pass()
		if p.id != "" {
			step()
			w.pass()
		}
		w.in = before
		check()
		wait(1)
	}
	ask := func(what func(enginechange.Call) error) error {
		err := errAway
		do(func() {
			w.as(theConnector, func() {
				call := enginechange.Call{
					Workspace: workspace, Bot: w.asked(), Process: name, Engine: p.engine, Declared: w.declared,
				}
				answer := w.connector.Called(w.ctx, call)
				if answer == nil {
					answer = what(call)
				}
				err = answer
			})
		})

		return err
	}
	open := func(way, run string) error {
		return ask(func(call enginechange.Call) error { return w.connector.Open(w.ctx, call, way, run) })
	}
	for ask(func(enginechange.Call) error { return nil }) != nil {
		wait(1)
	}
	cleared, way, ways := false, "", 0
	// done is the turn the next poll acknowledges.
	var done *turn
	end := func() error {
		if cleared && way == "" {
			return nil
		}
		ending := way
		if !cleared {
			ending = ""
		}
		err := ask(func(call enginechange.Call) error { return w.connector.Ended(w.ctx, call, ending) })
		if err == nil {
			cleared, way = true, ""
		}

		return err
	}
	for {
		t := w.garam.poll(w.now, done)
		done = nil
		if t == nil {
			wait(1)
			continue
		}
		do(func() {})
		run := t.run
		if w.plan.nameless {
			run = ""
		}
		for {
			err := end()
			if err == nil {
				ways++
				way = fmt.Sprintf("%s-way-%d", name, ways)
				err = open(way, run)
			}
			if err == nil {
				break
			}
			wait(1)
		}
		p.running = t
		if t.itself {
			do(func() { t.begun = true })
		}
		session := w.sessions[p.engine]
		if session == nil {
			session = map[string]string{}
			w.sessions[p.engine] = session
		}
		if session[t.name] == "" {
			do(func() {
				w.done[t.name]++
				session[t.name] = fmt.Sprintf("answer %d of %s", w.done[t.name], p.engine)
			})
			for range working / renewing {
				wait(renewing - 1)
				assert.NotErrorIs(w.t, open(way, run), enginechange.ErrWait, "a way in hand was refused")
			}
		}
		for range answers {
			taken := false
			do(func() { taken = w.garam.answer(w.now, t, session[t.name]) })
			if taken {
				break
			}
		}
		done = t
		p.running = nil
		if err := end(); err != nil {
			continue
		}
	}
}
