package bodyadapter

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1beta1"
	textv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/text/v1beta1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
)

// source is who a task's input comes from, in the words the body's spec trusts: a turn is a person's.
const source = "person"

// maxKey is the most bytes a key of the Body contract has.
const maxKey = 128

const (
	// callWithin bounds one call of the core, and configureWithin the wait for one that is starting.
	callWithin      = 10 * time.Second
	configureWithin = 30 * time.Second
	// forgetWithin bounds one call to forget, which the core answers within 10 s of its own.
	forgetWithin = 30 * time.Second
	// endWithin bounds one attempt to end what a task left.
	endWithin = time.Minute
	// again is the wait before a call the core could not take is made again.
	again = 200 * time.Millisecond
	// quietReadings is how often in a row the body says it has nothing to do before a task without an
	// answer has ended without one.
	quietReadings = 2
	// endReason is the reason of the halt by which the adapter ends what a task left, and haltedByHost
	// who a body says halted it when the halt came over the Body contract.
	endReason    = "The task has ended."
	haltedByHost = "host"
)

// The reasons a task fails with.
const (
	reasonWork         = "a bot on this engine talks in one conversation, and takes no work that a task, a bot or a time started"
	reasonConversation = "a bot on this engine talks in one conversation, and this is another one"
	reasonLost         = "the body no longer knows which conversation it talks in, so it takes no turn"
	reasonModel        = "a bot on this engine takes no model for one task"
	reasonEnvironment  = "a bot on this engine takes no variables for one task"
	reasonHung         = "the body does not answer"
	reasonNoAnswer     = "the body ended the task without an answer"
	reasonStopped      = "the body stopped the task"
)

// session is one session of a body. The Server calls Run and EndLeft one at a time, so its fields
// need no lock, but for what LeftReason reads.
type session struct {
	adapter *Adapter
	// home is whether a task names its conversation.
	home bool
	// spec is the body's spec, serialized.
	spec []byte
	// cursor is the last event of the body that was read.
	cursor uint64

	// said is whether an input was given that EndLeft has to end behind. halt is the number of the
	// halt in hand, ended and resumed how far it got.
	said    bool
	halt    uint64
	ended   bool
	resumed bool

	// without is the tool servers a turn waited for in vain and that are not back, their names by
	// their plugins' names.
	without map[string]string
	// atComputer is whether the last attempt of EndLeft that failed failed at the computer. It is read
	// beside EndLeft.
	atComputer atomic.Bool
}

var (
	_ agentserver.Session = (*session)(nil)
	_ agentserver.Bounded = (*session)(nil)
)

// Run gives the body one task.
func (s *session) Run(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	switch {
	case task.Model != "":
		return v1alpha1.OutcomeFailed, reasonModel
	case len(task.Environment) > 0:
		return v1alpha1.OutcomeFailed, reasonEnvironment
	case s.home && task.Conversation == "":
		return v1alpha1.OutcomeFailed, reasonWork
	}
	number, refused, notice, err := s.say(ctx, task)
	switch {
	case errors.Is(err, errNotSaid):
		return v1alpha1.OutcomeStopped, "stopped by the caller"
	case ctx.Err() != nil:
		s.cancel(task.ID)
		return v1alpha1.OutcomeStopped, "stopped by the caller"
	case err != nil:
		return v1alpha1.OutcomeFailed, err.Error()
	case refused != "":
		return v1alpha1.OutcomeFailed, refused
	}

	if notice != "" {
		emit(v1alpha1.Event{Type: v1alpha1.EventMessage, Text: notice, Notice: true})
	}

	return s.follow(ctx, task.ID, number, emit)
}

