package loginrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

const (
	// confinesTimeout is when one look at an engine's confinement is given up. It takes seconds.
	confinesTimeout = 2 * time.Minute
	// confinesTries is how often Claude Code may change while it is looked at.
	confinesTries = 3
)

// confinement is what a look at one installed Claude Code found: err is nil where it kept a session confined.
type confinement struct {
	of  claudeProgram
	err error
}

// answers reports whether it is the engine's own answer, and not that it could not be seen.
func (c *confinement) answers() bool { return c.err == nil || errors.Is(c.err, daemon.ErrNotConfined) }

// turn is held by one at a time, and waited for no longer than the caller's context lasts. The zero turn is
// free.
type turn struct {
	made sync.Once
	free chan struct{}
}

func (t *turn) take(ctx context.Context) (end func(), err error) {
	t.made.Do(func() { t.free = make(chan struct{}, 1) })
	select {
	case t.free <- struct{}{}:
		return func() { <-t.free }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the look at the engine: %w", ctx.Err())
	}
}

// Confines looks at whether the installed Claude Code keeps a confined session from what CONF-1 does, once
// for each: a session as the workspace's adapter runs one goes through it in a sandbox, against a provider
// the adapter makes up, on each way a confined Bot runs. It reaches no provider. No other engine confines.
func (e *Engines) Confines(ctx context.Context, harness string) error {
	if harness != hostworkspace.ClaudeHarness {
		return daemon.ErrNotConfined
	}
	end, err := e.looking.take(ctx)
	if err != nil {
		return err
	}
	defer end()
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, confinesTimeout)
	defer cancel()
	program, err := e.installed(ctx)
	for range confinesTries {
		if err != nil {
			return e.unseen(caller, program, err)
		}
		e.confined.Lock()
		if e.seen != nil && !e.seen.of.is(program) {
			e.seen = nil
		}
		seen := e.seen
		e.confined.Unlock()
		if seen != nil && seen.answers() {
			return seen.err
		}
		found := e.lookAt(ctx)
		var now claudeProgram
		if now, err = e.installed(ctx); err == nil && !program.is(now) {
			// An update came meanwhile, and nobody knows which of the two did what was seen.
			program = now
			continue
		}
		if err == nil {
			err = found
		}
		if err != nil && !errors.Is(err, daemon.ErrNotConfined) {
			return e.unseen(caller, program, err)
		}

		return e.keep(&confinement{of: program, err: err})
	}

	return e.unseen(caller, program, errors.New("Claude Code changed each time it was looked at")) //nolint:staticcheck // the engine's name
}

// unseen keeps that the program could not be looked at, unless there is none or the caller gave up.
func (e *Engines) unseen(caller context.Context, program claudeProgram, err error) error {
	if program.info == nil || caller.Err() != nil {
		return err
	}

	return e.keep(&confinement{of: program, err: err})
}

func (e *Engines) keep(c *confinement) error {
	e.confined.Lock()
	defer e.confined.Unlock()
	e.seen = c

	return c.err
}

// lookAt has the adapter look at the installed Claude Code.
func (e *Engines) lookAt(ctx context.Context) error {
	out, wrong := &hostworkspace.Bounded{Left: maxAnswer}, &hostworkspace.Bounded{Left: maxAnswer}
	exit, err := e.Provider.TryLogin(ctx, hostworkspace.EngineCommand{
		Harness: hostworkspace.ClaudeHarness, Adapter: true, Stdout: out, Stderr: wrong,
		Args: []string{claudeadapter.ConfinementCommand, hostworkspace.Profiles[hostworkspace.ClaudeHarness].Account.File},
	}, nil)
	if err != nil {
		return err
	}
	var answer claudeadapter.Confinement
	if exit != 0 || json.Unmarshal(out.Bytes(), &answer) != nil || answer.Found == nil {
		return fmt.Errorf("its confinement could not be seen: %s", strings.TrimSpace(wrong.String()))
	}
	if len(answer.Found) > 0 {
		return fmt.Errorf("%w: %s", daemon.ErrNotConfined, strings.Join(answer.Found, "; "))
	}

	return nil
}

// Confined is what the last look found of the Claude Code installed now, by its file alone.
func (e *Engines) Confined(harness string) (err error, looked bool) { //nolint:revive // as daemon.LoginEngine has it
	if harness != hostworkspace.ClaudeHarness {
		return daemon.ErrNotConfined, true
	}
	program, err := e.claudeFile()
	if err != nil {
		return err, true
	}

	return e.confinedFile(program.file, program.info)
}

func (e *Engines) confinedFile(file string, info os.FileInfo) (err error, looked bool) { //nolint:revive // as Confined
	e.confined.Lock()
	defer e.confined.Unlock()
	if e.seen == nil || !e.seen.of.isFile(file, info) {
		return nil, false
	}

	return e.seen.err, true
}

// AdmitConfined answers why no confined Bot's workspace starts on the Claude Code of file: another than the
// last one looked at, or one that did not keep a session confined.
func (e *Engines) AdmitConfined(file string) error {
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	err, looked := e.confinedFile(file, info)
	if !looked {
		return errors.New("the engine was not yet looked at for whether it keeps a bot confined")
	}

	return err
}
