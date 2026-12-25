package message

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Deliver implements Service. One bot's failure does not hold up
// another's task.
func (s *service) Deliver(ctx context.Context) ([]Message, error) {
	heads, err := s.repository.Heads(ctx)
	if err != nil {
		return nil, err
	}
	var replies []Message
	var failed []error
	owed, err := s.repository.StopsOwed(ctx)
	if err != nil {
		return nil, err
	}
	for _, task := range owed {
		failed = append(failed, waits(task, s.stopOwed(ctx, task)))
	}
	if len(owed) > 0 {
		// A stop may have ended or given a task.
		if heads, err = s.repository.Heads(ctx); err != nil {
			return nil, err
		}
	}
	for _, task := range heads {
		reply, err := s.stepHeld(ctx, task.Bot)
		if reply != nil {
			replies = append(replies, *reply)
		}
		failed = append(failed, waits(task, err))
	}
	untaken, err := s.repository.Untaken(ctx)
	if err != nil {
		return replies, errors.Join(append(failed, err)...)
	}
	for _, task := range untaken {
		failed = append(failed, waits(task, s.take(ctx, task)))
	}
	failed = append(failed, s.repository.DropOutputs(ctx, s.now().Add(-outputKept)))
	return replies, errors.Join(failed...)
}

// stepHeld steps the bot's head task, read with its delivery held, since
// a chat deleted meanwhile takes its tasks with it. A bot held already is
// left to the next pass, so that it holds up no other.
func (s *service) stepHeld(ctx context.Context, bot string) (*Message, error) {
	mu := s.delivery(bot)
	if !mu.TryLock() {
		return nil, nil
	}
	defer mu.Unlock()
	heads, err := s.repository.Heads(ctx)
	if err != nil {
		return nil, err
	}
	for _, task := range heads {
		if task.Bot == bot {
			return s.step(ctx, task)
		}
	}
	return nil, nil
}

// waits drops the error of a daemon that cannot be asked now.
func waits(task Task, err error) error {
	if err == nil || errors.Is(err, ErrUnreachable) {
		return nil
	}
	return fmt.Errorf("deliver %s to %s: %w", task.Message.ID, task.Bot, err)
}

// step gives a pending task, or reads a given one and keeps the reply
// of one that ended.
func (s *service) step(ctx context.Context, task Task) (*Message, error) {
	id := task.Message.ID
	if task.State == TaskPending {
		// One whose stop the daemon has not heard is given to nobody.
		if task.StopAsked {
			return nil, nil
		}
		runs, waits, err := s.mayBegin(ctx, task)
		if err != nil || waits {
			return nil, err
		}
		if !runs {
			return nil, s.notRun(ctx, id)
		}
		unread, err := s.repository.Unread(ctx, task.Bot)
		if err != nil {
			return nil, err
		}
		body, err := s.quoting(ctx, task.Message)
		if err != nil {
			return nil, err
		}
		content := input(task.Message.Sender, body, unread)
		// A message near the longest a task takes goes without its quote.
		if !s.bots.Fits(content) {
			content = input(task.Message.Sender, task.Message.Body, unread)
		}
		files, err := s.uploads(ctx, task.Message)
		if err != nil {
			return nil, err
		}
		err = s.bots.Give(ctx, task.Bot, id, content, files)
		switch {
		// A given identifier is one an earlier run gave and did not
		// record.
		case err == nil, errors.Is(err, ErrGiven):
			return nil, s.repository.Given(ctx, id)
		case errors.Is(err, ErrGone), errors.Is(err, ErrRefused):
			return nil, s.fail(ctx, id, err)
		}
		return nil, err
	}
	result, err := s.bots.Read(ctx, task.Bot, id)
	if errors.Is(err, ErrGone) {
		return nil, s.fail(ctx, id, err)
	}
	if err != nil {
		return nil, err
	}
	if !reasonWord.MatchString(result.Reason) {
		result.Reason = ""
	}
	// One the daemon holds and has not begun is judged again, and one it
	// ended for that says why.
	if !task.StopAsked && !task.Started && result.Started.IsZero() && (!result.Ended || result.Cancelled) {
		runs, waits, err := s.mayBegin(ctx, task)
		switch {
		case err != nil:
			return nil, err
		case !runs && !waits && !result.Ended:
			return nil, s.bots.Stop(ctx, task.Bot, id)
		case !runs && !waits:
			result.Failed, result.Reason = true, ReasonAutomationOnLogin
		}
	}
	if !task.Started && !result.Started.IsZero() {
		if err := s.repository.Started(ctx, id, result.Started); err != nil {
			return nil, err
		}
	}
	if result.MovedTo != "" && result.MovedTo != task.MovedTo {
		if err := s.repository.Moved(ctx, id, result.MovedTo); err != nil {
			return nil, err
		}
	}
	if !result.NewsAt.IsZero() && !result.NewsAt.Equal(task.NewsAt) {
		if err := s.repository.News(ctx, id, result.NewsAt); err != nil {
			return nil, err
		}
	}
	if !result.Ended {
		if result.Reason == task.Reason {
			return nil, nil
		}
		return nil, s.repository.Reason(ctx, id, result.Reason)
	}
	// The steps are read once more before the result is taken, which
	// drops them at the daemon. They are only shown, so a failure to read
	// them does not hold the result back.
	if err := s.readSteps(ctx, task); err != nil && !errors.Is(err, ErrGone) {
		slog.WarnContext(ctx, "the last steps of a work were not read", "message", id, "bot", task.Bot, "error", err)
	}
	// A task that ended by itself before the stop reached it was not
	// stopped.
	stopped := task.StopAsked && result.Cancelled
	if task.StopAsked && !stopped {
		if err := s.repository.AskStop(ctx, id, false); err != nil {
			return nil, err
		}
	}
	if stopped {
		result.Failed, result.Reason = false, ""
	}
	state := TaskDone
	if result.Failed {
		state = TaskFailed
	}
	var reply *Message
	if result.Text != "" || result.Failed && result.Reason != "" {
		m, err := s.reply(ctx, task, result)
		if err != nil {
			return nil, err
		}
		if m.Body != "" {
			reply = &m
		}
	}
	// The result is kept before it is taken, so none is lost.
	if err := s.repository.Ended(ctx, id, s.now()); err != nil {
		return nil, err
	}
	kept, err := s.repository.Finish(ctx, id, state, result.Reason, reply)
	if err != nil || !kept {
		return nil, err
	}
	return reply, nil
}

