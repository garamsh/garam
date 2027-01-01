package workspaceaccess

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

// engineRetry is how long a process is told to wait that is refused until its Bot's engine has changed.
const engineRetry = 2 * time.Second

// Engines is where bodies are on (bot ADR 0153): a Bot is served the engine of the Pod that calls, which changes
// to or from the body between two runs alone.
type Engines struct {
	Change EngineChange
	// Bodies is the place of the Bots whose engine is the body, and Computers the one that makes their
	// workspaces. The two hold the same workspaces, under the same names.
	Bodies, Computers string
	// Status takes what the bodies' place says of each Bot's body. Nil, it is written nowhere.
	Status BodyStatusWriter
}

// BodyStatusWriter writes whether a Bot's body runs, and why not, to the Bot's status. A nil status is of a
// Bot that declares no body, whose word of one is taken off.
type BodyStatusWriter interface {
	WriteBody(ctx context.Context, bot Bot, uid string, status *workspace.Status) error
}

// EngineChange keeps each Bot's runs, and says when its engine may change. enginechange.Service is one.
type EngineChange interface {
	Called(ctx context.Context, call enginechange.Call) error
	Open(ctx context.Context, call enginechange.Call, way, run string) error
	Ended(ctx context.Context, call enginechange.Call, way string) error
	Loose(ctx context.Context, call enginechange.Call) error
	Settle(ctx context.Context, pass enginechange.Pass) error
	Engine(ctx context.Context, workspaceName string) (string, error)
}

// check refuses Engines whose places are none of places.
func (e *Engines) check(places map[string]Place) error {
	if e == nil {
		return nil
	}
	_, bodies := places[e.Bodies]
	_, computers := places[e.Computers]
	if e.Change == nil || !bodies || !computers || e.Bodies == e.Computers {
		return fmt.Errorf("bodies need their change of engine, and two of Places: %q and %q", e.Bodies, e.Computers)
	}

	return nil
}

// isBodies is whether provider is the bodies' place, whose workspaces are another's too.
func (e *Engines) isBodies(provider string) bool { return e != nil && provider == e.Bodies }

// isComputers is whether provider's workspaces are the bodies' too.
func (e *Engines) isComputers(provider string) bool { return e != nil && provider == e.Computers }

// keeps is whether the runs of the workspaces at provider are kept.
func (e *Engines) keeps(provider string) bool { return e.isBodies(provider) || e.isComputers(provider) }

// onEngine has c served the engine its Pod runs on where bodies are on. A Pod that names none is of a manager that
// did not write one: it runs on what its Bot declares, unless that is the body.
func (s *service) onEngine(c caller) (caller, error) {
	if s.cfg.Engines == nil {
		return c, nil
	}
	c.wanted = c.declared.Harness
	switch {
	case c.engine != "":
		c.declared.Harness = c.engine
	case c.wanted == enginechange.Body:
		return c, waitFor("the Pod names no engine")
	}

	return c, nil
}

// waitFor refuses a call until what reason says has changed.
func waitFor(reason string) error {
	return RetryError{Wait: engineRetry, Err: fmt.Errorf("%w: %s", errWaitingForGateway, reason)}
}

// waited is err, and for a call that is not served until the Bot's engine has changed, one that says to ask again.
func waited(err error) error {
	if errors.Is(err, enginechange.ErrWait) {
		return waitFor(err.Error())
	}

	return err
}

// engineCall is the call of c on the workspace at t, as the change of engines takes it.
func engineCall(c caller, t target) enginechange.Call {
	return enginechange.Call{
		Workspace: string(t.name), Bot: engineBot(c.bot, c.declared.UID),
		Process: c.instance.pod + "/" + c.instance.container, Engine: c.declared.Harness, Declared: c.wanted,
	}
}

func engineBot(bot Bot, uid string) enginechange.Bot {
	return enginechange.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: uid}
}

// withWay refuses an answer of tools without one of a way where bodies are on: a run that opens none could not be
// told to have ended (bot ADR 0153 decision 15).
func (s *service) withWay(tools []PlaceTool) error {
	if s.cfg.Engines == nil || slices.ContainsFunc(tools, func(t PlaceTool) bool { return t.Controller }) {
		return nil
	}

	return waitFor("the place's own tools of the Bot are not known yet")
}

// mayOpen takes note of the way that c opens at t, and refuses it where the Bot's engine changes first.
func (s *service) mayOpen(ctx context.Context, c caller, t target, way, run string) error {
	if !s.cfg.Engines.keeps(t.provider) {
		return nil
	}

	return waited(s.cfg.Engines.Change.Open(ctx, engineCall(c, t), way, run))
}

