package bot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

const (
	// reportAgain is how long after a report was taken it is sent again unchanged, early enough that
	// one failed attempt still leaves it within REP-2's ReportEvery.
	reportAgain = hosting.ReportEvery * 2 / 3
	// flushTimeout is how long a stopping host spends sending the task reports still queued. A place
	// records the task in hand as cancelled when the host ends (TASK-5), so none is waited on longer.
	flushTimeout = 5 * time.Second
)

// reports sends interface 9's reports of every bot the host was assigned, each bot's on its own.
type reports struct {
	client  *hostingClient
	options Options
	ctx     context.Context
	cancel  context.CancelFunc
	// taskSenders end once nothing is queued, availabilitySenders once ctx ends.
	taskSenders, availabilitySenders sync.WaitGroup

	mu      sync.Mutex
	members map[string]*member
}

func newReports(ctx context.Context, client *hostingClient, o Options) *reports {
	// The senders outlive ctx, so a stopping host's last task reports are still sent.
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	return &reports{client: client, options: o, ctx: ctx, cancel: cancel, members: map[string]*member{}}
}

// member is one bot's reports, its drain flag and its wake, kept across the restarts of its part and for the
// life of the host, so a bot's task reports stay in one order (TASK-3). It is a TaskReporter, and
// none of what a part calls blocks.
type member struct {
	name  string
	drain *Drain
	wake  Wake
	stops Stops

	mu sync.Mutex
	// latest is the availability to report, nil while the bot is not assigned.
	latest *hosting.Report
	tasks  []taskReport
	// task, summary and message are the task in hand, task empty where there is none.
	task, summary, message string
	closing                bool
	// ended is the report of the last task's end.
	ended taskReport
	// noItems is set once the place answered an item 404, as a server of an earlier release does, so
	// no more item reports are sent (interface 9's ITEM-3).
	noItems bool
	// noUsage is noItems of the usage reports (USAGE-2).
	noUsage bool
	// steps is what is held of the task in hand's steps.
	steps stepReports

	availability chan struct{}
	queued       chan struct{}
}

// taskReport is one report of a task, or, where item, usage or steps is set, of an item of it, of what
// its harness said of its account's usage limits or of its steps.
type taskReport struct {
	id   string
	task hosting.Task
	// itemID and item are an item's report of the task id (ITEM-1).
	itemID string
	item   *hosting.Item
	usage  *hosting.Usage
	steps  *hosting.StepsReport
}

// path is where the report is put.
func (t taskReport) path(bot string) string {
	if t.item != nil {
		return taskPath(bot, t.id) + hosting.ItemsSegment + t.itemID
	}
	if t.usage != nil {
		return taskPath(bot, t.id) + hosting.UsageSuffix
	}
	if t.steps != nil {
		return taskPath(bot, t.id) + hosting.StepsSuffix
	}
	return taskPath(bot, t.id)
}

// body is what the report puts.
func (t taskReport) body() any {
	if t.item != nil {
		return t.item
	}
	if t.usage != nil {
		return t.usage
	}
	if t.steps != nil {
		return t.steps
	}
	return t.task
}

// member answers the bot name's, starting its senders the first time.
func (r *reports) member(name string) *member {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m, ok := r.members[name]; ok {
		return m
	}
	m := &member{name: name, drain: &Drain{}, availability: make(chan struct{}, 1), queued: make(chan struct{}, 1)}
	r.members[name] = m
	r.taskSenders.Add(1)
	go func() {
		defer r.taskSenders.Done()
		r.sendTasks(m)
	}()
	r.availabilitySenders.Add(1)
	go func() {
		defer r.availabilitySenders.Done()
		r.sendAvailability(m)
	}()
	return m
}

