package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// stepsSweepInterval is how often the steps on disk are read for output to drop, beside each read of
// them.
const stepsSweepInterval = time.Hour

// maxDroppedSteps is how many identifiers of steps no longer kept a message remembers, so that a later
// report of one does not count it again.
const maxDroppedSteps = 1000

// keptStep is a step, the revision at which it last changed, and the task it is of.
type keptStep struct {
	v1alpha1.Step
	Revision int64  `json:"revision"`
	Task     string `json:"task"`
}

// stepLog is one message's steps. Its exported fields are what the state directory keeps, but for the
// output of a running step, which is held here until the step ends.
type stepLog struct {
	Revision int64      `json:"revision"`
	Total    int        `json:"total"`
	NewsAt   *time.Time `json:"newsAt,omitempty"`
	Steps    []keptStep `json:"steps"`
	Dropped  []string   `json:"dropped,omitempty"`

	// unsaved says the state directory has yet to be written with what l holds.
	unsaved bool
	// readers counts the reads in hand, read is when the last one began or ended, and changed closes on
	// the next change.
	readers int
	read    time.Time
	changed chan struct{}
}

func (l *stepLog) watched(now time.Time) bool {
	return l.readers > 0 || !l.read.IsZero() && now.Sub(l.read) < v1alpha1.StepsWatched
}

// wake ends the wait of every read of l.
func (l *stepLog) wake() {
	close(l.changed)
	l.changed = make(chan struct{})
}

// since answers the steps that changed after the revision after, and all of them where after is nil or
// of no revision l had.
func (l *stepLog) since(after *int64) v1alpha1.Steps {
	answer := v1alpha1.Steps{Revision: l.Revision, Total: l.Total, Steps: []v1alpha1.Step{}}
	for _, k := range l.Steps {
		if after == nil || *after > l.Revision || k.Revision > *after {
			answer.Steps = append(answer.Steps, k.Step)
		}
	}
	return answer
}

// take merges what a report says of the steps of task into l.
func (l *stepLog) take(task string, reported []v1alpha1.StepContent, now time.Time) {
	revision := l.Revision + 1
	changed := false
	for _, in := range reported {
		v1alpha1.MarkStepDirections(&in)
		at := slices.IndexFunc(l.Steps, func(k keptStep) bool { return k.ID == in.ID })
		switch {
		case at < 0 && slices.Contains(l.Dropped, in.ID):
			continue
		case at < 0:
			l.Total++
			l.Steps = append(l.Steps, keptStep{Step: v1alpha1.Step{StepContent: in, StartedAt: now}, Task: task})
			at = len(l.Steps) - 1
		case l.Steps[at].State != v1alpha1.StepRunning:
			continue
		default:
			if in.Output == "" && in.OutputCut == nil {
				in.Output, in.OutputCut = l.Steps[at].Output, l.Steps[at].OutputCut
			}
			l.Steps[at].StepContent = in
		}
		if in.State != v1alpha1.StepRunning {
			l.Steps[at].EndedAt = &now
		}
		l.Steps[at].Revision, changed = revision, true
	}
	if !changed {
		return
	}
	l.Revision = revision
	l.Steps = v1alpha1.BoundSteps(l.Steps,
		func(k *keptStep) *v1alpha1.Step { return &k.Step },
		func(k *keptStep) { k.Revision = revision },
		func(k *keptStep) { l.Dropped = append(l.Dropped, k.ID) })
	if over := len(l.Dropped) - maxDroppedSteps; over > 0 {
		l.Dropped = slices.Delete(l.Dropped, 0, over)
	}
}

// settle cancels the running steps cancels names, at at, and drops the output of the steps that ended
// StepOutputKept before now. It reports whether anything changed.
func (l *stepLog) settle(now, at time.Time, cancels func(keptStep) bool) bool {
	revision, changed := l.Revision+1, false
	for i := range l.Steps {
		k := &l.Steps[i]
		switch {
		case k.State == v1alpha1.StepRunning && cancels(*k):
			ended := at
			k.State, k.EndedAt = v1alpha1.StepCancelled, &ended
		case k.EndedAt != nil && k.Output != "" && now.Sub(*k.EndedAt) >= v1alpha1.StepOutputKept:
			v1alpha1.DropStepOutput(&k.StepContent)
		default:
			continue
		}
		k.Revision, changed = revision, true
	}
	if changed {
		l.Revision = revision
	}
	return changed
}

