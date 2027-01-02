package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"k8s.io/apimachinery/pkg/api/meta"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
)

func validKind(kind string) bool { return slices.Contains(v1alpha1.Kinds, kind) }

func (s *service) Objects(kind string) ([]v1alpha1.Entry, error) {
	if kind != "" && !validKind(kind) {
		return nil, fmt.Errorf("%w: %s is not a kind of interface 1", ErrNotFound, kind)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entriesLocked(kind), nil
}

func (s *service) Object(kind, name string) (v1alpha1.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[kind+"/"+name]
	if !ok {
		return v1alpha1.Entry{}, fmt.Errorf("%w: no object %s/%s", ErrNotFound, kind, name)
	}
	return s.entry(o), nil
}

// entry is an object's answer (OBJ-1). s.mu is held.
func (s *service) entry(o *object) v1alpha1.Entry {
	value, err := answered(o)
	if err != nil {
		// An object admission returned always encodes.
		panic(err)
	}
	entry := v1alpha1.Entry{Object: value, Origin: o.origin, Owner: o.owner, Revision: o.revision}
	if o.kind == v1alpha1.KindBot {
		activity := s.activity[o.name].view(s.oldestKept())
		entry.Stopped, entry.Stopping, entry.Activity = s.stops[o.name] == stopDone, s.stops[o.name] == stopPending, &activity
		if bot, ok := o.value.(*declaration.Bot); ok {
			// An identity that could not be kept is left out: the next answer asks again.
			entry.Identity, _ = s.identifyLocked(o.name, bot)
			unisolated, changed := s.saysUnisolatedLocked(bot)
			entry.Unisolated = unisolated
			entry.Unisolatable = s.unisolatableLocked(bot)
			entry.IsolationOff = s.keptOffLocked(bot)
			if !changed.IsZero() {
				entry.IsolationChangedAt = &changed
			}
			entry.AuthKind = s.authKindLocked(bot)
			entry.ConfinedReason = s.confinableLocked(bot)
		}
	}
	return entry
}

// entriesLocked answers the objects of kind, or of every kind where kind is empty, sorted by kind and
// then name. s.mu is held.
func (s *service) entriesLocked(kind string) []v1alpha1.Entry {
	entries := []v1alpha1.Entry{}
	for _, k := range slices.Sorted(maps.Keys(s.objects)) {
		if o := s.objects[k]; kind == "" || o.kind == kind {
			entries = append(entries, s.entry(o))
		}
	}
	return entries
}

// admit parses data as one object of interface 1 for the place (OBJ-3, OBJ-4). s.mu is held.
func (s *service) admit(data []byte) (*object, error) {
	var head struct {
		Metadata struct {
			Namespace string `json:"namespace"`
		} `json:"metadata"`
	}
	// A body that is not JSON is admission's to refuse, so this read's failure is not one.
	_ = json.Unmarshal(data, &head)
	if ns := head.Metadata.Namespace; ns != "" && ns != s.opts.Namespace {
		return nil, fmt.Errorf("%w: the place's namespace is %s, not %s", ErrNamespaceMismatch, s.opts.Namespace, ns)
	}
	value, form, err := v1alpha1.ParseObject(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidObject, err)
	}
	owner := value.GetLabels()[declaration.LabelManagedBy]
	if owner == "" {
		owner = v1alpha1.OwnerCluster
	}
	if _, bound := s.bindings[owner]; owner != v1alpha1.OwnerCluster && !bound {
		return nil, fmt.Errorf("%w: no binding is named %s", ErrUnknownBinding, owner)
	}
	o := &object{
		kind: value.GetObjectKind().GroupVersionKind().Kind, name: value.GetName(), value: value,
		source: data, owner: owner, classes: form.Classes, pool: form.Pool,
	}
	s.nameClassesLocked(o)
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	encoded, err = o.form().Put(encoded)
	if err != nil {
		return nil, err
	}
	var whole struct {
		Spec json.RawMessage `json:"spec"`
	}
	if err := json.Unmarshal(encoded, &whole); err != nil {
		return nil, err
	}
	o.spec = whole.Spec
	value.SetNamespace(s.opts.Namespace)
	return o, nil
}

// put puts o at its key in the place of old, which may be nil, carrying old's generation on and
// incrementing it where the spec changed (DMN-1). s.mu is held.
func (s *service) put(o, old *object) {
	generation := int64(1)
	if old != nil {
		generation = old.value.GetGeneration()
		if !bytes.Equal(old.spec, o.spec) {
			generation++
		}
	}
	o.value.SetGeneration(generation)
	s.objects[o.key()] = o
	s.holdDefaultsLocked(o)
	if o.kind == v1alpha1.KindBot {
		s.pruneToolsLocked(o.name)
	}
	s.holdHomesLocked()
}