// say configures the body and gives it the task's input, unless the task is of a conversation the
// body does not talk in, or the body has no computer. The conversation's name is on the disk before the
// brain hears anything of it. notice is what the caller is to be told of the turn.
func (s *session) say(ctx context.Context, task v1alpha1.TaskRequest) (number uint64, refused, notice string, err error) {
	if err := s.configure(ctx); err != nil {
		return 0, "", "", fmt.Errorf("configure the body: %w", err)
	}
	held, err := readRecord(s.adapter.cfg.StateFile)
	if err != nil {
		return 0, "", "", err
	}
	switch {
	case held == nil:
		heard, err := s.heardBefore(ctx)
		if err != nil {
			return 0, "", "", fmt.Errorf("read the body's record: %w", err)
		}
		if heard {
			return 0, reasonLost, "", nil
		}
	case held.Conversation != "" && held.Conversation != task.Conversation:
		return 0, reasonConversation, "", nil
	}
	text := heardText(task)
	// A task given again is the same input, also where the caller now says more of what came before.
	if held != nil && held.Task == task.ID {
		text = held.Heard
	} else {
		// A task given again may be one the body already hears, which it goes on with either way.
		refused, notice, err = s.connect(ctx)
		if err != nil || refused != "" {
			return 0, refused, "", err
		}
	}
	if err := s.finishLeft(ctx); err != nil {
		return 0, "", "", fmt.Errorf("end behind the turn before: %w", err)
	}
	next := record{Conversation: task.Conversation, Task: task.ID, Heard: text}
	if held != nil {
		next.Forgets = held.Forgets
	}
	if err := writeRecord(s.adapter.cfg.StateFile, next); err != nil {
		return 0, "", "", err
	}
	s.said, s.halt, s.ended, s.resumed = true, 0, false, false
	request := &bodyv1.SayRequest{Key: sayKey(task.ID), Source: source, Heard: &textv1.Heard{Text: text}}
	err = s.retry(ctx, configureWithin, func(ctx context.Context) error {
		answer, err := s.adapter.cfg.Body.Say(ctx, request)
		number = answer.GetInput()

		return err
	})
	if err != nil {
		return 0, "", "", fmt.Errorf("give the body the task: %w", err)
	}

	return number, "", notice, nil
}

// finishLeft does the rest of an EndLeft whose halt is still in force, since a body keeps a halt over a restart
// and an adapter that ended between halting and resuming does not know of it. A halt of anyone else stays.
func (s *session) finishLeft(ctx context.Context) error {
	var halt *bodyv1.HaltState
	err := s.retry(ctx, configureWithin, func(ctx context.Context) error {
		answer, err := s.adapter.cfg.Body.GetStatus(ctx, &bodyv1.GetStatusRequest{})
		halt = answer.GetStatus().GetHalt()

		return err
	})
	if err != nil || !halt.GetHalted() || halt.GetBy() != haltedByHost || halt.GetReason() != endReason {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, endWithin)
	defer cancel()
	if err := s.adapter.cfg.Computer.EndProcesses(ctx); err != nil {
		return fmt.Errorf("end the computer's processes: %w", err)
	}
	if _, err := s.adapter.cfg.Body.Resume(ctx, &bodyv1.ResumeRequest{Number: halt.GetNumber()}); err != nil {
		return fmt.Errorf("let the body go on: %w", err)
	}

	return nil
}

func (s *session) configure(ctx context.Context) error {
	return s.retry(ctx, configureWithin, func(ctx context.Context) error {
		_, err := s.adapter.cfg.Body.Configure(ctx, &bodyv1.ConfigureRequest{Spec: s.spec})

		return explain(err, "Configure")
	})
}

// retry makes call until the core takes it, it refuses it for good, or within has passed. Every call
// of the Body contract can be made again.
func (s *session) retry(ctx context.Context, within time.Duration, call func(context.Context) error) error {
	deadline := time.Now().Add(within)
	for {
		one, cancel := context.WithTimeout(ctx, callWithin)
		err := call(one)
		cancel()
		code := status.Code(err)
		if err == nil || code != codes.Unavailable && code != codes.DeadlineExceeded || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.adapter.hung:
			return errors.New(reasonHung)
		case <-time.After(again):
		}
	}
}

// heardBefore is whether the body's brain has been told anything. Events that are no longer kept may
// have told it, so they count.
func (s *session) heardBefore(ctx context.Context) (bool, error) {
	var last uint64
	err := s.retry(ctx, configureWithin, func(ctx context.Context) error {
		answer, err := s.adapter.cfg.Body.GetStatus(ctx, &bodyv1.GetStatusRequest{})
		last = answer.GetStatus().GetLastEvent()

		return err
	})
	if err != nil || last == 0 {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, configureWithin)
	defer cancel()
	stream, err := s.adapter.cfg.Body.ReadEvents(ctx, &bodyv1.ReadEventsRequest{})
	if err != nil {
		return false, err
	}
	for {
		message, err := stream.Recv()
		if err != nil {
			return false, err
		}
		event := message.GetEvent()
		if message.GetExpired() != nil || event.GetInput().GetInput().GetSaid() != nil {
			return true, nil
		}
		if event.GetId() >= last {
			return false, nil
		}
	}
}