// kept is l as the state directory holds it.
func (l *stepLog) kept() []byte {
	stored := *l
	stored.Steps = slices.Clone(l.Steps)
	for i := range stored.Steps {
		if stored.Steps[i].State == v1alpha1.StepRunning {
			stored.Steps[i].Output, stored.Steps[i].OutputCut = "", nil
		}
	}
	return encoded(&stored)
}

// stepsLocked is the steps of the message id of the Bot name, read from the state directory the first
// time. s.mu is held.
func (s *service) stepsLocked(records *bot.MessageRecords, name, id string) (*stepLog, error) {
	key := name + "/" + id
	if l, ok := s.steps[key]; ok {
		return l, nil
	}
	data, err := records.Steps(id)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	l := &stepLog{changed: make(chan struct{})}
	if data != nil {
		if err := json.Unmarshal(data, l); err != nil {
			// Steps are only shown: one that cannot be read holds up no message.
			s.log.Error("a message's steps cannot be read and start over", "bot", name, "message", id, "error", err)
			l = &stepLog{changed: make(chan struct{})}
		}
	}
	if s.steps == nil {
		s.steps = map[string]*stepLog{}
	}
	s.steps[key] = l
	return l, nil
}

// forgetStepsLocked lets go of the steps held of the message id of the Bot name and ends their reads.
// s.mu is held.
func (s *service) forgetStepsLocked(name, id string) {
	key := name + "/" + id
	if l, ok := s.steps[key]; ok {
		l.wake()
		delete(s.steps, key)
	}
}

// saveStepsLocked writes the steps of the message id to the state directory. A write that fails is owed,
// so the next report, read or sweep writes it, whether or not it changes anything itself. s.mu is held.
func saveStepsLocked(records *bot.MessageRecords, id string, l *stepLog) error {
	l.unsaved = true
	if err := records.KeepSteps(id, l.kept()); err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	l.unsaved = false
	return nil
}

// settleStepsLocked settles the steps of the record's message, cancelling every running one once the
// message is done, and keeps what changed. s.mu is held.
func (s *service) settleStepsLocked(records *bot.MessageRecords, record bot.MessageRecord, l *stepLog, cancels func(keptStep) bool) error {
	at := s.clock()
	if record.DoneAt != nil {
		at = record.DoneAt.Truncate(time.Second)
	}
	if l.settle(s.clock(), at, func(k keptStep) bool { return record.Outcome != "" || cancels != nil && cancels(k) }) {
		l.wake()
	} else if !l.unsaved {
		return nil
	}
	return saveStepsLocked(records, record.ID, l)
}

// ReportSteps takes the host instance's report of the steps of one Bot's task (STEPS-1, STEPS-2) and
// reports whether somebody reads them (STEPS-3). The steps of a task that is not the one in hand, or of
// no message the daemon holds, are dropped. No line of a log holds anything of a step.
func (s *service) ReportSteps(instance, name, task string, body hosting.StepsReport) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return false, err
	}
	a := s.activity[name]
	if !a.busy() || a.currentID != task || a.message() == "" {
		return false, nil
	}
	records, record, err := s.recordLocked(name, a.message())
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	l, err := s.stepsLocked(records, name, record.ID)
	if err != nil {
		return false, err
	}
	now := s.opts.Now().UTC()
	l.NewsAt = &now
	before := l.Revision
	if len(body.Steps) > 0 {
		l.take(task, body.Steps, now)
	}
	if l.Revision != before {
		l.wake()
	}
	if l.Revision != before || l.unsaved {
		if err := saveStepsLocked(records, record.ID, l); err != nil {
			return false, err
		}
	}
	return l.watched(s.opts.Now()), nil
}