// restore puts old back at key, or removes key where old is nil. s.mu is held.
func (s *service) restore(key string, old *object) {
	if old == nil {
		delete(s.objects, key)
		return
	}
	s.objects[key] = old
}

// writeStatus writes o's status and records the change. A Bot's Available condition is the one DMN-2
// gives it. Each condition carries a generation (DMN-1). s.mu is held.
func (s *service) writeStatus(o *object) {
	if bot, ok := o.value.(*declaration.Bot); ok {
		meta.SetStatusCondition(&bot.Status.Conditions, s.availableLocked(bot))
		if condition, narrow := s.egressConditionLocked(bot); narrow {
			meta.SetStatusCondition(&bot.Status.Conditions, condition)
		} else {
			meta.RemoveStatusCondition(&bot.Status.Conditions, ConditionEgressNarrowed)
		}
		bot.Status.ObservedGeneration = bot.Generation
	}
	s.changed(v1alpha1.ChangeObject, o.key())
	o.revision = s.position()
}

// check holds OBJ-7 against what is stored at a key, present or not.
func (p Precondition) check(revision string, present bool) error {
	if p.IfMatch != "" && (!present || p.IfMatch != revision) {
		return fmt.Errorf("%w: the revision is not %s", ErrPreconditionFailed, p.IfMatch)
	}
	if p.IfNoneMatch && present {
		return fmt.Errorf("%w: it exists", ErrPreconditionFailed)
	}
	return nil
}

func (s *service) PutObject(kind, name string, body []byte, pre Precondition, by ...Actor) (v1alpha1.Entry, bool, error) {
	if !validKind(kind) {
		return v1alpha1.Entry{}, false, fmt.Errorf("%w: %s is not a kind of interface 1", ErrNotFound, kind)
	}
	if kind == v1alpha1.KindBot {
		// Resolve the Bot's declared egress before the lock, so writeStatus does not reach the
		// network with the service locked (NET-1).
		s.prepareEgress(name, body)
	}
	who := s.whoAsks(by)
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == v1alpha1.KindBot {
		body = s.withScopesLocked(name, body)
	}
	o, err := s.admit(body)
	if err != nil {
		return v1alpha1.Entry{}, false, err
	}
	if o.kind != kind || o.name != name {
		return v1alpha1.Entry{}, false, fmt.Errorf("%w: the body is %s/%s, not %s/%s", ErrInvalidRequest, o.kind, o.name, kind, name)
	}
	old, present := s.objects[o.key()]
	revision := ""
	if present {
		switch {
		case old.origin == v1alpha1.OriginFile:
			return v1alpha1.Entry{}, false, fmt.Errorf("%w: the object is read from a file", ErrReadOnly)
		case old.owner != o.owner:
			return v1alpha1.Entry{}, false, fmt.Errorf("%w: the object is %s's, not %s's", ErrOwnerConflict, old.owner, o.owner)
		}
		revision = old.revision
	}
	if err := pre.check(revision, present); err != nil {
		return v1alpha1.Entry{}, false, err
	}
	if present {
		if err := manifest.CheckChange(old.value, o.value); err != nil {
			return v1alpha1.Entry{}, false, fmt.Errorf("%w: %w", ErrInvalidObject, err)
		}
	} else if err := s.madeOtherwiseLocked(o); err != nil {
		return v1alpha1.Entry{}, false, fmt.Errorf("%w: %w", ErrInvalidObject, err)
	}
	lead, err := s.admitWorksForLocked(o)
	if err != nil {
		return v1alpha1.Entry{}, false, err
	}
	o.origin = v1alpha1.OriginAPI
	homes := maps.Clone(s.homes)
	s.put(o, old)
	recorded := lead == "" || s.worksFor[name] != ""
	if !recorded {
		s.worksFor[name] = lead
	}
	if err := s.saveLocked(); err != nil {
		if !recorded {
			delete(s.worksFor, name)
		}
		s.restore(o.key(), old)
		s.homes = homes
		return v1alpha1.Entry{}, false, err
	}
	s.writeStatus(o)
	if kind == v1alpha1.KindBot {
		delete(s.withheld, name)
		s.followPauseLocked(old, o)
		s.recordPutLocked(who, old, o)
	}
	return s.entry(o), !present, nil
}

// CheckDelete answers what a DeleteObject of the same would be refused with, and changes nothing.
func (s *service) CheckDelete(kind, name, owner string, pre Precondition) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.deletableLocked(kind, name, owner, pre)
	return err
}

