package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// The reasons the daemon writes for a Bot its host does not report on (DMN-2).
const (
	reasonStarting     = "Starting"
	reasonUnresponsive = "Unresponsive"
	reasonNoWorkspace  = "NoWorkspace"
)

// stop is how far a Bot's stop has come; a Bot with none is not stopped.
type stop int

const (
	// stopPending waits for the task in hand to end (STOP-6).
	stopPending stop = iota + 1
	// stopDone is the stop flag set (STOP-1).
	stopDone
)

// report is a Bot's latest report from the host child, and when the daemon took it.
type report struct {
	body  hosting.Report
	taken time.Time
}

// Assignment is what the host child runs: every Bot of the place that is not stopped (STOP-3,
// STOP-6, ASSIGN-1, PLACE-1). The channel closes on the next change of the place.
func (s *service) Assignment() (hosting.Assignment, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := hosting.Assignment{Namespace: s.opts.Namespace, PC: s.opts.Kind == v1alpha1.PlacePC, Bots: []hosting.AssignedBot{}}
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		o := s.objects[key]
		if o.kind != v1alpha1.KindBot || !s.assignedLocked(o.name) {
			continue
		}
		assigned := hosting.AssignedBot{Bot: fileForm(o), Drain: s.stops[o.name] == stopPending, Resume: s.awaited[o.name], Wake: s.wakes[o.name], StopMessages: s.stoppingLocked(o.name)}
		if b, bound := s.bindings[o.owner]; bound {
			b.Origin, b.Revision = "", ""
			assigned.Binding = encoded(b)
		}
		answer.Bots = append(answer.Bots, assigned)
	}
	// The cursor names the content, so it moves exactly when what ASSIGN-1 answers does (ASSIGN-2).
	sum := sha256.Sum256(encoded(answer))
	answer.Cursor = hex.EncodeToString(sum[:16])
	return answer, s.wake
}

// assignedLocked reports whether the host child is assigned the Bot name. s.mu is held.
func (s *service) assignedLocked(name string) bool {
	_, ok := s.objects[v1alpha1.KindBot+"/"+name]
	return ok && s.stops[name] != stopDone
}

// fileForm is the Bot as the host child takes it: without its status,
// which the daemon's own writes change, since a part restarts when its Bot
// changes (ASSIGN-3), and with no template naming a class, which only what
// the place keeps and answers does (garam ADR-0442).
func fileForm(o *object) json.RawMessage {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(encoded(o.value), &members); err != nil {
		panic(err)
	}
	delete(members, "status")
	return encoded(members)
}

// encoded is v as JSON, for a value of types that always encode.
func encoded(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

// ReportAvailability takes the host instance's report of one Bot (REP-1, DMN-2).
func (s *service) ReportAvailability(instance, name string, body hosting.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return err
	}
	s.reports[name] = report{body: body, taken: s.opts.Now()}
	s.refreshLocked(s.objects[v1alpha1.KindBot+"/"+name])
	return nil
}

// ReportTask takes the host instance's report of one Bot's task (ACT-1, TASK-4), completing a
// pending stop where it leaves the Bot with no task in hand (STOP-7, DRAIN-2).
func (s *service) ReportTask(instance, name, id string, body hosting.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return err
	}
	a, ok := s.activity[name]
	if !ok {
		a = &activity{ended: map[string]time.Time{}}
		s.activity[name] = a
	}
	// The message of the task in hand, which a report of a task's end need not name.
	inHand, handled := a.currentID, a.message()
	if !a.take(id, body, s.clock()) {
		return nil
	}
	if inHand != "" && a.currentID != inHand {
		s.endStepsLocked(name, handled, func(of string) bool { return of == inHand })
	}
	if body.Outcome == "" {
		s.taskStartedLocked(name, id)
		s.messageStartedLocked(name, body.Message)
		// A task that begins leaves no earlier run's steps of its message running, one under the same
		// identifier before a restart included.
		s.endStepsLocked(name, body.Message, func(string) bool { return true })
		if s.stops[name] == stopPending && s.awaited[name] != body.Message {
			// The host took it as the stop came.
			s.awaited[name] = body.Message
			if err := s.saveLocked(); err != nil {
				s.log.Error("the task a stop waits for is not kept", "bot", name, "error", err)
			}
		}
	}
	if body.Outcome == v1alpha1.OutcomeFailed {
		// Its account may have reached its usage limit or been refused (bot ADR 0070).
		if o, ok := s.objects[v1alpha1.KindBot+"/"+name]; ok {
			if bot, ok := o.value.(*declaration.Bot); ok {
				s.accountFailedLocked(bot, name, id, body.Message)
			}
		}
	}
	if body.Outcome == v1alpha1.OutcomeDone {
		s.taskDoneLocked(name, id, body.Message)
	}
	if body.Outcome != "" {
		delete(s.ranOn, name)
		if id != inHand {
			s.endStepsLocked(name, body.Message, func(of string) bool { return of == id })
		}
		if bot, ok := s.botLocked(name); ok && s.accountEngine(bot.Spec.Agent.Harness) && !a.busy() {
			// The person may have chosen another account meanwhile (bot ADR 0114).
			s.moveBotLocked(bot)
		}
	}
	if s.stops[name] == stopPending && !a.busy() {
		s.completeStopLocked(name)
		return nil
	}
	// A change of activity leaves the revision as it was (ACT-7).
	s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
	return nil
}

