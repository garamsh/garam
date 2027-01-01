package bot

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math"
	mathrand "math/rand/v2"
	"net/http"
	"slices"
	"sync/atomic"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// endWayLimit bounds the end of a way that a task's end waits for. One that takes longer is tried
// again beside the next work, and before the next run begins.
const endWayLimit = 5 * time.Second

// reopenSpread is within how long the Bots of a connector that started again ask it for their ways, each at a
// moment of its own.
const reopenSpread = 5 * time.Second

// way is the way of the run in hand: the tokens of the tools the place marks so are of it alone, and
// are taken no more once it has ended (interface 7's WAY-1, WAY-2).
type way struct {
	// turn holds one element while a token file of such a tool is written and while a way is opened or
	// ended, so that no run is left with another's token. The rest but over and lost is its holder's (takeWay).
	turn chan struct{}
	// over is set where the run in hand has ended, and taken by the next holder of turn.
	over atomic.Bool
	// lost is set where the connector may hold the way no more, and taken by keepWay.
	lost atomic.Bool
	// task is the task of the run in hand, empty between runs, and run garam's name of the run, empty
	// where garam gave none.
	task, run string
	// name is the open way's, empty while none is. It is set before the way is asked for, so that one
	// whose answer was lost is ended too.
	name string
	// barred is whether the connector opens no way for the run in hand, as its controller says that it stands no
	// more, and refused is closed then. mu of the Workspace guards refused.
	barred  bool
	refused chan struct{}
	// written is whether the workspace holds its tokens for the run in hand.
	written bool
	// due is when its tokens are written again.
	due time.Time
	// cleared is whether the ways of a process before this one are ended, and owed whether a run has ended
	// that may have been one of theirs.
	cleared, owed bool
	// loose is whether the tokens written are of no way, for an adapter that does not say when a run's
	// processes have ended.
	loose bool
	// issued are the tokens last written of the way.
	issued []string
	// changed wakes keepWay.
	changed chan struct{}
}

// wayTools are the tools of space that are reached by a run's way.
func wayTools(space access.Workspace) []access.Tool {
	return slices.DeleteFunc(slices.Clone(space.Tools), func(t access.Tool) bool { return !t.Way })
}

// takeWay waits for the way's turn, until ctx ends, and answers what gives it back.
func (w *Workspace) takeWay(ctx context.Context) (func(), error) {
	select {
	case w.way.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if w.way.over.Swap(false) {
		w.way.task, w.way.run, w.way.owed = "", "", true
	}

	return func() { <-w.way.turn }, nil
}

// BeginRun implements AdapterPlace.
func (w *Workspace) BeginRun(ctx context.Context, task, run string, ends bool) error {
	done, err := w.takeWay(ctx)
	if err != nil {
		return err
	}
	defer done()
	space, _ := w.Session()
	if !ends {
		return w.loosen(ctx, space)
	}
	w.way.loose = false
	if w.way.task != task || w.way.run != run {
		w.way.task, w.way.run, w.way.written = task, run, false
		w.bar(false)
	}
	if !w.way.written && !w.way.barred {
		if err := w.followAnew(ctx, space); err != nil {
			return err
		}
	}
	if w.way.barred {
		return ErrRunOver
	}

	return nil
}

// bar notes whether the connector opens no way for the run in hand. Its caller holds turn.
func (w *Workspace) bar(barred bool) {
	w.way.barred = barred
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case !barred:
		w.allow()
	case !w.way.over.Load():
		close(w.way.refused)
	}
}

// allow has RunOver say nothing. Its caller holds mu.
func (w *Workspace) allow() {
	select {
	case <-w.way.refused:
		w.way.refused = make(chan struct{})
	default:
	}
}

// RunOver implements AdapterPlace.
func (w *Workspace) RunOver() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.way.refused
}

// EndRun implements AdapterPlace.
func (w *Workspace) EndRun(ctx context.Context) {
	w.way.over.Store(true)
	w.mu.Lock()
	w.allow()
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, endWayLimit)
	defer cancel()
	done, err := w.takeWay(ctx)
	if err == nil {
		defer done()
		err = w.endOver(ctx)
	}
	if err != nil {
		// keepWay ends it, and reports why it cannot.
		w.wakeWay()
	}
}

// Redialled implements AdapterPlace: the open way's tokens are asked for again soon, which opens it anew at a
// connector that started again and keeps it open at any other.
func (w *Workspace) Redialled() {
	w.way.lost.Store(true)
	w.wakeWay()
}

// endOver ends the way where no run is in hand, and after a run that a process before this one may have
// given, that one's. Its caller holds turn.
func (w *Workspace) endOver(ctx context.Context) error {
	space, _ := w.Session()
	if w.way.task != "" || w.way.name == "" && (w.way.cleared || !w.way.owed || len(wayTools(space)) == 0) {
		return nil
	}

	return w.endWay(ctx, space)
}

// loosen has the tools of a way reached by tokens of none, as before release 0.20.0 of interface 7.
func (w *Workspace) loosen(ctx context.Context, space access.Workspace) error {
	if w.way.loose || len(wayTools(space)) == 0 {
		return nil
	}
	tokens, err := w.sessionTokens(ctx, space.Tools)
	if err != nil {
		return err
	}
	if _, err := w.writeWay(ctx, space, tokens.Tools); err != nil {
		return err
	}
	w.way.loose = true
	// They live shorter than Run waits, which has written none of them.
	w.Rewrite()

	return nil
}

// openWay opens a way for the run in hand and writes its tokens. Its caller holds turn and has ended
// the way before.
func (w *Workspace) openWay(ctx context.Context, space access.Workspace) error {
	w.way.name = rand.Text()
	// A connector that started again before now held no way of this name to lose.
	w.way.lost.Store(false)

	return w.renewWay(ctx, space)
}