// loosened takes note of files that hold a token of a tool of a way, which a process writes with no way in hand
// where its adapter does not say when a run has ended.
func (s *service) loosened(ctx context.Context, c caller, t target, files []access.File) error {
	if !s.cfg.Engines.keeps(t.provider) || t.place.Controllers == nil {
		return nil
	}
	reserved := t.place.Controllers.Reserved()
	if !slices.ContainsFunc(files, func(f access.File) bool {
		return slices.ContainsFunc(reserved, func(tool string) bool { return f.Path == access.TokenDir+"tools/"+tool+"/token" })
	}) {
		return nil
	}

	return waited(s.cfg.Engines.Change.Loose(ctx, engineCall(c, t)))
}

// syncEngines has each served Bot's change of engine go on without a call of its process. What cannot be read or
// written is left for the next pass, which begins after the last workspace this one came to, so that none waits for
// ever behind slow ones.
func (s *service) syncEngines(ctx context.Context) {
	all, err := s.cfg.Places[s.cfg.Engines.Computers].Provider.List(ctx)
	if err != nil {
		s.cfg.Log.Warn("the pass over the Bots' engines cannot list the workspaces", "error", err)
		return
	}
	slices.SortFunc(all, func(a, b workspace.Workspace) int { return cmp.Compare(a.Name, b.Name) })
	first := 0
	for first < len(all) && all[first].Name <= s.settled {
		first++
	}
	s.settled = ""
	for _, ws := range slices.Concat(all[first:], all[:first]) {
		s.syncEngine(ctx, ws)
		if ctx.Err() != nil {
			s.settled = ws.Name
			return
		}
	}
}

// syncEngine is syncEngines for one workspace. Of a Bot with more than one it takes that alone its process works in,
// since the word is the Bot's.
func (s *service) syncEngine(ctx context.Context, ws workspace.Workspace) {
	o, ok := s.ownerOf(ws.Name, ws.Spec.Labels)
	if !ok || !s.stillServed(ctx, o.bot) {
		return
	}
	log := s.cfg.Log.With("namespace", o.bot.Namespace, "bot", o.bot.Name, "attachment", o.attachment)
	declared, exists, err := s.cfg.Bots.Bot(ctx, o.bot)
	if err != nil {
		log.Warn("the pass over the Bots' engines cannot read a Bot", "error", err)
		return
	}
	if !exists || declared.UID != o.uid || declared.NotFromGaram || declared.First != o.attachment {
		return
	}
	err = s.cfg.Engines.Change.Settle(ctx, enginechange.Pass{
		Workspace: string(ws.Name), Bot: engineBot(o.bot, o.uid), Declared: declared.Harness, Word: declared.EngineWord,
		EndWays: func(ctx context.Context) error { return s.endEngine(ctx, o.uid) },
	})
	if err != nil {
		log.Warn("a Bot's change of engine is left for the next pass", "error", err)
	}
	if err := s.syncBody(ctx, o.bot, o.uid, declared.Harness, ws.Name); err != nil {
		log.Warn("the state of a Bot's body is not written", "error", err)
	}
}

// syncBody tells the Bot's status what the bodies' place says of the body beside the workspace name, while the
// Bot declares the body or still runs in it.
func (s *service) syncBody(ctx context.Context, bot Bot, uid, harness string, name workspace.Name) error {
	writer := s.cfg.Engines.Status
	if writer == nil {
		return nil
	}
	if harness != enginechange.Body {
		runs, err := s.cfg.Engines.Change.Engine(ctx, string(name))
		if err != nil {
			return fmt.Errorf("read the engine the Bot runs on: %w", err)
		}
		if runs != enginechange.Body {
			return writer.WriteBody(ctx, bot, uid, nil)
		}
	}
	held, err := s.cfg.Places[s.cfg.Engines.Bodies].Provider.Get(ctx, name)
	if err != nil {
		return fmt.Errorf("read the body: %w", err)
	}

	return writer.WriteBody(ctx, bot, uid, &held.Status)
}

// endEngine has nothing of the engine of the Bot of uid go on by this server, whose further calls are refused by then:
// the calls in hand end, and then its dials and every way of it, by which its writes are taken.
func (s *service) endEngine(ctx context.Context, uid string) error {
	if err := s.calls.wait(ctx, uid); err != nil {
		return err
	}
	s.dials.closeWhere(func(d *dial) bool { return d.botUID == uid })
	for _, provider := range []string{s.cfg.Engines.Bodies, s.cfg.Engines.Computers} {
		if issuer := s.cfg.Places[provider].Controllers; issuer != nil {
			issuer.EndWays(uid)
		}
	}

	return nil
}

// providers are the places but the bodies', whose workspaces another of them holds too.
func (s *service) providers() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(s.cfg.Places)), s.cfg.Engines.isBodies)
}
