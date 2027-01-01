package enginechange_test

import (
	"errors"
	"fmt"
	"maps"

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

// begin tells garam that t has begun where it is work that starts by itself.
func (t *turn) begin(do func(func())) {
	if t.itself {
		do(func() { t.begun = true })
	}
}

// openWay asks the connector for way, which no way of another engine may be beside.
func (w *world) openWay(call enginechange.Call, way, run string) error {
	err := w.connector.Open(w.ctx, call, way, run)
	if err != nil {
		return err
	}
	for other, engine := range w.ways {
		assert.Equal(w.t, call.Engine, engine, "%s opens beside %s of another engine", way, other)
	}
	w.ways[way] = call.Engine

	return nil
}

// hang begins t on an engine that never ends it. One given a run again that it has goes on with it, and does not
// begin it anew.
func (w *world) hang(t *turn, session map[string]string, do func(func())) {
	hung := t.name + " hangs"
	if session[hung] != "" {
		return
	}
	do(func() {
		w.done[t.name]++
		session[hung] = "yes"
	})
}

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
					w.runs = true // as it is acquired
					answer = what(call)
				}
				err = answer
			})
		})

		return err
	}
	open := func(way, run string) error {
		return ask(func(call enginechange.Call) error { return w.openWay(call, way, run) })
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
		err := ask(func(call enginechange.Call) error {
			maps.DeleteFunc(w.ways, func(way, _ string) bool { return ending == "" || way == ending })
			return w.connector.Ended(w.ctx, call, ending)
		})
		if err == nil {
			cleared, way = true, ""
		}

		return err
	}
	for {
		if !w.plan.inRun && w.broken(p) {
			_ = ask(func(enginechange.Call) error { return nil })
			continue
		}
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
		t.begin(do)
		session := w.sessions[p.engine]
		if session == nil {
			session = map[string]string{}
			w.sessions[p.engine] = session
		}
		if w.broken(p) {
			w.hang(t, session, do)
			for {
				_ = open(way, run)
				wait(renewing)
			}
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
		for taken, tries := false, 0; !taken && tries < answers; tries++ {
			do(func() { taken = w.garam.answer(w.now, t, session[t.name]) })
		}
		done = t
		p.running = nil
		if err := end(); err != nil {
			continue
		}
	}
}
