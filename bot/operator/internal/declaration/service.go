package declaration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
)

// resync is how often every held declaration is applied again with no change to wake it, so drift in
// a garam-owned object is reverted at least that often (ADR 0089 decision 2).
const resync = 10 * time.Minute

// Config is what a Service is built from.
type Config struct {
	// BaseURL is the cluster-connection base URL, without a trailing slash (T-3).
	BaseURL string
	// HTTP carries the record's token on every request (AUTH-1): the identity's Connection.Client.
	HTTP *http.Client
	// Record is the GRN of the cluster record the connector is, which its objects' marker names.
	Record string
	// Release is this release's identity, <release-namespace>/<release-name>, which a claim names.
	Release string
	// Namespaces are the watched namespaces.
	Namespaces []string
	// ReportOnly applies nothing and deletes nothing (DECL-15).
	ReportOnly bool
	// Version is the connector's version, which every report names (REP-1).
	Version string
	// TrustPolicyAccess is the right the chart gave the connector on the cluster's TrustPolicy: none,
	// read or write (REP-13). Empty is none.
	TrustPolicyAccess string
	// ServesHub is true where the connector serves hub to every Bot it applied, which the report says
	// (REP-17).
	ServesHub bool
	// RuntimeClass is the RuntimeClass the connector's workspaces run on, whose announced capabilities
	// every report carries (REP-16). Empty is none: the report names none.
	RuntimeClass string
	// Engines answers the engines the connector's place runs (REP-18), nil where it cannot tell. Where unset,
	// no report names any.
	Engines func(ctx context.Context) ([]connection.Engine, error)
	// Usage, where set, hands each report the egress gateway's events the connector took (REP-14).
	Usage   Usage
	Objects Objects
	Log     *slog.Logger
	// Now, Sleep and After default to the clock, a timer and time.After.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
	After func(d time.Duration) <-chan time.Time
}

// Service applies garam's declarations to the watched namespaces, and reports what it found.
type Service interface {
	// Run polls the declarations, applies them and reports, until ctx ends.
	Run(ctx context.Context) error
	// Status answers what the last pass found, and false before the first full set was applied.
	Status() (Status, bool)
	// Names answers what the latest declarations answer called the organization and the record (DECL-20).
	Names() Names
	// Bot answers the Bot this record applied at namespace/name for a declaration still held, and
	// false for any other: one no declaration held names there, one whose declaration moved or was
	// tombstoned, and one another writer made in the place of the object the connector made. What an
	// object's own marker says is not read.
	Bot(namespace, name string) (AppliedBot, bool)
	// BotOf answers, by declaration identifier, the Bot this record applied for a declaration still
	// held, with the namespace and name it stands at, as Bot answers it there, and false for any other
	// identifier: one no declaration held names, one of another kind, and one whose Bot the last pass
	// did not find applied.
	BotOf(declarationID string) (Ref, AppliedBot, bool)
	// Declares is whether a declaration held names a Bot at namespace/name that a pass may yet find
	// applied: one in a claimed namespace that no pass has refused. It is false before the first pass,
	// and where the connector applies nothing (DECL-15).
	Declares(namespace, name string) bool
}

type service struct {
	cfg     Config
	watched map[string]bool
	// wake is signalled when the declarations held change, and passDone when a pass has finished.
	wake     chan struct{}
	passDone chan struct{}

	mu sync.Mutex
	// held are the declarations held, by identifier, and tombstones the ones deleted and not yet
	// carried out. full is set once the first full set was read.
	held       map[string]declared
	tombstones map[string]bool
	full       bool
	status     *Status
	// uids are, by declaration identifier, the UID of the object the connector created for it, or of
	// the one it first found or applied in this process where it created none. bots are the Bots the last pass found applied.
	uids map[string]string
	bots map[Ref]AppliedBot
	// trustPolicy is the organization's trusted signers the latest declarations answer carried, nil where
	// it carried none (DECL-17).
	trustPolicy *connection.TrustPolicySpec
	// names are the latest declarations answer's (DECL-20).
	names Names
}