// endStepsLocked cancels the steps of the message messageID that the tasks ended names left running
// (STEPS-2). s.mu is held.
func (s *service) endStepsLocked(name, messageID string, ended func(task string) bool) {
	if !bot.ValidTaskID(messageID) {
		return
	}
	records, record, err := s.recordLocked(name, messageID)
	if err != nil {
		return
	}
	l, err := s.stepsLocked(records, name, messageID)
	if err == nil {
		err = s.settleStepsLocked(records, record, l, func(k keptStep) bool { return ended(k.Task) })
	}
	if err != nil {
		s.log.Error("the end of a task's steps is not kept", "bot", name, "message", messageID, "error", err)
	}
}

// endBegunStepsLocked cancels every step left running of the messages of the Bot name whose task began and
// has no end, where no host has that task in hand (STEPS-2). It goes by the records, so it holds where the
// activity does not know the task. s.mu is held.
func (s *service) endBegunStepsLocked(name string) {
	for _, id := range s.TasksBegun(name) {
		s.endStepsLocked(name, id, func(string) bool { return true })
	}
}

// MessageSteps answers the steps of a message that changed after the revision after (STEPS-1). Where
// after is the revision they are at, it waits up to wait for a change.
func (s *service) MessageSteps(ctx context.Context, name, id string, after *int64, wait time.Duration) (v1alpha1.Steps, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, record, err := s.recordLocked(name, id)
	if err != nil {
		return v1alpha1.Steps{}, err
	}
	l, err := s.stepsLocked(records, name, id)
	if err != nil {
		return v1alpha1.Steps{}, err
	}
	// The read answers what is held, whether or not the state directory takes it yet.
	if err := s.settleStepsLocked(records, record, l, nil); err != nil {
		s.log.Error("a message's steps are not kept", "bot", name, "message", id, "error", err)
	}
	if wait > 0 && after != nil && *after == l.Revision {
		if s.waiters >= maxWaiters {
			return v1alpha1.Steps{}, fmt.Errorf("%w: %d requests are held", ErrTooManyRequests, maxWaiters)
		}
		s.waiters++
		defer func() { s.waiters-- }()
	}
	l.readers++
	l.read = s.opts.Now()
	defer func() {
		l.readers--
		l.read = s.opts.Now()
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for waiting := wait > 0; waiting && after != nil && *after == l.Revision; {
		changed := l.changed
		s.mu.Unlock()
		select {
		case <-changed:
		case <-timer.C:
			waiting = false
		case <-ctx.Done():
			waiting = false
		}
		s.mu.Lock()
		if s.steps[name+"/"+id] != l {
			// The message was taken or forgotten while the read waited.
			if _, _, err := s.recordLocked(name, id); err != nil {
				return v1alpha1.Steps{}, err
			}
			break
		}
	}
	return l.since(after), nil
}

// newsLocked is when the host last reported anything of the message's task. s.mu is held.
func (s *service) newsLocked(records *bot.MessageRecords, name, id string) *time.Time {
	l, ok := s.steps[name+"/"+id]
	if !ok {
		data, err := records.Steps(id)
		if err != nil || data == nil {
			return nil
		}
		l = &stepLog{}
		if err := json.Unmarshal(data, l); err != nil {
			return nil
		}
	}
	if l.NewsAt == nil {
		return nil
	}
	at := l.NewsAt.Truncate(time.Second)
	return &at
}

// StopMessage stops the task of one message (STEPS-4): a waiting one ends now and never begins, one
// that began is the host's to stop, and one that is done stays as it is.
func (s *service) StopMessage(name, id string) (v1alpha1.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, record, err := s.recordLocked(name, id)
	if err != nil {
		return v1alpha1.Message{}, err
	}
	// A Bot that no host is assigned, stopped, paused or held for want of room, has none to end a task that is not in hand.
	noHost := !s.assignedLocked(name) && s.activity[name].message() != id
	switch {
	case record.Outcome != "":
	case record.StartedAt == nil || noHost:
		if err := s.endStoppedLocked(records, name, id); err != nil {
			return v1alpha1.Message{}, err
		}
		if record, err = records.Get(id); err != nil {
			return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrNotKept, err)
		}
	default:
		if err := records.AskStop(id); err != nil {
			return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrNotKept, err)
		}
		if !slices.Contains(s.stopping[name], id) {
			if s.stopping == nil {
				s.stopping = map[string][]string{}
			}
			s.stopping[name] = append(s.stopping[name], id)
			// The assignment names it now.
			close(s.wake)
			s.wake = make(chan struct{})
		}
	}
	m := message(record)
	m.NewsAt = s.newsLocked(records, name, id)
	return m, nil
}