// renewWay writes the open way's tokens anew, and bars the run where it stands no more. Its caller holds turn and has
// not barred it.
func (w *Workspace) renewWay(ctx context.Context, space access.Workspace) error {
	var body []byte
	if w.way.run != "" {
		var err error
		if body, err = json.Marshal(access.WayRequest{Run: w.way.run}); err != nil {
			return err
		}
	}
	answer, _, err := w.call(ctx, http.MethodPut, access.WaysSuffix+"/"+w.way.name, body)
	var refused *refusal7
	if errors.As(err, &refused) && refused.Code == access.CodeRunOver {
		// The name is kept, so that the run's end is told to the connector as any other's.
		w.way.written = false
		w.bar(true)

		return nil
	}
	if err != nil {
		return err
	}
	var tokens access.SessionTokens
	if err := json.Unmarshal(answer, &tokens); err != nil {
		return errors.New("the connector answered no tokens of the way")
	}
	stand, err := w.writeWay(ctx, space, tokens.Tools)
	if err != nil {
		return err
	}
	w.way.written = true
	w.way.due = w.cfg.Now().Add(stand)
	w.wakeWay()

	return nil
}

// writeWay writes the token of tokens of each tool of space that is reached by a way, with its trust,
// and answers how long they stand.
func (w *Workspace) writeWay(ctx context.Context, space access.Workspace, tokens map[string]access.Token) (time.Duration, error) {
	own := map[string]access.Token{}
	var issued []string
	for _, tool := range wayTools(space) {
		token, ok := tokens[tool.Name]
		if !ok {
			return 0, errors.New("the connector answered no token for a tool of the way")
		}
		own[tool.Name] = token
		issued = append(issued, token.Token)
	}
	files, shortest, err := toolFiles(own, space)
	if err != nil {
		return 0, err
	}
	w.mu.Lock()
	w.way.issued = issued
	w.mu.Unlock()
	for _, batch := range writes(files) {
		if err := w.put(ctx, batch); err != nil {
			return 0, err
		}
	}

	return renewal(min(shortest, math.MaxInt32)), nil
}

// endWay ends the open way, and at first every way of a process before this one. A place that marks no
// tool of a way any more and knows no such call holds none. Its caller holds turn.
func (w *Workspace) endWay(ctx context.Context, space access.Workspace) error {
	suffix := access.WaysSuffix
	if w.way.cleared {
		if w.way.name == "" {
			return nil
		}
		suffix += "/" + w.way.name
	}
	_, _, err := w.call(ctx, http.MethodDelete, suffix, nil)
	var refused *refusal7
	none := errors.As(err, &refused) && refused.Status == http.StatusNotFound && len(wayTools(space)) == 0
	if err != nil && !none {
		return err
	}
	w.way.cleared, w.way.owed, w.way.name, w.way.written = true, false, "", false

	return nil
}

func (w *Workspace) wakeWay() {
	select {
	case w.way.changed <- struct{}{}:
	default:
	}
}

// keepWay writes the open way's tokens anew while its run goes on, and ends one whose end at the
// run's failed, until ctx ends.
func (w *Workspace) keepWay(ctx context.Context, report func(error)) {
	retry := backoff{}
	for ctx.Err() == nil {
		wait, err := w.wayTurn(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			report(err)
			wait = retry.next(err)
		default:
			retry.reset()
		}
		if wait == 0 {
			select {
			case <-ctx.Done():
			case <-w.way.changed:
			}
			continue
		}
		if _, err := sleepUntil(ctx, w.cfg.Sleep, wait, w.way.changed); err != nil {
			return
		}
	}
}

// wayTurn does what the open way is due, and answers how long until it is due more, 0 where it is due
// nothing.
func (w *Workspace) wayTurn(ctx context.Context) (time.Duration, error) {
	done, err := w.takeWay(ctx)
	if err != nil {
		return 0, err
	}
	defer done()
	if w.way.task == "" {
		return 0, w.endOver(ctx)
	}
	lost := w.way.lost.Swap(false)
	if w.way.name == "" {
		return 0, nil
	}
	if soon := w.cfg.Now().Add(mathrand.N(reopenSpread)); lost && soon.Before(w.way.due) {
		w.way.due = soon
	}
	if !w.way.written || !w.cfg.Now().Before(w.way.due) {
		space, _ := w.Session()
		if err := w.followWay(ctx, space); err != nil {
			return 0, err
		}
	}
	if w.way.name == "" || w.way.barred {
		// The place serves no tool of a way now, or none for this run. The session's next write opens one once
		// it does.
		return 0, nil
	}

	return max(w.way.due.Sub(w.cfg.Now()), time.Millisecond), nil
}

// followWay writes the tokens of the run in hand's way with the session's, opening one where the place
// serves a tool of a way since the run began. Its caller holds turn.
func (w *Workspace) followWay(ctx context.Context, space access.Workspace) error {
	if w.way.loose || w.way.task == "" || w.way.barred {
		return nil
	}
	if w.way.written && len(wayTools(space)) > 0 {
		return w.renewWay(ctx, space)
	}

	return w.followAnew(ctx, space)
}

// followAnew ends the way before and opens one for the run in hand, where space has a tool of a way.
// Its caller holds turn.
func (w *Workspace) followAnew(ctx context.Context, space access.Workspace) error {
	served := len(wayTools(space)) > 0
	if !served && w.way.name == "" {
		return nil
	}
	if err := w.endWay(ctx, space); err != nil || !served {
		return err
	}

	return w.openWay(ctx, space)
}