// ReportItem takes the host instance's report of an item of one Bot's task (ACT-9, ITEM-4).
func (s *service) ReportItem(instance, name, task, id string, body hosting.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return err
	}
	// A Bot with no activity has no task in hand, which an item is of.
	if a := s.activity[name]; a != nil && a.takeItem(task, id, body, s.clock()) {
		// A change of activity leaves the revision as it was (ACT-7, ACT-12).
		s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
	}
	return nil
}

// hostedLocked refuses a report of another instance than the running host child, or of a Bot it is
// not assigned. s.mu is held.
func (s *service) hostedLocked(instance, name string) error {
	if s.host.State != v1alpha1.HostRunning || s.host.Instance != instance {
		return fmt.Errorf("%w: the instance is not the running host child", ErrNoHost)
	}
	if !s.assignedLocked(name) {
		return fmt.Errorf("%w: the host child is assigned no Bot %s", ErrNotFound, name)
	}
	return nil
}

// Activity is a Bot's activity (ACT-2).
func (s *service) Activity(name string) (v1alpha1.Activity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; !ok {
		return v1alpha1.Activity{}, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	return s.activity[name].view(s.oldestKept()), nil
}

// StopAfterCurrent stops a Bot once it has no task in hand (STOP-5 to STOP-9).
func (s *service) StopAfterCurrent(name string) (v1alpha1.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return v1alpha1.Entry{}, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	if _, held := s.stops[name]; held {
		return s.entry(o), nil
	}
	to, awaits := stopDone, ""
	if s.activity[name].busy() {
		to, awaits = stopPending, s.activity[name].message()
	} else if message := s.unheldLocked(name); message != "" {
		to, awaits = stopPending, message
	}
	if err := s.setStopLocked(o, to, awaits); err != nil {
		return v1alpha1.Entry{}, err
	}
	return s.entry(o), nil
}

// awaitedMost is how long after a start a pending stop waits for its Bot's host to take up the task of a message
// that the daemon holds no record of: a controller hands one out again only once the time it gave for it is
// over.
const awaitedMost = 5 * time.Minute

// unheldLocked is a message of the Bot name whose task a host of the daemon before began, and that no host has
// taken up again since this start, empty for none. s.mu is held.
func (s *service) unheldLocked(name string) string {
	if s.opts.Now().Sub(s.startedAt) >= awaitedMost {
		return ""
	}
	for _, id := range s.TasksBegun(name) {
		record, err := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name)).Get(id)
		if err == nil && record.StartedAt.Before(s.startedAt) && bot.InboxHolds(filepath.Join(InboxDir(s.opts.StateDir), name), id) {
			return id
		}
	}

	return ""
}

// stopWaitsLocked reports whether the pending stop of the Bot name, which has no task in hand, waits for one
// that its host is to take up again (STOP-10). s.mu is held.
func (s *service) stopWaitsLocked(name string) bool {
	id := s.awaited[name]
	if id == "" {
		return false
	}
	record, err := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name)).Get(id)
	if errors.Is(err, bot.ErrNoMessage) {
		return s.opts.Now().Sub(s.startedAt) < awaitedMost
	}

	return err != nil || record.Outcome == "" && bot.InboxHolds(filepath.Join(InboxDir(s.opts.StateDir), name), id)
}

