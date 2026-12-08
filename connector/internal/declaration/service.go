package declaration

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// longWait is how long a poll is held (DECL-3).
	longWait = 50 * time.Second
	// shortWait is how long one is held while a declaration waits to
	// be carried out.
	shortWait = 5 * time.Second
	// unregistered is how often an unregistered connector looks again.
	unregistered = 2 * time.Second
	// firstBackoff and lastBackoff are T-6's wait.
	firstBackoff = time.Second
	lastBackoff  = time.Minute
)

// Service follows the declarations of the record the connector is
// registered as.
type Service interface {
	// Step reads one page of the feed and carries what is owed into
	// the place.
	Step(ctx context.Context) error
	// Run steps until ctx ends, backing off from a failure.
	Run(ctx context.Context) error
	// Outcomes answers each declaration's outcome.
	Outcomes() Outcomes
	// Orphaned answers the identifiers of the record's objects that no
	// declaration received names (DECL-13), sorted.
	Orphaned() []string
	// Snapshot answers Outcomes and Orphaned as of one pass.
	Snapshot() (Outcomes, []string)
	// Applied answers the declaration the Bot of namespace and name was
	// applied from under the record registered now, and the Stamp the
	// place answered to that write. It answers false for a Bot deleted,
	// orphaned, refused or not written by this Service.
	Applied(namespace, name string) (declarationID, stamp string,
		ok bool)
}

// Config is what a Service is built from. Feed, Identity and Place are
// required. Binder may be nil.
type Config struct {
	Feed     Feed
	Identity Identity
	Place    Place
	Binder   Binder
	Log      *slog.Logger
	Sleep    func(ctx context.Context, d time.Duration) error
	// Wait bounds how long a poll is held; nil means DECL-3's.
	Wait *time.Duration
}

// view is what has been received under one registration. It is kept in
// memory alone: a restart reads the full set again.
type view struct {
	registration uint64
	record       string
	cursor       string
	// full gathers a full set until its last page (DECL-5), and is nil
	// while changes are followed.
	full map[string]desired
	// complete is set once a full set was read.
	complete bool
	live     map[string]desired
	// deleted holds each tombstone not carried out yet.
	deleted map[string]bool
	// announced is set once other records' objects were logged.
	announced bool
	// waiting is set while something can come right with no change of
	// the feed, so it is looked at again soon.
	waiting bool
	// unbound is set while the place holds no garam binding.
	unbound bool
}

type service struct {
	cfg  Config
	view *view

	// mu guards what is read from other goroutines.
	mu       sync.Mutex
	outcomes Outcomes
	orphaned []string
	bots     map[target]appliedBot
	// record is the one bots was applied under.
	record string
	// written holds the Stamp the place answered to each Bot this
	// Service wrote. Only Step touches it.
	written map[target]string
	// ensured is set once the binding was kept for the registration
	// held now, so an idle place does not read it on every pass.
	ensured bool
	// dropped is set once the binding and this connector's objects were
	// removed for a registration that is gone, so an unregistered
	// connector does not remove them on every pass.
	dropped bool
}