// NewService returns a Service under cfg.
func NewService(cfg Config) Service {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleep
	}
	if cfg.After == nil {
		cfg.After = time.After
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.TrustPolicyAccess == "" {
		cfg.TrustPolicyAccess = connection.TrustPolicyAccessNone
	}
	watched := make(map[string]bool, len(cfg.Namespaces))
	for _, namespace := range cfg.Namespaces {
		watched[namespace] = true
	}
	return &service{cfg: cfg, watched: watched, wake: make(chan struct{}, 1), passDone: make(chan struct{}, 1),
		held:       map[string]declared{},
		tombstones: map[string]bool{},
		uids:       map[string]string{},
		bots:       map[Ref]AppliedBot{}}
}

func (s *service) Run(ctx context.Context) error {
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error { return s.feed(ctx) })
	group.Go(func() error { return s.passes(ctx) })
	group.Go(func() error { return s.reports(ctx) })
	return group.Wait()
}

func (s *service) Bot(namespace, name string) (AppliedBot, bool) {
	ref := Ref{Kind: kindBot, Namespace: namespace, Name: name}
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.bots[ref]
	if !ok {
		return AppliedBot{}, false
	}
	// A change taken since the pass, a tombstone or a move, ends the Bot's standing at once.
	held, live := s.held[bot.DeclarationID]
	if !live || held.ref != ref {
		return AppliedBot{}, false
	}
	bot.Services = held.services
	return bot, true
}

func (s *service) Declares(namespace, name string) bool {
	ref := Ref{Kind: kindBot, Namespace: namespace, Name: name}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.ReportOnly || s.status == nil || !slices.Contains(s.status.Namespaces, namespace) {
		return false
	}
	for id, d := range s.held {
		// An applied outcome with no Bot is an object the connector did not make, which no later pass takes.
		settled := func(r Result) bool { return r.ID == id && r.Generation == d.generation }
		if d.ref == ref && !slices.ContainsFunc(s.status.Declarations, settled) {
			return true
		}
	}
	return false
}

func (s *service) BotOf(declarationID string) (Ref, AppliedBot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, live := s.held[declarationID]
	if !live || held.ref.Kind != kindBot {
		return Ref{}, AppliedBot{}, false
	}
	bot, ok := s.bots[held.ref]
	if !ok || bot.DeclarationID != declarationID {
		return Ref{}, AppliedBot{}, false
	}
	bot.Services = held.services
	return held.ref, bot, true
}

func (s *service) Status() (Status, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status == nil {
		return Status{}, false
	}
	return *s.status, true
}

func (s *service) Names() Names {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.names
}

// holdNames holds what a declarations answer called the organization and the record.
func (s *service) holdNames(names Names) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = names
}

// declare reads an apply change for the service's record. It logs a class other than the one garam-server
// gives where a person chose none, since the workspace then takes the place's default sizes instead of
// that class's (ADR 0135).
func (s *service) declare(c change) declared {
	d := declare(s.cfg.Record, c)
	for _, at := range slices.Sorted(maps.Keys(d.classes)) {
		class := d.classes[at]
		if class != defaultClass {
			s.cfg.Log.Warn("a declaration names a workspace class, which is not read; its workspace has the place's default sizes",
				"declaration", d.id, "generation", d.generation, "class", bounded(class))
		}
	}
	return d
}

// replace holds a full set in place of everything held. A full set names every live declaration, so
// a tombstone not carried out is dropped with the rest: what it named is reported as an orphan.
func (s *service) replace(full map[string]declared) {
	s.mu.Lock()
	s.held, s.tombstones, s.full = full, map[string]bool{}, true
	s.mu.Unlock()
	s.signal()
}

// take holds the changes after the cursor, in the order they were written (DECL-2).
func (s *service) take(changes []change) {
	if len(changes) == 0 {
		return
	}
	s.mu.Lock()
	for _, c := range changes {
		if held, ok := s.held[c.ID]; ok && held.generation > c.Generation {
			// DECL-10: a lower generation than the one held is never applied.
			continue
		}
		switch c.Op {
		case opApply:
			s.held[c.ID] = s.declare(c)
			delete(s.tombstones, c.ID)
		case opDelete:
			delete(s.held, c.ID)
			s.tombstones[c.ID] = true
		}
	}
	s.mu.Unlock()
	s.signal()
}