// completeStopsLocked completes each pending stop that waits for a task no more. s.mu is held.
func (s *service) completeStopsLocked() {
	for name, to := range s.stops {
		if to == stopPending && !s.activity[name].busy() && !s.stopWaitsLocked(name) {
			s.completeStopLocked(name)
		}
	}
}

// completeStopLocked sets the stop flag of a Bot whose stop is pending (STOP-7). s.mu is held.
func (s *service) completeStopLocked(name string) {
	s.stops[name] = stopDone
	delete(s.awaited, name)
	delete(s.reports, name)
	if err := s.saveLocked(); err != nil {
		// A restart then finds that the message has its end, and completes the stop again.
		s.log.Error("a stop that is complete is not kept", "bot", name, "error", err)
	}
	if o, ok := s.objects[v1alpha1.KindBot+"/"+name]; ok {
		s.writeStatus(o)
	}
}

// hostEndedLocked is the end of the host child's instance, whose state is set: its reports no longer hold,
// every task in hand is cancelled, and each pending stop completes that waits for a task it had in hand (REP-3,
// TASK-5, STOP-7). s.mu is held.
//
// A host that the daemon stopped as it ends itself cancels none and completes no stop: the next daemon's host
// takes the task up again (STOP-10).
func (s *service) hostEndedLocked() {
	clear(s.reports)
	if s.host.State == v1alpha1.HostStopped {
		return
	}
	// The records say what was begun, which a daemon started since knows of no other way.
	for _, o := range s.objects {
		if _, ok := o.value.(*declaration.Bot); ok {
			s.endBegunStepsLocked(o.name)
		}
	}
	now := s.clock()
	for name, a := range s.activity {
		task, message := "", a.message()
		if a.busy() {
			task = a.currentID
		}
		if !a.cancel(now) {
			continue
		}
		s.endStepsLocked(name, message, func(of string) bool { return of == task })
		s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
		if s.stops[name] == stopPending {
			s.completeStopLocked(name)
		}
	}
}

// forgetLocked drops what the daemon holds of a Bot that no longer exists (STOP-9, ACT-6). s.mu is
// held.
func (s *service) forgetLocked(name string) {
	delete(s.stops, name)
	delete(s.awaited, name)
	delete(s.reports, name)
	s.endUnreportedLocked(name)
	delete(s.activity, name)
	// Its own login goes with it (garam ADR-0451 decision 9).
	s.forsakeOwnLoginLocked(s.botUIDs[name])
	// A Bot made again under the same name is another one, with new workspaces (interface 7's WS-1).
	s.forgetUIDLocked(name)
	delete(s.egress, name)
	delete(s.egressRemade, name)
	delete(s.loginWaiters, name)
	delete(s.wakes, name)
	s.dropMessagesLocked(name)
	s.pruneToolsLocked(name)
}

// ageLocked writes Unresponsive for a Bot whose report is stale (DMN-2) and drops the finished tasks
// past their time (ACT-5). s.mu is held.
func (s *service) ageLocked() {
	for name := range s.reports {
		if o, ok := s.objects[v1alpha1.KindBot+"/"+name]; ok {
			s.refreshLocked(o)
		}
	}
	oldest := s.oldestKept()
	for name, a := range s.activity {
		if a.age(oldest) {
			s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
		}
	}
	s.sweepStepsLocked()
}

// clock is the time a task is recorded at.
func (s *service) clock() time.Time { return s.opts.Now().UTC().Truncate(time.Second) }

// oldestKept is the earliest end of a finished task the daemon still answers (ACT-5).
func (s *service) oldestKept() time.Time { return s.clock().Add(-v1alpha1.FinishedKept) }