// NewService returns a Service over cfg. Step and Run are not safe for
// concurrent use; Outcomes, Orphaned and Applied are.
func NewService(cfg Config) Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Sleep == nil {
		cfg.Sleep = func(ctx context.Context, d time.Duration) error {
			select {
			case <-time.After(d):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return &service{cfg: cfg}
}

func (s *service) Run(ctx context.Context) error {
	var backoff time.Duration
	for {
		err := s.Step(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var wait time.Duration
		var asked retryAfter
		switch {
		case err == nil:
			backoff = 0
			continue
		case errors.Is(err, identity.ErrNotRegistered):
			backoff, wait = 0, unregistered
		default:
			backoff = min(max(2*backoff, firstBackoff), lastBackoff)
			wait = backoff
			if errors.As(err, &asked) {
				wait = asked.RetryAfter()
			}
			s.cfg.Log.Warn("the declarations were not followed",
				"error", err, "retry_in", wait)
		}
		if err := s.cfg.Sleep(ctx, wait); err != nil {
			return err
		}
	}
}

func (s *service) Step(ctx context.Context) error {
	record, registration, ok := s.cfg.Identity.Registration()
	if !ok {
		return s.dropOnce(ctx)
	}
	s.dropped = false
	switch {
	case s.view == nil || s.view.record != record.GRN:
		s.reset(record.GRN, registration)
		s.ensured = false
	case s.view.registration != registration:
		// The same record again: only the full set is read again.
		s.view.registration = registration
		s.view.cursor, s.view.full = "", nil
		s.ensured = false
	}
	v := s.view
	page, err := s.poll(ctx, v)
	// An answer read for a replaced registration is dropped.
	if _, now, _ := s.cfg.Identity.Registration(); now != registration {
		return nil
	}
	// A record whose key garam withdrew takes this connector's binding
	// and objects with it, so the desktop app offers Connect again.
	if errors.Is(err, identity.ErrClientRevoked) {
		dropErr := s.drop(ctx, record.GRN)
		if dropErr == nil {
			s.dropped = true
		}
		return errors.Join(err, dropErr)
	}
	if errors.Is(err, ErrCursorExpired) {
		s.cfg.Log.Info("the cursor expired; reading the full set")
		v.cursor, v.full = "", nil
		return nil
	}
	if err != nil {
		// What was already received is still owed to the place.
		if v.complete && v.waiting {
			err = errors.Join(err, s.reconcile(ctx, v))
		}
		return err
	}
	v.receive(page)
	if v.complete {
		s.withdraw(v.live)
	}
	if !v.complete || v.full != nil {
		return nil
	}
	return s.reconcile(ctx, v)
}

// dropOnce removes this connector's binding and objects once per time
// the identity is not registered, so a place whose record garam no
// longer holds stops answering the desktop app as connected. A
// connector that never registered removes a stale binding left by one
// before it.
func (s *service) dropOnce(ctx context.Context) error {
	if s.dropped {
		return identity.ErrNotRegistered
	}
	if err := s.drop(ctx, s.record); err != nil {
		return errors.Join(identity.ErrNotRegistered, err)
	}
	s.dropped = true
	return identity.ErrNotRegistered
}

// drop deletes the objects record wrote, then the daemon's `garam`
// binding: BIND-4 refuses the binding while an object still names it.
// Another record's objects are left (DECL-14), as are the daemon's own
// files, which no write of this connector's removes.
func (s *service) drop(ctx context.Context, record string) error {
	if s.cfg.Binder == nil {
		return nil
	}
	listed, err := s.cfg.Place.Objects(ctx)
	if err != nil {
		return errorx.Wrap(err, "list the place's objects")
	}
	var errs []error
	for _, object := range listed {
		if object.Owner != string(declared.OwnerGaram) || object.FromFile {
			continue
		}
		if object.Marker == nil || object.Marker.Record != record {
			continue
		}
		if err := s.cfg.Place.Delete(ctx, string(declared.OwnerGaram),
			object.Kind, object.Name, object.Revision); err != nil {
			errs = append(errs, errorx.Wrap(err, "delete an object"))
		}
	}
	if err := s.cfg.Binder.Delete(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// reset forgets what was received. Another record's objects stay in
// the place (DECL-14).
func (s *service) reset(record string, registration uint64) {
	s.view = &view{registration: registration, record: record,
		live: map[string]desired{}, deleted: map[string]bool{}}
	s.publish(Outcomes{Record: record, ByID: map[string]Outcome{}}, nil)
	s.written = nil
	s.keep(record, map[target]appliedBot{})
}

// poll reads one page, exchanging again once on a 401 (AUTH-3).
func (s *service) poll(ctx context.Context, v *view) (Page, error) {
	wait := longWait
	if v.waiting {
		wait = shortWait
	}
	if s.cfg.Wait != nil {
		wait = min(wait, *s.cfg.Wait)
	}
	token, err := s.cfg.Identity.Token(ctx)
	if err != nil {
		return Page{}, err
	}
	page, err := s.cfg.Feed.Declarations(ctx, token, v.cursor, wait)
	if errors.Is(err, identity.ErrUnauthorized) {
		s.cfg.Identity.Invalidate(token)
		if token, err = s.cfg.Identity.Token(ctx); err != nil {
			return Page{}, err
		}
		page, err = s.cfg.Feed.Declarations(ctx, token, v.cursor, wait)
	}
	if err != nil {
		return Page{}, errorx.Wrap(err, "read the declarations")
	}
	return page, nil
}

// receive takes one page into the view and advances the cursor.
func (v *view) receive(page Page) {
	if v.cursor == "" {
		v.full = map[string]desired{}
	}
	for _, change := range page.Changes {
		switch {
		case change.Op == OpDelete:
			v.deleted[change.ID] = true
			delete(v.live, change.ID)
			delete(v.full, change.ID)
		case change.Op == OpApply && v.full != nil:
			v.full[change.ID] = desired{change.Generation, change.Object}
		case change.Op == OpApply:
			v.live[change.ID] = desired{change.Generation, change.Object}
		}
	}
	v.cursor = page.Cursor
	if v.full != nil && !page.More {
		v.live, v.full, v.complete = v.full, nil, true
	}
}

// reconcile carries tombstones and then live declarations into the
// place, and publishes what came of them.
func (s *service) reconcile(ctx context.Context, v *view) error {
	// Whatever stops this short leaves work waiting.
	v.waiting = true
	namespace, err := s.cfg.Place.Namespace(ctx)
	if err != nil {
		return errorx.Wrap(err, "read the place")
	}
	listed, err := s.cfg.Place.Objects(ctx)
	if err != nil {
		return errorx.Wrap(err, "list the place's objects")
	}
	held := map[string]Object{}
	for _, object := range listed {
		held[object.Kind+"/"+object.Name] = object
	}
	s.announce(v, listed)
	waiting := false
	bots := map[target]appliedBot{}
	for _, object := range listed {
		marker := object.Marker
		if marker == nil || marker.Record != v.record || object.FromFile ||
			!v.deleted[marker.ID] {
			continue
		}
		err := s.cfg.Place.Delete(ctx,
			string(declared.OwnerGaram), object.Kind,
			object.Name, object.Revision)
		switch {
		case errors.Is(err, ErrChanged):
			waiting = true
			continue
		case err != nil:
			return errorx.Wrap(err, "delete an object")
		}
		delete(held, object.Kind+"/"+object.Name)
		s.cfg.Log.Info("deleted an undeclared object",
			"kind", object.Kind, "name", object.Name)
	}
	if !waiting {
		clear(v.deleted)
	}
	// The binding is kept once the connector is registered, before
	// any object is written and whether or not one is declared: the
	// app reads it to know this PC is connected, and the daemon keeps
	// it across a restart (DMN-4). One keep is enough until the
	// registration changes.
	if s.cfg.Binder != nil && !s.ensured {
		if err := s.cfg.Binder.Ensure(ctx); err != nil {
			return errorx.Wrap(err, "keep the garam binding")
		}
		s.ensured = true
	}
	outcomes := Outcomes{Record: v.record, ByID: map[string]Outcome{}}
	previous, before := s.Outcomes(), s.appliedBots()
	unbound := false
	for _, id := range slices.Sorted(maps.Keys(v.live)) {
		outcome, err := s.apply(ctx, v.record, namespace, id, v.live[id], held)
		switch {
		case errors.Is(err, ErrUnbound), errors.Is(err, ErrChanged):
			waiting = true
			switch {
			case errors.Is(err, ErrChanged):
				s.cfg.Log.Warn("a declaration waits to be applied",
					"declaration", id, "error", err)
			case !unbound && !v.unbound:
				s.cfg.Log.Warn("declarations wait to be applied",
					"error", err)
			}
			unbound = unbound || errors.Is(err, ErrUnbound)
			// What was applied before stands while its successor waits.
			if last, ok := previous.ByID[id]; ok {
				outcomes.ByID[id] = last
			}
			for at, from := range before {
				if from.id == id {
					bots[at] = from
				}
			}
			continue
		case err != nil:
			return errorx.Wrap(err, "apply a declaration")
		}
		if outcome.Result != Applied {
			// A held name can come free with no change of the feed.
			waiting = waiting || outcome.Result == Conflict
			if previous.ByID[id] != outcome {
				s.cfg.Log.Warn("a declaration was not applied",
					"declaration", id, "outcome", outcome.Result,
					"reason", outcome.Message)
			}
		}
		outcomes.ByID[id] = outcome
		if outcome.Result != Applied {
			continue
		}
		at, err := admit(v.live[id].object)
		if err != nil {
			return errorx.Wrap(err, "read an applied declaration")
		}
		if stamp, mine := s.written[at]; mine {
			bots[at] = appliedBot{id: id, stamp: stamp}
		}
	}
	var orphaned []string
	for _, object := range held {
		if marker := object.Marker; marker != nil &&
			marker.Record == v.record && !v.deleted[marker.ID] {
			if _, live := v.live[marker.ID]; !live {
				orphaned = append(orphaned, marker.ID)
			}
		}
	}
	slices.Sort(orphaned)
	v.waiting, v.unbound = waiting, unbound
	s.publish(outcomes, orphaned)
	s.keep(v.record, bots)
	return nil
}

// announce logs, once for a view, each object another record applied.
// It stays until a person removes it (DECL-14).
func (s *service) announce(v *view, listed []Object) {
	if v.announced {
		return
	}
	v.announced = true
	for _, object := range listed {
		if marker := object.Marker; marker != nil && marker.Record != v.record {
			s.cfg.Log.Warn("an object of another record is left in place",
				"kind", object.Kind, "name", object.Name,
				"record", marker.Record)
		}
	}
}

// apply carries one declaration into the place (DECL-10 to DECL-12),
// and records what it wrote in held.
func (s *service) apply(ctx context.Context, record, namespace, id string,
	declaration desired, held map[string]Object) (Outcome, error) {
	outcome := func(result Result, message string) (Outcome, error) {
		return Outcome{Generation: declaration.generation, Result: result,
			Message: truncate(message)}, nil
	}
	at, err := admit(declaration.object)
	if err != nil {
		return outcome(Invalid, err.Error())
	}
	if at.namespace != namespace {
		return outcome(NamespaceNotWatched,
			"this computer holds the namespace "+namespace+" alone")
	}
	key := at.kind + "/" + at.name
	revision := ""
	if object, exists := held[key]; exists {
		marker := object.Marker
		if object.FromFile || marker == nil || marker.Record != record ||
			marker.ID != id {
			return outcome(Conflict, key+" is held by another object")
		}
		// A Bot this Service did not write as it stands is written
		// again (DECL-10), so that Applied can answer for it.
		stamp, mine := s.written[at]
		stands := at.kind != botKind ||
			marker.Generation > declaration.generation ||
			mine && stamp == object.Stamp
		if marker.Generation >= declaration.generation && stands {
			return Outcome{Generation: marker.Generation, Result: Applied}, nil
		}
		revision = object.Revision
	}
	marker := Marker{Record: record, ID: id, Generation: declaration.generation}
	marked, err := mark(declaration.object, marker)
	var stamp string
	if err == nil {
		stamp, err = s.cfg.Place.Put(ctx, at.kind, at.name, revision, marked)
	}
	switch {
	case errors.Is(err, ErrHeld):
		return outcome(Conflict, err.Error())
	case errors.Is(err, ErrNamespace):
		return outcome(NamespaceNotWatched, err.Error())
	case errors.Is(err, ErrInvalidObject):
		return outcome(Invalid, err.Error())
	case err != nil:
		return Outcome{}, err
	}
	held[key] = Object{Kind: at.kind, Name: at.name, Marker: &marker,
		Stamp: stamp}
	if at.kind == botKind {
		if s.written == nil {
			s.written = map[target]string{}
		}
		s.written[at] = stamp
	}
	s.cfg.Log.Info("applied a declaration", "declaration", id,
		"kind", at.kind, "name", at.name,
		"generation", declaration.generation)
	return outcome(Applied, "")
}

// botKind is interface 1's kind of a bot.
const botKind = "Bot"

// appliedBot is a declared Bot as this Service wrote it.
type appliedBot struct{ id, stamp string }

// keep replaces what Applied answers from.
func (s *service) keep(record string, bots map[target]appliedBot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.record, s.bots = record, bots
}

func (s *service) appliedBots() map[target]appliedBot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.bots)
}

// withdraw stops Applied answering for a declaration no longer live,
// before the place has been brought up to date.
func (s *service) withdraw(live map[string]desired) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.bots, func(_ target, bot appliedBot) bool {
		_, ok := live[bot.id]
		return !ok
	})
}

func (s *service) Applied(namespace, name string) (declarationID,
	stamp string, ok bool) {
	record, _, registered := s.cfg.Identity.Registration()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !registered || record.GRN != s.record {
		return "", "", false
	}
	bot, ok := s.bots[target{kind: botKind, namespace: namespace, name: name}]
	return bot.id, bot.stamp, ok
}

// maxMessage is DeclarationOutcome's bound on a message.
const maxMessage = 1024

func truncate(message string) string {
	if len(message) <= maxMessage {
		return message
	}
	return strings.ToValidUTF8(message[:maxMessage], "")
}

func (s *service) publish(outcomes Outcomes, orphaned []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes, s.orphaned = outcomes, orphaned
}

func (s *service) Outcomes() Outcomes {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Outcomes{Record: s.outcomes.Record, ByID: maps.Clone(s.outcomes.ByID)}
}

func (s *service) Snapshot() (Outcomes, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Outcomes{Record: s.outcomes.Record,
		ByID: maps.Clone(s.outcomes.ByID)}, slices.Clone(s.orphaned)
}

func (s *service) Orphaned() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.orphaned)
}