func (s *service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// passed tells the reports a pass has finished.
func (s *service) passed() {
	select {
	case s.passDone <- struct{}{}:
	default:
	}
}

// passes runs a pass on every change of the declarations held and of the cluster, and every 10
// minutes, once the first full set was read. A pass that failed is run again after a back-off.
func (s *service) passes(ctx context.Context) error {
	wait := firstBackoff
	var retry <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.wake:
		case <-s.cfg.Objects.Changed():
		case <-s.cfg.After(resync):
		case <-retry:
		}
		retry = nil
		if err := s.pass(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.cfg.Log.Warn("a declarations pass did not finish; running it again", "error", err, "wait", wait)
			retry = s.cfg.After(wait)
			wait = min(2*wait, lastBackoff)
			continue
		}
		wait = firstBackoff
	}
}

// pass reads the cluster, decides, and carries the writes out: input, stages, output.
func (s *service) pass(ctx context.Context) error {
	s.mu.Lock()
	if !s.full {
		s.mu.Unlock()
		return nil
	}
	held, tombstones := maps.Clone(s.held), maps.Clone(s.tombstones)
	s.mu.Unlock()

	observed := s.cfg.Now()
	seen, err := s.read(ctx)
	if err != nil {
		return err
	}
	release := s.definitionsRelease(ctx)
	trustPolicy := s.trustPolicyOf(ctx)
	routes := s.routesOf(ctx)
	capabilities := s.capabilitiesOf(ctx)
	engines := s.enginesOf(ctx)
	decided := decide(s.cfg.Record, s.cfg.ReportOnly, s.watched, held, tombstones, seen)
	var failed []error
	for _, w := range decided.writes {
		if err := s.carry(ctx, w, decided.results); err != nil {
			failed = append(failed, err)
		}
	}
	s.mu.Lock()
	for _, id := range decided.buried {
		delete(s.tombstones, id)
	}
	s.bots = s.appliedBots(held, decided.results, seen.objects)
	results := make([]Result, 0, len(decided.results))
	for _, id := range sortedKeys(decided.results) {
		results = append(results, decided.results[id])
	}
	s.status = &Status{ObservedAt: observed, ReportOnly: s.cfg.ReportOnly, Namespaces: decided.claimed,
		ClaimedElsewhere: decided.elsewhere, Declarations: results, Orphans: decided.orphans,
		Objects: decided.objects, DefinitionsRelease: release, TrustPolicyAccess: s.cfg.TrustPolicyAccess,
		TrustPolicy: trustPolicy, Routes: routes, Capabilities: capabilities,
		Engines: engines}
	s.mu.Unlock()
	s.passed()
	return errors.Join(failed...)
}

// appliedBots are the Bots of the declarations held whose outcome is applied, each at the place its
// declaration names, and only where the object there is the one the connector made for it. Where this
// process has made or applied none, the object a pass first finds applied is taken as made. A Bot applied
// before stays one through a pass whose write of it came to no outcome, as one that lost a race with a
// writer of its status. Called under s.mu.
func (s *service) appliedBots(held map[string]declared, results map[string]Result, objects []Held) map[Ref]AppliedBot {
	for id := range s.uids {
		if _, ok := held[id]; !ok {
			delete(s.uids, id)
		}
	}
	at := make(map[Ref]Held, len(objects))
	for _, object := range objects {
		at[object.Ref] = object
	}
	bots := map[Ref]AppliedBot{}
	for ref, before := range s.bots {
		id := before.DeclarationID
		_, settled := results[id]
		if d, ok := held[id]; !settled && ok && d.ref == ref && at[ref].UID == before.UID {
			bots[ref] = before
		}
	}
	for id, result := range results {
		d := held[id]
		if result.Outcome != Applied || d.ref.Kind != kindBot {
			continue
		}
		uid := s.uids[id]
		if object, read := at[d.ref]; read {
			if uid == "" {
				uid = object.UID
				s.uids[id] = uid
			}
			if object.UID != uid {
				continue
			}
		}
		if uid != "" {
			bots[d.ref] = AppliedBot{DeclarationID: id, UID: uid, GRN: d.grn}
		}
	}
	return bots
}