// close sends the task reports still queued, for flushTimeout at most, and ends the senders.
func (r *reports) close() {
	r.mu.Lock()
	for _, m := range r.members {
		m.mu.Lock()
		m.closing, m.latest = true, nil
		m.steps.reset()
		m.mu.Unlock()
		signal(m.queued)
	}
	r.mu.Unlock()
	timer := time.AfterFunc(flushTimeout, r.cancel)
	defer timer.Stop()
	r.taskSenders.Wait()
	r.cancel()
	r.availabilitySenders.Wait()
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// available takes the availability a part computed.
func (m *member) available(a Availability, generation int64) {
	m.report(hosting.Report{
		Available: a.Available, Reason: string(a.Reason), Since: a.Since.UTC().Format(time.RFC3339),
		ObservedGeneration: generation,
	})
}

// report makes next the availability to report, and wakes its sender where it changed (REP-2).
func (m *member) report(next hosting.Report) {
	m.mu.Lock()
	changed := m.latest == nil || m.latest.Available != next.Available || m.latest.Reason != next.Reason ||
		m.latest.ObservedGeneration != next.ObservedGeneration || m.latest.Message != next.Message
	if changed {
		m.latest = &next
		// Signalled under mu, so the sender that reads latest takes this signal with it.
		signal(m.availability)
	}
	m.mu.Unlock()
}

// unassigned ends the availability reports of a bot the host no longer has, and its task in hand.
func (m *member) unassigned() {
	m.mu.Lock()
	m.latest = nil
	m.cancelLocked()
	m.mu.Unlock()
	signal(m.queued)
}

// cancel ends the task in hand of a part that ended and that no other goes on with.
func (m *member) cancel() {
	m.mu.Lock()
	m.cancelLocked()
	m.mu.Unlock()
	signal(m.queued)
}

// cancelLocked queues the end of a task in hand that no part goes on with (TASK-2). m.mu is held.
func (m *member) cancelLocked() {
	if m.task != "" {
		m.endLocked(TaskCancelled, nil)
	}
}

func (m *member) endLocked(outcome TaskOutcome, from []TaskLink) {
	m.ended = taskReport{id: m.task, task: hosting.Task{
		Summary: m.summary, Outcome: string(outcome), Links: links(from), Message: m.message,
	}}
	m.tasks = append(m.tasks, m.ended)
	m.task = ""
	m.steps.reset()
}

// TaskStarted queues the report of a task taken (TASK-2). A part started again that takes the message of the
// task in hand goes on with that task.
func (m *member) TaskStarted(summary, message string) {
	m.mu.Lock()
	if m.task != "" && message != "" && message == m.message {
		m.mu.Unlock()
		return
	}
	m.cancelLocked()
	m.task, m.summary, m.message = newTaskID(), summary, message
	m.tasks = append(m.tasks, taskReport{id: m.task, task: hosting.Task{Summary: summary, Message: message}})
	m.mu.Unlock()
	signal(m.queued)
}

// TaskEnded queues the report of the task in hand's end (TASK-2).
func (m *member) TaskEnded(outcome TaskOutcome, from []TaskLink) {
	m.mu.Lock()
	// The task of a message that did not come again may be another host's, which the place knows of.
	if m.task != "" {
		m.endLocked(outcome, from)
	}
	m.mu.Unlock()
	signal(m.queued)
}

// TaskSettled queues the report of the last task's end again, which the place takes as the one it has.
func (m *member) TaskSettled() {
	m.mu.Lock()
	if m.task == "" && m.ended.id != "" {
		m.tasks = append(m.tasks, m.ended)
	}
	m.mu.Unlock()
	signal(m.queued)
}

// Item queues the report of an item of the task in hand (ITEM-2). A report of a running item still
// queued behind the one being sent is replaced by the newer one (ITEM-3).
func (m *member) Item(id, summary string, outcome TaskOutcome, steps []string) {
	m.mu.Lock()
	if m.noItems || m.task == "" {
		m.mu.Unlock()
		return
	}
	// The place holds an item of a task that ended with the host as cancelled, so one of another task is another.
	id = itemID(m.task, id)
	next := taskReport{id: m.task, itemID: id, item: &hosting.Item{Summary: summary, Outcome: string(outcome), Steps: steps}}
	if last := len(m.tasks) - 1; last >= 1 && m.tasks[last].item != nil && m.tasks[last].itemID == id && m.tasks[last].item.Outcome == "" {
		m.tasks[last] = next
	} else {
		m.tasks = append(m.tasks, next)
	}
	m.mu.Unlock()
	signal(m.queued)
}

// Usage queues what the harness of the task in hand said of its account's usage limits. One still queued
// last behind the one being sent is replaced by a newer one that names its limits too (USAGE-2).
func (m *member) Usage(said agent.Usage) {
	m.mu.Lock()
	if m.noUsage || m.task == "" {
		m.mu.Unlock()
		return
	}
	next := taskReport{id: m.task, usage: &hosting.Usage{Limits: make([]hosting.UsageLimit, 0, len(said.Limits)), Refused: said.Refused, ResumesAt: said.ResumesAt}}
	for _, l := range said.Limits {
		next.usage.Limits = append(next.usage.Limits, hosting.UsageLimit(l))
	}
	if last := len(m.tasks) - 1; last >= 1 && m.tasks[last].id == m.task && names(next.usage, m.tasks[last].usage) {
		m.tasks[last] = next
	} else {
		m.tasks = append(m.tasks, next)
	}
	m.mu.Unlock()
	signal(m.queued)
}

// names reports whether said names each limit that before does, with a percent where before has one, and
// false where before is none.
func names(said, before *hosting.Usage) bool {
	return before != nil && !slices.ContainsFunc(before.Limits, func(b hosting.UsageLimit) bool {
		return !slices.ContainsFunc(said.Limits, func(l hosting.UsageLimit) bool { return l.Window == b.Window && (l.Percent != nil || b.Percent == nil) })
	})
}

// sendAvailability sends the bot's availability on each change and again every reportAgain while it
// is assigned (REP-2). A failed attempt is made again after a back-off.
func (r *reports) sendAvailability(m *member) {
	retry := backoff{}
	// logged is the failure last logged, so a server that never takes a report is said once.
	logged := ""
	for r.ctx.Err() == nil {
		m.mu.Lock()
		var report *hosting.Report
		// A change already in latest wakes no second send.
		select {
		case <-m.availability:
		default:
		}
		if m.latest != nil {
			copied := *m.latest
			report = &copied
		}
		m.mu.Unlock()
		if report == nil {
			select {
			case <-m.availability:
			case <-r.ctx.Done():
			}
			continue
		}
		wait := reportAgain
		err := r.client.put(r.ctx, availabilityPath(m.name), report)
		switch {
		case err == nil:
			retry.reset()
			logged = ""
		case r.ctx.Err() != nil:
			return
		default:
			if failed := err.Error(); failed != logged {
				r.options.Logger.Warn("availability not reported", "bot", m.name, "error", err)
				logged = failed
			}
			if repeatable(err) {
				wait = retry.next(err)
			}
		}
		// A change cuts the wait after a report that was taken, not a failed one's back-off.
		wake := m.availability
		if err != nil && repeatable(err) {
			wake = nil
		}
		r.sleep(wait, wake)
	}
}

// sleep waits d, or until wake is signalled or the senders end.
func (r *reports) sleep(d time.Duration, wake <-chan struct{}) {
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-wake:
			cancel()
		case <-ctx.Done():
		}
	}()
	_ = r.client.sleep(ctx, d)
	cancel()
	<-done
}