// availableLocked is the Available condition DMN-2 gives a Bot now. s.mu is held.
func (s *service) availableLocked(bot *declaration.Bot) metav1.Condition {
	condition := metav1.Condition{
		Type: v1alpha1.ConditionAvailable, Status: metav1.ConditionFalse, Reason: reasonStarting,
		Message: "the host child has not reported the Bot", ObservedGeneration: bot.Generation,
	}
	latest, reported := s.reports[bot.Name]
	switch {
	case s.stops[bot.Name] == stopDone:
		condition.Reason, condition.Message = v1alpha1.ReasonStopped, "stopped through the daemon's local API"
	case s.lacksSandboxLocked(bot):
		condition.Reason, condition.Message = v1alpha1.ReasonSandboxRequired, noSandbox
	case s.hostEnded:
		condition.Reason, condition.Message = v1alpha1.ReasonStopped, "the host child stopped"
		if s.hostReason != "" {
			condition.Reason, condition.Message = s.hostReason, s.host.Message
		}
	case s.accountsExhausted(bot, &condition):
	case s.homelessLocked(bot) != "":
		condition.Reason, condition.Message = reasonNoWorkspace, s.homelessLocked(bot)
	case !reported:
	default:
		if latest.body.ObservedGeneration > 0 {
			condition.ObservedGeneration = latest.body.ObservedGeneration
		}
		if s.opts.Now().Sub(latest.taken) > hosting.ReportStale {
			condition.Reason, condition.Message = reasonUnresponsive, "the host child's last report is stale"
			break
		}
		condition.Reason, condition.Message = latest.body.Reason, latest.body.Message
		if latest.body.Available {
			condition.Status = metav1.ConditionTrue
		}
	}
	return condition
}

// hasWorkspaceLocked reports whether the daemon gives the Bot a workspace: the first attachment, the
// one the driver drives, is a template of the Bot lifetime whose home is a linked provider, which
// has an image for the Bot's harness. s.mu is held.
func (s *service) hasWorkspaceLocked(bot *declaration.Bot) bool {
	_, ok := s.opts.WorkspaceProviders[s.providerOfLocked(bot)][bot.Spec.Agent.Harness]
	return ok
}

// providerOfLocked is the provider of the workspace of the Bot's first attachment, linked or not, and
// empty where the daemon serves no such attachment or cannot tell it. s.mu is held.
func (s *service) providerOfLocked(bot *declaration.Bot) string {
	if len(bot.Spec.Workspaces) == 0 {
		return ""
	}
	first := bot.Spec.Workspaces[0]
	if first.Template == nil || first.Template.Lifetime != declaration.LifetimeBot {
		return ""
	}
	home, _ := s.homeLocked(bot, first)

	return home.Provider
}

// lacksSandboxLocked reports whether the Bot requires a sandbox and its provider runs its workspaces with
// none. s.mu is held.
func (s *service) lacksSandboxLocked(bot *declaration.Bot) bool {
	return sandboxRequired(bot) && s.declaredUnsandboxedLocked(bot)
}

// declaredUnsandboxedLocked reports whether the provider the Bot's workspace is declared at runs it with no
// sandbox. s.mu is held.
func (s *service) declaredUnsandboxedLocked(bot *declaration.Bot) bool {
	return s.opts.UnsandboxedProvider != "" && s.providerOfLocked(bot) == s.opts.UnsandboxedProvider
}

// unsandboxedLocked is declaredUnsandboxedLocked, and true also while the Bot holds a workspace with no
// sandbox that it leaves at its next acquire. s.mu is held.
func (s *service) unsandboxedLocked(bot *declaration.Bot) bool {
	if s.declaredUnsandboxedLocked(bot) || s.unisolatedLocked(bot) || s.runsOpenLocked(bot.Name) {
		return true
	}
	for _, ws := range s.workspaces {
		if s.opts.UnsandboxedProvider != "" && ws.Provider == s.opts.UnsandboxedProvider && ws.For == (v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: bot.Name}) {
			return true
		}
	}

	return false
}

// refreshLocked writes a Bot's status where its Available condition is no longer what it holds, so a
// repeated report moves no revision. s.mu is held.
func (s *service) refreshLocked(o *object) {
	bot, ok := o.value.(*declaration.Bot)
	if !ok {
		return
	}
	next := s.availableLocked(bot)
	held := meta.FindStatusCondition(bot.Status.Conditions, next.Type)
	if held != nil && held.Status == next.Status && held.Reason == next.Reason &&
		held.Message == next.Message && held.ObservedGeneration == next.ObservedGeneration {
		return
	}
	s.writeStatus(o)
}

// accountsExhausted sets the condition of a Bot whose engine has no account usable now, and reports
// whether it did (bot ADR 0070). s.mu is held.
func (s *service) accountsExhausted(bot *declaration.Bot, condition *metav1.Condition) bool {
	if why := s.confinedReasonLocked(bot); why != "" && !confinedPasses(why) {
		condition.Reason, condition.Message = reasonAuthExhausted, confinedMessages[why]
		return true
	}
	message, ok := s.authExhaustedLocked(bot)
	if ok {
		condition.Reason, condition.Message = reasonAuthExhausted, message
	}
	return ok
}