// read is the cluster as a pass decides from: each watched namespace's claim, and every object of a
// declared kind in the namespaces claimed for this release (CLAIM-2).
func (s *service) read(ctx context.Context) (view, error) {
	seen := view{claimed: map[string]bool{}}
	for _, namespace := range slices.Sorted(maps.Keys(s.watched)) {
		holder, found, err := s.cfg.Objects.Claim(ctx, namespace)
		if err != nil {
			return view{}, err
		}
		if !found || holder != s.cfg.Release {
			seen.elsewhere = append(seen.elsewhere, namespace)
			continue
		}
		seen.claimed[namespace] = true
		objects, err := s.cfg.Objects.List(ctx, namespace)
		if err != nil {
			return view{}, err
		}
		seen.objects = append(seen.objects, objects...)
	}
	return seen, nil
}

// definitionsRelease is the release REP-12 reports, and empty where the definitions could not be read: a
// failed read is the cluster's release unknown for this pass, and never stops the pass applying.
func (s *service) definitionsRelease(ctx context.Context) string {
	releases, err := s.cfg.Objects.DefinitionReleases(ctx)
	if err != nil {
		s.cfg.Log.Warn("the declared kinds' definitions could not be read; the report names no release", "error", err)
		return ""
	}
	release, _ := lowestRelease(releases)
	return release
}

// trustPolicyOf writes the organization's trusted signers to the cluster's TrustPolicy where the connector
// may write it and applies at all (DECL-17, DECL-15), then reads the cluster's back for the report
// (REP-13). Neither a failed write nor a failed read stops the pass: the next pass, or the next resync,
// tries again, and the report names no policy until a read succeeds.
func (s *service) trustPolicyOf(ctx context.Context) *connection.TrustPolicySpec {
	access := s.cfg.TrustPolicyAccess
	if access != connection.TrustPolicyAccessRead && access != connection.TrustPolicyAccessWrite {
		return nil
	}
	current, found, err := s.cfg.Objects.TrustPolicy(ctx)
	if err != nil {
		s.cfg.Log.Warn("the cluster's TrustPolicy could not be read; the report names none", "error", err)
		return nil
	}
	s.mu.Lock()
	wanted := s.trustPolicy
	s.mu.Unlock()
	if access == connection.TrustPolicyAccessWrite && !s.cfg.ReportOnly && wanted != nil &&
		(!found || !sameTrustPolicy(current, *wanted)) {
		if err := s.cfg.Objects.WriteTrustPolicy(ctx, *wanted); err != nil {
			s.cfg.Log.Warn("the organization's trusted signers could not be written to the cluster's TrustPolicy",
				"error", err)
		} else {
			current, found = *wanted, true
		}
	}
	if !found {
		return nil
	}
	return &current
}

// routesOf reads the cluster's routes for the report (REP-15). A cluster whose routes the connector may
// not list is reported with none named, quietly, since a chart may leave the right out; any other failure
// is logged, and the next pass reads them again.
func (s *service) routesOf(ctx context.Context) []connection.Route {
	routes, err := s.cfg.Objects.Routes(ctx)
	switch {
	case errors.Is(err, modelprovider.ErrUnreadable):
		return nil
	case err != nil:
		s.cfg.Log.Warn("the cluster's ModelProviders could not be read; the report names none", "error", err)
		return nil
	}
	return routes
}

// capabilitiesOf reads the capabilities the cluster's RuntimeClass announces for the report (REP-16). Where
// the connector has no class or cannot read it, the report names none, and the next pass reads it again.
func (s *service) capabilitiesOf(ctx context.Context) []string {
	if s.cfg.RuntimeClass == "" {
		return nil
	}
	capabilities, err := s.cfg.Objects.Capabilities(ctx, s.cfg.RuntimeClass)
	if err != nil {
		s.cfg.Log.Warn("the RuntimeClass's capabilities could not be read; the report names none",
			"runtimeClass", s.cfg.RuntimeClass, "error", err)
		return nil
	}
	return capabilities
}