// read is one thing read from the body's events.
type read struct {
	message *bodyv1.ReadEventsResponse
	err     error
}

// events reads the body's events after the cursor into a channel until ctx ends, over a core that
// ends and comes back.
func (s *session) events(ctx context.Context) <-chan read {
	out := make(chan read)
	go func(after uint64) {
		for ctx.Err() == nil {
			stream, err := s.adapter.cfg.Body.ReadEvents(ctx, &bodyv1.ReadEventsRequest{After: after})
			for err == nil {
				var message *bodyv1.ReadEventsResponse
				if message, err = stream.Recv(); err != nil {
					break
				}
				if expired := message.GetExpired(); expired != nil {
					after = expired.GetAfter()
				} else {
					after = message.GetEvent().GetId()
				}
				select {
				case out <- read{message: message}:
				case <-ctx.Done():
					return
				}
			}
			if code := status.Code(err); code != codes.Unavailable && ctx.Err() == nil {
				select {
				case out <- read{err: err}:
				case <-ctx.Done():
				}

				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(again):
			}
		}
	}(s.cursor)

	return out
}

// follow reports what the body does until it answers the input number.
func (s *session) follow(ctx context.Context, task string, number uint64, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	watching, stop := context.WithCancel(ctx)
	defer stop()
	events := s.events(watching)
	tick := time.NewTicker(s.adapter.cfg.StatusEvery)
	defer tick.Stop()
	turn := turn{number: number, calls: map[string]string{}}
	quiet := 0
	for {
		select {
		case <-ctx.Done():
			s.cancel(task)
			return v1alpha1.OutcomeStopped, "stopped by the caller"
		case <-s.adapter.hung:
			return v1alpha1.OutcomeFailed, reasonHung
		case next := <-events:
			if next.err != nil {
				return v1alpha1.OutcomeFailed, "the body's events cannot be read: " + next.err.Error()
			}
			if expired := next.message.GetExpired(); expired != nil {
				s.cursor = expired.GetAfter()
				continue
			}
			event := next.message.GetEvent()
			s.cursor = event.GetId()
			if outcome, reason, done := turn.take(event, emit); done {
				agentserver.Caused(ctx, turn.cause)

				return outcome, reason
			}
		case <-tick.C:
			call, cancel := context.WithTimeout(ctx, callWithin)
			answer, err := s.adapter.cfg.Body.GetStatus(call, &bodyv1.GetStatusRequest{})
			cancel()
			now := answer.GetStatus()
			if err != nil || !now.GetIdle() || now.GetLastEvent() > s.cursor {
				quiet = 0
				continue
			}
			if quiet++; quiet >= quietReadings {
				return v1alpha1.OutcomeFailed, reasonNoAnswer
			}
		}
	}
}

// cancel stops the body's present task.
func (s *session) cancel(task string) {
	ctx, cancel := context.WithTimeout(context.Background(), callWithin)
	defer cancel()
	request := &bodyv1.CancelRequest{Key: cancelKey(task), Reason: "The person stopped the task."}
	if _, err := s.adapter.cfg.Body.Cancel(ctx, request); err != nil {
		// The halt that ends the run stops the task too.
		s.adapter.cfg.Log.Warn("the body did not take a stop", "error", err)
	}
}

// EndLeft halts the body, so a command that ends later starts no step, ends every process in the
// computer but its first, lets the body go on, and answers nil once the body is idle (ADR 0153
// decision 12).
func (s *session) EndLeft() error {
	if !s.said {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), endWithin)
	defer cancel()
	body := s.adapter.cfg.Body
	if s.halt == 0 {
		halted, err := body.Halt(ctx, &bodyv1.HaltRequest{Reason: endReason})
		if err != nil {
			return fmt.Errorf("halt the body: %w", err)
		}
		s.halt = halted.GetNumber()
	}
	if !s.ended {
		err := s.adapter.cfg.Computer.EndProcesses(ctx)
		s.atComputer.Store(err != nil)
		if err != nil {
			return fmt.Errorf("end the computer's processes: %w", err)
		}
		s.ended = true
	}
	if !s.resumed {
		_, err := body.Resume(ctx, &bodyv1.ResumeRequest{Number: s.halt})
		if status.Code(err) == codes.FailedPrecondition {
			// A newer halt is in force: the next attempt halts anew and ends that one.
			s.halt, s.ended = 0, false
		}
		if err != nil {
			return fmt.Errorf("let the body go on: %w", err)
		}
		s.resumed = true
	}
	answer, err := body.GetStatus(ctx, &bodyv1.GetStatusRequest{})
	if err != nil {
		return fmt.Errorf("ask the body: %w", err)
	}
	if !answer.GetStatus().GetIdle() {
		return errors.New("the body is not idle")
	}
	s.said = false

	return nil
}