// sendTasks sends the bot's task reports one at a time, in order, each until it is answered otherwise
// than TASK-3 repeats. It returns once the host closes and none is queued.
func (r *reports) sendTasks(m *member) {
	retry := backoff{}
	for r.ctx.Err() == nil {
		m.mu.Lock()
		if len(m.tasks) == 0 {
			closing := m.closing
			m.mu.Unlock()
			if closing {
				return
			}
			select {
			case <-m.queued:
			case <-r.ctx.Done():
			}
			continue
		}
		next := m.tasks[0]
		m.mu.Unlock()
		watched, err := r.sendTask(m.name, next)
		if r.ctx.Err() != nil {
			return
		}
		if repeatable(err) {
			r.options.Logger.Warn("task not reported; sending it again", "bot", m.name, "task", next.id, "error", err)
			r.sleep(retry.next(err), nil)
			continue
		}
		var refused *hostingRefusal
		unknown := (next.item != nil || next.usage != nil || next.steps != nil) && errors.As(err, &refused) && refused.status == http.StatusNotFound
		if err != nil && !unknown {
			r.options.Logger.Warn("task report refused; dropped", "bot", m.name, "task", next.id, "error", err)
		}
		retry.reset()
		m.mu.Lock()
		m.tasks = m.tasks[1:]
		if err == nil && next.steps != nil && next.id == m.task {
			m.steps.watched = watched
			m.sendWaitingLocked()
		}
		switch {
		case unknown && next.item != nil:
			// A place of an earlier release takes no item: the rest queued are dropped too (ITEM-3).
			m.noItems = true
			m.tasks = slices.DeleteFunc(m.tasks, func(t taskReport) bool { return t.item != nil })
		case unknown && next.steps != nil:
			// A place of an earlier release takes no steps (STEPS-1).
			m.steps.reset()
			m.steps.off = true
			m.tasks = slices.DeleteFunc(m.tasks, func(t taskReport) bool { return t.steps != nil })
		case unknown:
			m.noUsage = true
			m.tasks = slices.DeleteFunc(m.tasks, func(t taskReport) bool { return t.usage != nil })
		}
		m.mu.Unlock()
	}
}

// sendTask puts one report of a task, and answers whether somebody reads the steps of one of steps.
func (r *reports) sendTask(bot string, report taskReport) (watched bool, err error) {
	if report.steps == nil {
		return false, r.client.put(r.ctx, report.path(bot), report.body())
	}
	encoded, err := json.Marshal(report.steps)
	if err != nil {
		return false, err
	}
	answer, err := r.client.call(r.ctx, http.MethodPut, report.path(bot), nil, encoded, hostingTimeout)
	if err != nil {
		return false, err
	}
	var said hosting.StepsAnswer
	if err := json.Unmarshal(answer, &said); err != nil {
		return false, errors.New("the hosting server answered no steps answer")
	}
	return said.Watched, nil
}