// endStoppedLocked ends the message id of the Bot name as stopped, so its task never begins, or begins
// no more. s.mu is held.
func (s *service) endStoppedLocked(records *bot.MessageRecords, name, id string) error {
	return s.endLocked(records, name, id, records.Finish(id, agent.OutcomeStopped, "", s.clock()))
}

// endLocked lets go of what is kept for the task of the message id of the Bot name, whose end was kept unless
// kept says otherwise: one that is not kept leaves the message whole. s.mu is held.
func (s *service) endLocked(records *bot.MessageRecords, name, id string, kept error) error {
	if kept != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, kept)
	}
	s.forgetEnvironmentLocked(name, id)
	s.endStepsLocked(name, id, func(string) bool { return true })
	err := bot.DropMessage(filepath.Join(InboxDir(s.opts.StateDir), name), id)
	if err := errors.Join(err, s.dropFilesLocked(name, id)); err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	return nil
}

// stoppingLocked are the messages of the Bot name whose task the host is to stop, those done since let
// go. s.mu is held.
func (s *service) stoppingLocked(name string) []string {
	if len(s.stopping[name]) == 0 {
		return nil
	}
	records, err := s.recordsLocked(name)
	if err != nil {
		return nil
	}
	s.stopping[name] = slices.DeleteFunc(s.stopping[name], func(id string) bool {
		record, err := records.Get(id)
		return errors.Is(err, bot.ErrNoMessage) || err == nil && record.Outcome != ""
	})
	if len(s.stopping[name]) == 0 {
		delete(s.stopping, name)
		return nil
	}
	return slices.Sorted(slices.Values(s.stopping[name]))
}

// sweepStepsLocked drops the output past its time from the steps on disk, and lets go of the steps held
// of messages that are done and that nobody reads. s.mu is held.
func (s *service) sweepStepsLocked() {
	now := s.opts.Now()
	if now.Sub(s.stepsSwept) < stepsSweepInterval {
		return
	}
	s.stepsSwept = now
	bots, err := os.ReadDir(MessagesDir(s.opts.StateDir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Error("the messages' steps are not read", "error", err)
	}
	for _, dir := range bots {
		name := dir.Name()
		records, err := s.recordsLocked(name)
		if err != nil {
			continue
		}
		ids, err := records.WithSteps()
		if err != nil {
			s.log.Error("a Bot's steps are not read", "bot", name, "error", err)
		}
		for _, id := range ids {
			record, err := records.Get(id)
			if err != nil {
				continue
			}
			l, err := s.stepsLocked(records, name, id)
			if err == nil {
				err = s.settleStepsLocked(records, record, l, nil)
			}
			if err != nil {
				s.log.Error("a message's steps are not kept", "bot", name, "message", id, "error", err)
			}
		}
	}
	for key, l := range s.steps {
		name, id, _ := strings.Cut(key, "/")
		records, record, err := s.recordLocked(name, id)
		// A log whose first write failed is in no file the walk above reads.
		if err == nil && l.unsaved {
			if failed := s.settleStepsLocked(records, record, l, nil); failed != nil {
				s.log.Error("a message's steps are not kept", "bot", name, "message", id, "error", failed)
			}
		}
		if err == nil && l.unsaved || l.watched(now) || err == nil && (records == nil || record.Outcome == "") {
			continue
		}
		delete(s.steps, key)
	}
}