// deletableLocked is the object that a delete of owner's under pre removes. s.mu is held.
func (s *service) deletableLocked(kind, name, owner string, pre Precondition) (*object, error) {
	key := kind + "/" + name
	o, present := s.objects[key]
	switch {
	case !present:
		return nil, fmt.Errorf("%w: no object %s", ErrNotFound, key)
	case o.origin == v1alpha1.OriginFile:
		return nil, fmt.Errorf("%w: the object is read from a file", ErrReadOnly)
	case owner != "" && owner != o.owner:
		return nil, fmt.Errorf("%w: the object is %s's", ErrOwnerConflict, o.owner)
	}
	return o, pre.check(o.revision, true)
}

func (s *service) DeleteObject(kind, name, owner string, pre Precondition, by ...Actor) error {
	// After the lock is let go, since removing a login takes it.
	defer s.sweepOwnLogins()
	who := s.whoAsks(by)
	s.mu.Lock()
	defer s.mu.Unlock()
	o, err := s.deletableLocked(kind, name, owner, pre)
	if err != nil {
		return err
	}
	// Named before the delete, which forgets the identity of a Bot that deletes itself.
	byBot := s.botNamedLocked(who.identity)
	gone := []*object{o}
	stops := maps.Clone(s.stops)
	if kind == v1alpha1.KindBot {
		// Those that work for it go with it, and before it (OBJ-13).
		gone = append(s.workingForLocked(name), o)
	}
	for _, g := range gone {
		delete(s.objects, g.key())
		if g.kind == v1alpha1.KindBot {
			delete(s.stops, g.name)
		}
	}
	if err := s.saveLocked(); err != nil {
		for _, g := range gone {
			s.objects[g.key()] = g
		}
		s.stops = stops
		return err
	}
	for _, g := range gone {
		if g.kind == v1alpha1.KindBot {
			s.forgetLocked(g.name)
			s.recordChangeLocked(v1alpha1.BotChange{Bot: g.name, Change: v1alpha1.BotChangeDeleted, Owner: g.owner, UID: who.account, ByBot: byBot})
		}
		s.changed(v1alpha1.ChangeObject, g.key())
	}
	return nil
}

// SetStopped sets or clears the Bot's stop (STOP-1). A stop answers once what OnStop was given has run, so
// that a start that follows it finds nothing of before running.
func (s *service) SetStopped(name string, stopped bool) (v1alpha1.Entry, error) {
	entry, err := s.setStopped(name, stopped)
	s.mu.Lock()
	halt := s.halt
	s.mu.Unlock()
	// Outside mu, which halt takes to ask which workspaces are to stand.
	if err == nil && stopped && halt != nil {
		halt()
	}
	return entry, err
}

// OnStop has halt run at each stop of a Bot, once the stop is kept.
func (s *service) OnStop(halt func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.halt = halt
}

func (s *service) setStopped(name string, stopped bool) (v1alpha1.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return v1alpha1.Entry{}, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	// A start ends a pending stop (STOP-8), and a stop now ends one by completing it (STOP-5).
	var to stop
	if stopped {
		to = stopDone
	}
	if s.stops[name] != to {
		if err := s.setStopLocked(o, to, ""); err != nil {
			return v1alpha1.Entry{}, err
		}
	}
	return s.entry(o), nil
}

// setStopLocked moves a Bot's stop to to, none where zero, keeping it before anything acts on it. A pending
// one waits for the task of the message awaits, empty where it has none. A
// Bot that stops has its task in hand cancelled (TASK-5), and one whose assignment changes is not yet
// reported. s.mu is held.
func (s *service) setStopLocked(o *object, to stop, awaits string) error {
	was, waited := s.stops[o.name], s.awaited[o.name]
	put := func(v stop, message string) {
		if s.awaited[o.name] = message; v != stopPending || message == "" {
			delete(s.awaited, o.name)
		}
		if v == 0 {
			delete(s.stops, o.name)
			return
		}
		s.stops[o.name] = v
	}
	put(to, awaits)
	if err := s.saveLocked(); err != nil {
		put(was, waited)
		return err
	}
	if to == stopDone || was == stopDone {
		delete(s.reports, o.name)
	}
	if to == stopDone {
		if a := s.activity[o.name]; a != nil {
			a.cancel(s.clock())
		}
		s.endBegunStepsLocked(o.name)
	}
	s.writeStatus(o)
	if to == stopDone || was == stopDone {
		s.followLocked(o.name)
	}
	return nil
}