// LeftWithin is how long a turn waits for the turn before to be ended behind.
func (s *session) LeftWithin() time.Duration { return s.adapter.cfg.LeftWithin }

// LeftReason is why a turn that waited so long fails.
func (s *session) LeftReason() string {
	what := "did not finish"
	if s.atComputer.Load() {
		what = "did not get through at the computer"
	}

	return fmt.Sprintf("the clean-up of the turn before %s within %s, so the turn was not given to the model",
		what, s.adapter.cfg.LeftWithin)
}

// Forget has the body forget the conversation it talks in, after which it takes the first turn of any
// (CONV-3). It fails while a unit of the body still keeps something of it. It holds nothing of any other.
func (s *session) Forget(ctx context.Context, conversation string) error {
	held, err := readRecord(s.adapter.cfg.StateFile)
	if err != nil {
		return err
	}
	if held == nil {
		ctx, cancel := context.WithTimeout(ctx, configureWithin)
		defer cancel()
		heard, err := s.heardBefore(ctx)
		if err != nil || !heard {
			return err
		}

		return errors.New(reasonLost)
	}
	if held.Conversation != conversation {
		return nil
	}
	// A key deletes nothing that came after its first call, so what was said since takes a new one. It
	// is on the disk before the body hears it, so a call that is made again is the same one.
	if held.Task != "" {
		held.Forgets = append(held.Forgets, rand.Text())
		held.Task, held.Heard = "", ""
		if err := writeRecord(s.adapter.cfg.StateFile, *held); err != nil {
			return err
		}
	}
	var keys, units []string
	for _, key := range held.Forgets {
		call, cancel := context.WithTimeout(ctx, forgetWithin)
		answer, err := s.adapter.cfg.Body.Forget(call, &bodyv1.ForgetRequest{Key: key})
		cancel()
		if err != nil {
			return fmt.Errorf("have the body forget the conversation: %w", explain(err, "Forget"))
		}
		if left := answer.GetUnitsLeft(); len(left) > 0 {
			keys, units = append(keys, key), append(units, left...)
		}
	}
	held.Forgets = keys
	if len(keys) == 0 {
		held.Conversation = ""
	}
	if err := writeRecord(s.adapter.cfg.StateFile, *held); err != nil {
		return err
	}
	if len(units) > 0 {
		slices.Sort(units)

		return fmt.Errorf("the body still keeps something of the conversation at %s", strings.Join(slices.Compact(units), ", "))
	}

	return nil
}

// explain words an answer by which the core says that it does not know the called method of the Body
// contract.
func explain(err error, method string) error {
	if status.Code(err) != codes.Unimplemented {
		return err
	}
	said := status.Convert(err).Message()
	if said != "" {
		said = " (the core says: " + said + ")"
	}

	return fmt.Errorf("the body's core does not serve %s of %s%s, so the body's image and the adapter's are of "+
		"different releases of Adam", method, bodyv1.BodyService_ServiceDesc.ServiceName, said)
}

// Close releases nothing: the body goes on without a session.
func (s *session) Close() {}

// heardText is the task's input as the brain hears it.
func heardText(task v1alpha1.TaskRequest) string {
	var parts []string
	for _, in := range task.Opening() {
		text := in.Text
		if in.From != "" {
			text = "From " + in.From + ":\n" + in.Text
		}
		parts = append(parts, text)
	}

	return strings.Join(parts, "\n\n")
}

// sayKey is the task's name, or its digest where the name is longer than a key may be.
func sayKey(task string) string {
	if len(task) <= maxKey {
		return task
	}

	return digest(task)
}

// cancelKey is the key of the stop of a task. The keys of inputs and stops are one set.
func cancelKey(task string) string { return "stop:" + digest(task) }

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))

	return hex.EncodeToString(sum[:])
}
