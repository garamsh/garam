package reference

import (
	"crypto/rand"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	v1alpha1 "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// The limit of each host instance (LIMIT-1).
const (
	instanceBurst = 30
	instanceEvery = time.Second
)

// assigned is one Bot the place assigned to a host instance.
type assigned struct {
	bot, binding json.RawMessage
}

// report is a bot's latest report and when the place took it, by its clock.
type report struct {
	body  v1alpha1.Report
	taken time.Time
}

// activity is a bot's tasks as the place keeps them from its host's reports (TASK-4).
type activity struct {
	// current is the identifier of the task in hand, empty where there is none.
	current string
	// message is the message the task in hand handles, empty where its host named none.
	message string
	tasks   daemon.Activity
	// ended holds the identifiers of the tasks that ended, whose later reports change nothing.
	ended map[string]bool
}

// finish records a task as ended, newest first.
func (a *activity) finish(id, summary, outcome string, links []daemon.Link, at time.Time) {
	a.ended[id] = true
	a.tasks.Finished = slices.Insert(a.tasks.Finished, 0,
		daemon.FinishedTask{Summary: summary, FinishedAt: at, Outcome: outcome, Links: links})
	if id == a.current {
		a.current, a.tasks.Current = "", nil
	}
}

// cancel records the task in hand, if there is one, as cancelled (TASK-5).
func (a *activity) cancel(at time.Time) {
	if a.current != "" {
		a.finish(a.current, a.tasks.Current.Summary, daemon.OutcomeCancelled, nil, at)
	}
}

// instance is a workload instance: a host's, one that ended, or a workload that is no host.
type instance struct {
	id, container string
	// namespace is the host's namespace, empty for a workload that is no host.
	namespace string
	running   bool
	bots      map[string]assigned
	// version counts the changes of the instance's assignment, and names its cursor.
	version int
	// changed is closed on each change of the assignment, and made again.
	changed chan struct{}
	reports map[string]report
	// activity is each bot's, kept past its unassignment and the instance's restart.
	activity map[string]*activity
	// draining holds the bots with a pending stop (DRAIN-1).
	draining map[string]bool
	// pc is true for a host of a PC (PLACE-1).
	pc bool
	// environments holds, in memory alone, each bot's messages' variables (ENV-2).
	environments map[string]map[string]map[string]string
	// files holds, for each bot's message, the files the place put in the bot's workspace (FILES-1),
	// and noHome the bots that have no workspace to put them in (FILES-3).
	files  map[string]map[string][]v1alpha1.MessageFile
	noHome map[string]bool
	// steps holds each bot's messages' steps, and stops the messages whose task the host is to stop, by
	// bot (STEPS-2, STEPS-4).
	steps map[string]map[string]*messageSteps
	stops map[string][]string
}

// activityOf answers the bot's activity, made where none is held. The caller holds mu.
func (i *instance) activityOf(name string) *activity {
	a, ok := i.activity[name]
	if !ok {
		a = &activity{tasks: daemon.Activity{Finished: []daemon.FinishedTask{}}, ended: map[string]bool{}}
		i.activity[name] = a
	}
	return a
}

// resumes is the message the pending stop of the bot name waits for, empty for none (DRAIN-3). The caller holds
// mu.
func (i *instance) resumes(name string) string {
	if a := i.activity[name]; i.draining[name] && a != nil && a.current != "" {
		return a.message
	}
	return ""
}

// take records one report of a task (TASK-4), and completes a pending stop where the bot is left with
// no task in hand (DRAIN-2). The caller holds mu.
func (i *instance) take(name, id string, t v1alpha1.Task, at time.Time) {
	a := i.activityOf(name)
	at = at.UTC().Truncate(time.Second)
	switch {
	case a.ended[id]:
		return
	case t.Outcome != "":
		if id == a.current {
			i.ended(name, a.message, at)
		}
		a.finish(id, t.Summary, t.Outcome, t.Links, at)
	case a.current != id:
		i.ended(name, a.message, at)
		a.cancel(at)
		a.current, a.message, a.tasks.Current = id, t.Message, &daemon.CurrentTask{Summary: t.Summary, StartedAt: at}
	}
	if i.draining[name] && a.current == "" {
		i.remove(name, at)
	}
}

// remove takes the bot from the assignment, cutting its task in hand short (TASK-5). The caller holds
// mu.
func (i *instance) remove(name string, at time.Time) {
	if _, ok := i.bots[name]; !ok {
		return
	}
	a := i.activityOf(name)
	i.ended(name, a.message, at.UTC().Truncate(time.Second))
	a.cancel(at.UTC().Truncate(time.Second))
	delete(i.bots, name)
	delete(i.steps, name)
	delete(i.stops, name)
	delete(i.reports, name)
	delete(i.draining, name)
	delete(i.environments, name)
	delete(i.files, name)
	delete(i.noHome, name)
	i.change()
}

// stopped cuts every task in hand short, as the host process ended, and completes each pending stop
// (TASK-5, DRAIN-2). The caller holds mu.
func (i *instance) stopped(at time.Time) {
	for name, a := range i.activity {
		if a.current != "" {
			i.ended(name, a.message, at.UTC().Truncate(time.Second))
		}
		a.cancel(at.UTC().Truncate(time.Second))
		if i.draining[name] {
			i.remove(name, at)
		}
	}
}

// key names the instance with its container, so a restart is a new instance (PIN-1).
func (i *instance) key() string { return i.id + "/" + i.container }

func (i *instance) cursor() string { return strconv.Itoa(i.version) }

// change moves the assignment's cursor and wakes every held assignment (ASSIGN-2). The caller holds mu.
func (i *instance) change() {
	i.version++
	close(i.changed)
	i.changed = make(chan struct{})
}

// assignment is the instance's assignment, its Bots in name order. The caller holds mu.
func (i *instance) assignment() v1alpha1.Assignment {
	answer := v1alpha1.Assignment{Cursor: i.cursor(), Namespace: i.namespace, PC: i.pc, Bots: []v1alpha1.AssignedBot{}}
	for _, name := range slices.Sorted(maps.Keys(i.bots)) {
		a := i.bots[name]
		answer.Bots = append(answer.Bots, v1alpha1.AssignedBot{Bot: a.bot, Binding: a.binding, Drain: i.draining[name], Resume: i.resumes(name),
			StopMessages: slices.Clone(i.stops[name])})
	}
	return answer
}

// place is everything the reference holds, behind one lock.
type place struct {
	mu         sync.Mutex
	instances  map[string]*instance
	pins       map[string]string
	proofs     map[string]time.Time
	instLimits map[string]*rate.Limiter
	// offset moves the place's clock, which times proofs (PROOF-1) and the age of reports (REP-3).
	offset time.Duration
	// trust is the root each binding names for its controller.
	trust string
}

func newPlace(trust string) *place {
	return &place{
		instances: map[string]*instance{}, pins: map[string]string{}, proofs: map[string]time.Time{},
		instLimits: map[string]*rate.Limiter{}, trust: trust,
	}
}

func newID() string { return rand.Text()[:12] }

// clock is the place's clock. The caller holds mu.
func (p *place) clock() time.Time { return time.Now().Add(p.offset) }

// limiter answers the instance's limiter, made where none is held. The caller holds mu.
func (p *place) limiter(id string) *rate.Limiter {
	l, ok := p.instLimits[id]
	if !ok {
		l = rate.NewLimiter(rate.Every(instanceEvery), instanceBurst)
		p.instLimits[id] = l
	}
	return l
}
