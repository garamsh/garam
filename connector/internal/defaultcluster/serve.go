package defaultcluster

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"time"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

// errForgotten ends the loop of an instance the service stopped
// holding.
var errForgotten = errorx.New(errorx.KindCanceled,
	"defaultcluster: the instance is no longer held")

// serve starts serving one registered instance in a loop of its own.
func (s *service) serve(ctx context.Context, grn string) {
	ctx, stop := context.WithCancel(ctx)
	s.mu.Lock()
	if previous := s.running[grn]; previous != nil {
		previous()
	}
	s.running[grn] = stop
	s.mu.Unlock()
	s.serving.Add(1)
	go func() {
		defer s.serving.Done()
		defer stop()
		err := s.instance(ctx, grn)
		switch {
		case ctx.Err() != nil, errors.Is(err, errForgotten):
		case errors.Is(err, ErrInstanceDropped):
			s.cfg.Log.Warn("garam withdrew the instance's key; the "+
				"instance is dropped and the others go on",
				"instance", grn)
			s.forget(context.WithoutCancel(ctx), grn, true)
		default:
			s.cfg.Log.Error("the instance is no longer served",
				"instance", grn, "error", err)
		}
	}()
}

// instance serves one instance until ctx ends or garam withdraws its
// key.
func (s *service) instance(ctx context.Context, grn string) error {
	held, err := s.newIdentity(ctx, grn)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	rotated := make(chan error, 1)
	go func() { rotated <- held.Run(ctx) }()
	r := &reader{s: s, grn: grn, id: held}
	err = r.run(ctx)
	stop()
	// Run returns only once its context ends; anything else it returns
	// is a loss of rotation for this instance alone, which is logged.
	if ended := <-rotated; ended != nil && !errors.Is(ended, context.Canceled) {
		s.cfg.Log.Error("the instance's key rotation stopped",
			"instance", grn, "error", ended)
	}
	return err
}

// reader is the loop of one instance: it reads the declarations after
// the instance's cursor and reports.
type reader struct {
	s   *service
	grn string
	id  identity.Service

	// seen holds the ids a full read has named so far, and is nil
	// outside a full read.
	seen map[string]bool
	// next is the cursor the next poll asks after; it differs from the
	// kept one while a full read is under way.
	next    string
	started bool

	sent   []byte
	sentAt time.Time
}