// mayBegin says whether the task may begin now. An automation's may
// where its bot's engine runs on an API key (ADR-0377), and waits where
// the bot was given one that it has not started on. One the owner
// runs again is the owner's press, and may.
func (s *service) mayBegin(ctx context.Context, task Task) (runs, waits bool, err error) {
	if s.engines == nil || task.Message.Automation == "" || task.Message.RepliedTo != "" {
		return true, false, nil
	}
	runs, err = s.engines.RunsUnattended(ctx, task.Bot)
	if err != nil || runs {
		return runs, false, err
	}
	waits, err = s.engines.GivenKey(ctx, task.Bot)
	return false, waits, err
}

// notRun ends the automation's task id, which was given to nobody, as
// its bot runs on a login.
func (s *service) notRun(ctx context.Context, id string) error {
	if err := s.repository.Ended(ctx, id, s.now()); err != nil {
		return err
	}
	_, err := s.repository.Finish(ctx, id, TaskFailed, ReasonAutomationOnLogin, nil)
	return err
}

// uploads reads the bytes of the files m carries, in the order they
// were attached. A task's message is read without its file list, so the
// files are read until there is none.
func (s *service) uploads(ctx context.Context, m Message) ([]Upload, error) {
	var files []Upload
	for i := 0; ; i++ {
		f, err := s.repository.File(ctx, m.ID, i)
		if errors.Is(err, ErrNoFile) {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read file %d of %s: %w", i, m.ID, err)
		}
		files = append(files, f)
	}
}

// reply is a task's result in the conversation that started it. To a
// bot it is mail, which wakes nobody and which that conversation
// still shows. A bot is told in it why the task failed; a person reads
// that beside the message they sent (Entry.Reason), and so gets none
// where the bot said nothing.
func (s *service) reply(ctx context.Context, task Task, result Result) (Message, error) {
	to, err := s.participants.Resolve(ctx, task.Message.Sender)
	if err != nil {
		return Message{}, errorx.Wrap(err, fmt.Sprintf("find the sender %q", task.Message.Sender))
	}
	kind, text := KindChat, result.Text
	if to.Kind == participant.KindBot {
		kind = KindMail
		if result.Failed && result.Reason != "" {
			text = strings.TrimSpace(text + "\n\n" + whyFailed(result.Reason))
		}
	}
	m := s.message(kind, task.Bot, to.ID, text, task.Message.ID)
	m.Chain, m.Depth, m.Result = task.Message.Chain, task.Message.Depth+1, true
	return m, nil
}

// reasonWord is the form of every reason a daemon names (MSG-12). What
// has another form is no reason: it is kept and told to a bot as it is.
var reasonWord = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,63}$`)

// whyFailed says to a bot why the task it gave failed.
func whyFailed(reason string) string {
	if reason == ReasonSignInLost {
		return "[The task did not finish: the login its AI account runs on ended after the task had used a tool. " +
			"It is not run again by itself. Once the person has signed in, ask again for what is left.]"
	}
	return "[The task failed: " + reason + ".]"
}

// fail ends a task the daemon will not run, and answers its reason, so
// that it is reported.
func (s *service) fail(ctx context.Context, id string, reason error) error {
	if err := s.repository.Ended(ctx, id, s.now()); err != nil {
		return errors.Join(reason, err)
	}
	if _, err := s.repository.Finish(ctx, id, TaskFailed, "", nil); err != nil {
		return errors.Join(reason, err)
	}
	return reason
}

func (s *service) take(ctx context.Context, task Task) error {
	if err := s.bots.Take(ctx, task.Bot, task.Message.ID); err != nil {
		return err
	}
	return s.repository.Taken(ctx, task.Message.ID)
}