// enginesOf reads the place's engines for the report (REP-18). Where it cannot tell, the report names none,
// and the next pass asks again.
func (s *service) enginesOf(ctx context.Context) []connection.Engine {
	if s.cfg.Engines == nil {
		return nil
	}
	engines, err := s.cfg.Engines(ctx)
	if err != nil {
		s.cfg.Log.Warn("the place's engines could not be told; the report names none", "error", err)
		return nil
	}
	return engines
}

// sameTrustPolicy is whether a and b trust the same signers and require the same, as their JSON says: an
// empty list and none are the same.
func sameTrustPolicy(a, b connection.TrustPolicySpec) bool {
	encodedA, errA := json.Marshal(a)
	encodedB, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(encodedA, encodedB)
}

// holdTrustPolicy holds the trusted signers a declarations answer carried, nil where it carried none, and
// wakes a pass where they changed (DECL-17).
func (s *service) holdTrustPolicy(policy *connection.TrustPolicySpec) {
	s.mu.Lock()
	changed := !reflect.DeepEqual(s.trustPolicy, policy)
	s.trustPolicy = policy
	s.mu.Unlock()
	if changed {
		s.signal()
	}
}

// carry carries out one write, and records a create or apply that succeeded as applied. A write the API
// server refused for the object it carries makes the declaration invalid. One that lost a race with
// another writer is decided again by the next pass, which that writer's change wakes. Any other failure
// records nothing and is the pass's error, so the pass runs again.
func (s *service) carry(ctx context.Context, w write, results map[string]Result) (err error) {
	// The span is a child of the request that wrote the declaration, and names the declaration and the
	// write alone: no object, no secret, no token.
	ctx, span := otel.Tracer(tracerName).Start(parentOf(ctx, w.declaration.traceparent), "declaration "+w.op.name(),
		trace.WithAttributes(attribute.String("garam.declaration.id", w.declaration.id),
			attribute.Int64("garam.declaration.generation", w.declaration.generation)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "the write failed")
		}
		span.End()
	}()
	uid := w.held.UID
	put := func(object *unstructured.Unstructured) error {
		if w.op == create {
			err := s.cfg.Objects.Create(ctx, object)
			uid = string(object.GetUID())
			return err
		}
		return s.cfg.Objects.Apply(ctx, object, w.held)
	}
	switch {
	case w.op == remove:
		err = s.cfg.Objects.Delete(ctx, w.held)
	case len(w.declaration.classes) == 0:
		err = put(w.declaration.object.DeepCopy())
	default:
		// A definition before release 0.18.0 requires a class and a later one knows none (ADR 0135). The
		// definition can be replaced at any moment, so the API server's answer says which is served.
		if err = put(w.declaration.withClasses()); refusedObject(err) {
			if bare := put(w.declaration.object.DeepCopy()); refusedObject(bare) {
				err = errors.Join(bare, err)
			} else {
				err = bare
			}
		}
	}
	switch {
	case err == nil && w.op != remove:
		results[w.declaration.id] = Result{ID: w.declaration.id, Generation: w.declaration.generation, Outcome: Applied}
		s.mu.Lock()
		// An apply writes over an object someone made; only a create, or a first sighting, names
		// the object the Bot is.
		if w.op == create || s.uids[w.declaration.id] == "" {
			s.uids[w.declaration.id] = uid
		}
		s.mu.Unlock()
		return nil
	case err == nil, errors.Is(err, ErrNameTaken), errors.Is(err, ErrChanged):
		return nil
	case w.op != remove && refusedObject(err):
		results[w.declaration.id] = Result{ID: w.declaration.id, Generation: w.declaration.generation,
			Outcome: Invalid, Message: bounded("the API server refused the object: " + err.Error())}
		return nil
	}
	return err
}

// refusedObject says whether err is the API server's refusal of the object written.
func refusedObject(err error) bool {
	return apierrors.IsInvalid(err) || apierrors.IsBadRequest(err)
}

// sleep waits d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