func (r *reader) run(ctx context.Context) error {
	var backoff time.Duration
	for {
		err := r.poll(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			backoff = 0
			continue
		}
		if errors.Is(err, errForgotten) {
			return err
		}
		if errors.Is(err, identity.ErrClientRevoked) ||
			errors.Is(err, identity.ErrNotRegistered) {
			return ErrInstanceDropped
		}
		backoff = min(max(2*backoff, firstBackoff), lastBackoff)
		wait := backoff
		var throttled *identity.ThrottledError
		if errors.As(err, &throttled) {
			wait = max(throttled.After, backoff)
		}
		r.s.cfg.Log.Warn("the instance's declarations were not read",
			"instance", r.grn, "error", err, "retry_in", wait)
		if err := r.s.cfg.Sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// poll reads one page, applies it, keeps it and reports.
func (r *reader) poll(ctx context.Context) error {
	s := r.s
	instance, outcomes, cursor, held := r.view()
	if !held {
		return errForgotten
	}
	if !r.started {
		r.next, r.started = cursor, true
		if cursor == "" {
			r.seen = map[string]bool{}
		}
	}
	token, err := r.id.Token(ctx)
	if err != nil {
		return err
	}
	page, err := s.cfg.Garam.Declarations(ctx, token, r.next, pollWait)
	switch {
	case errors.Is(err, declaration.ErrCursorExpired):
		s.cfg.Log.Info("the cursor expired; reading the full set",
			"instance", r.grn)
		r.next, r.seen = "", map[string]bool{}
		return r.keepCursor(ctx, "")
	case errors.Is(err, identity.ErrUnauthorized):
		r.id.Invalidate(token)
		return err
	case err != nil:
		return err
	}
	outcomes = maps.Clone(outcomes)
	for _, change := range page.Changes {
		if err := r.carry(ctx, instance, change, outcomes); err != nil {
			return err
		}
	}
	if r.seen != nil && !page.More {
		for id := range outcomes {
			if r.seen[id] {
				continue
			}
			if err := s.cfg.Applier.Delete(ctx, instance, id); err != nil {
				return errorx.Wrap(err, "take back a declaration")
			}
			delete(outcomes, id)
		}
		r.seen = nil
	}
	r.next = page.Cursor
	kept := cursor
	if r.seen == nil {
		kept = page.Cursor
	}
	if err := r.keep(ctx, kept, outcomes); err != nil {
		return err
	}
	return r.report(ctx, instance, outcomes)
}

// carry hands one change to the applier and records what came of it.
func (r *reader) carry(ctx context.Context, instance Instance,
	change declaration.Change, outcomes map[string]declaration.Outcome) error {
	switch change.Op {
	case declaration.OpDelete:
		if err := r.s.cfg.Applier.Delete(ctx, instance, change.ID); err != nil {
			return errorx.Wrap(err, "take back a declaration")
		}
		delete(outcomes, change.ID)
	case declaration.OpApply:
		outcome, err := r.s.cfg.Applier.Apply(ctx, instance, change)
		if err != nil {
			return errorx.Wrap(err, "apply a declaration")
		}
		outcomes[change.ID] = outcome
		if r.seen != nil {
			r.seen[change.ID] = true
		}
	}
	return nil
}

// view answers what is kept of the instance.
func (r *reader) view() (Instance, map[string]declaration.Outcome, string, bool) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	held := r.s.state.Held[r.grn]
	if held == nil {
		return Instance{}, nil, "", false
	}
	return Instance{GRN: r.grn, Org: held.Org}, held.Outcomes, held.Cursor, true
}

// keepCursor keeps only the cursor.
func (r *reader) keepCursor(ctx context.Context, cursor string) error {
	_, outcomes, _, _ := r.view()
	return r.keep(ctx, cursor, outcomes)
}

// keep stores the instance's cursor and outcomes.
func (r *reader) keep(ctx context.Context, cursor string,
	outcomes map[string]declaration.Outcome) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	held := r.s.state.Held[r.grn]
	if held == nil {
		return errorx.New(errorx.KindFailedPrecondition,
			"the default instance is not held")
	}
	// A poll that changed nothing writes nothing: a save is a sync of
	// the whole file.
	if held.Cursor == cursor && maps.Equal(held.Outcomes, outcomes) {
		return nil
	}
	held.Cursor, held.Outcomes = cursor, outcomes
	return errorx.Wrap(r.s.saveLocked(ctx), "keep the instance's cursor")
}

// report sends the instance's whole view when it changed, and again
// when it has stood for resend.
func (r *reader) report(ctx context.Context, instance Instance,
	outcomes map[string]declaration.Outcome) error {
	s := r.s
	_, _, registered := r.id.Registration()
	if !registered {
		return nil
	}
	observed, err := s.cfg.Applier.Observe(ctx, instance)
	if err != nil {
		return errorx.Wrap(err, "observe the instance "+instance.GRN)
	}
	unstamped, err := compose(s.cfg.Version, time.Time{}, outcomes, observed)
	if err != nil {
		return err
	}
	now := s.cfg.Now()
	if bytes.Equal(unstamped, r.sent) && now.Sub(r.sentAt) < resend {
		return nil
	}
	encoded, err := compose(s.cfg.Version, now.UTC(), outcomes, observed)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		token, err := r.id.Token(ctx)
		if err != nil {
			return err
		}
		err = s.cfg.Garam.Report(ctx, token, encoded)
		if errors.Is(err, identity.ErrUnauthorized) && attempt == 0 {
			r.id.Invalidate(token)
			continue
		}
		if err != nil {
			return errorx.Wrap(err, "report the instance "+instance.GRN)
		}
		break
	}
	r.sent, r.sentAt = unstamped, now
	return nil
}
