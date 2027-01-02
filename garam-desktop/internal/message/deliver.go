package message

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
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
	// Once is enough: a chat deleted from here on takes its side Bot with
	// it.
	if s.chatSweep != nil && !s.swept.Load() {
		switch err := s.chatSweep(ctx); {
		case err == nil:
			s.swept.Store(true)
		case !errors.Is(err, ErrUnreachable):
			failed = append(failed, fmt.Errorf("remove what deleted chats left: %w", err))
		}
	}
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
		reply, err := s.stepHeld(ctx, task)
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
	failed = append(failed, s.sendWaiting(ctx))
	failed = append(failed, s.wake(ctx))
	failed = append(failed, s.restChats(ctx))
	failed = append(failed, s.repository.DropOutputs(ctx, s.now().Add(-outputKept)))
	return replies, errors.Join(failed...)
}

// stepHeld steps the head task of of's lane, read with the lane's
// delivery held, since a chat deleted meanwhile takes its tasks with it.
// A lane held already is left to the next pass, so that it holds up no
// other.
func (s *service) stepHeld(ctx context.Context, of Task) (*Message, error) {
	release, held := s.tryHoldLane(of)
	if !held {
		return nil, nil
	}
	defer release()
	heads, err := s.repository.Heads(ctx)
	if err != nil {
		return nil, err
	}
	for _, task := range heads {
		if task.Lane == of.Lane {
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
		waits, err := s.mayBegin(ctx, task)
		if waits {
			// It holds up none of the owner's words behind it.
			return nil, s.giveNext(ctx, task)
		}
		if err != nil {
			return nil, err
		}
		return nil, s.give(ctx, task)
	}
	result, err := s.bots.Read(ctx, task.Lane, id)
	if errors.Is(err, ErrGone) {
		return nil, s.fail(ctx, id, err)
	}
	if err != nil {
		return nil, err
	}
	if !reasonWord.MatchString(result.Reason) {
		result.Reason = ""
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
	if err := s.endGiven(ctx, task, result); err != nil {
		return nil, err
	}
	if result.Restarted && !task.Restarted {
		if err := s.repository.Restarted(ctx, id); err != nil {
			return nil, err
		}
	}
	if result.StoppedForMemory && !task.StoppedForMemory {
		if err := s.repository.StoppedForMemory(ctx, id); err != nil {
			return nil, err
		}
	}
	if result.Began && !task.Began {
		if err := s.repository.Began(ctx, id); err != nil {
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
	// The daemon says this of a login's credential too, which the bot's
	// engine words as it should: only a given key is the hub's to say.
	if result.Reason == reasonCredentialRefused {
		given := false
		if s.engines != nil {
			if given, err = s.engines.GivenKey(ctx, task.Bot); err != nil {
				return nil, err
			}
		}
		result.Reason = ""
		if given {
			result.Reason, result.Text = ReasonKeyRefused, ""
		}
	}
	if result.Failed && !result.Cancelled && result.Reason == "" && s.keySpent != nil {
		spent, err := s.keySpent(ctx, task.Bot)
		if err != nil {
			slog.WarnContext(ctx, "what a bot used of its key was not read", "message", id, "bot", task.Bot, "error", err)
		}
		if spent {
			result.Reason = ReasonKeyLimit
		}
	}
	state := TaskDone
	if result.Failed {
		state = TaskFailed
	}
	var reply *Message
	// Nobody waits for the last words of given work: the bot answers where
	// it was given.
	if !task.Message.givenApart() && (result.Text != "" || result.Failed && result.Reason != "") {
		m, err := s.reply(ctx, task, result)
		if err != nil {
			return nil, err
		}
		if m.Body != "" {
			if m.ID, err = s.saidAlready(ctx, m); err != nil {
				return nil, err
			}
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
	if reply != nil && reply.Recipient == participant.OwnerID && reply.Kind == KindChat {
		// The answer is kept by now and goes out; only the suggestion is lost.
		if err := s.holdSuggestion(ctx, task.Bot, cmp.Or(task.Message.Chat, task.Bot), reply.ID, result.Suggestion); err != nil {
			slog.WarnContext(ctx, "a suggestion was dropped: its setting was not read", "message", id, "bot", task.Bot, "error", err)
		}
	}
	return reply, nil
}

// asks reports whether the task's answer is to come with a suggestion:
// that of a chat the owner wrote, to a bot they did not turn it off for.
func (s *service) asks(ctx context.Context, task Task) (bool, error) {
	m := task.Message
	if m.Kind != KindChat || m.Sender != participant.OwnerID || !m.Own {
		return false, nil
	}
	return s.repository.Suggestions(ctx, task.Bot)
}

// giveNext gives the oldest pending task of held's lane that waits for
// no key.
func (s *service) giveNext(ctx context.Context, held Task) error {
	pending, err := s.repository.Waiting(ctx, held.Bot)
	if err != nil {
		return err
	}
	for _, task := range pending {
		if task.Lane != held.Lane {
			continue
		}
		waits, err := s.mayBegin(ctx, task)
		if waits {
			continue
		}
		if err != nil {
			return err
		}
		return s.give(ctx, task)
	}
	return nil
}

// mayGiveBeside readies the side Bot of the further chat task is of, and
// reports whether the task is to be given to it now.
func (s *service) mayGiveBeside(ctx context.Context, task Task) (bool, error) {
	id := task.Message.ID
	// One the side Bot holds was given by a run that did not record it: it
	// is not written anew, which would end it, nor given to another.
	switch _, err := s.bots.Read(ctx, task.Lane, id); {
	case err == nil:
		return false, s.repository.Given(ctx, id)
	case !errors.Is(err, ErrGone):
		return false, err
	}
	apart := false
	if s.chatBots != nil {
		var err error
		apart, err = s.chatBots(ctx, task.Lane, task.Bot)
		if errors.Is(err, ErrKeysUnread) {
			return false, s.repository.Reason(ctx, id, ReasonModelKeysUnlisted)
		}
		if err != nil {
			return false, err
		}
	}
	if !apart {
		// The next pass gives it in the bot's own lane.
		return false, s.repository.JoinLane(ctx, task.Lane, task.Bot)
	}
	// An earlier turn of the chat that took its turn as the bot ends
	// first: the two are one conversation.
	busy, err := s.repository.ChatWaits(ctx, task.Message.Chat, task.Bot)
	return !busy, err
}

// give gives the bot the pending task, or ends it where it does not
// run.
func (s *service) give(ctx context.Context, task Task) error {
	id := task.Message.ID
	// One whose stop the daemon has not heard is given to nobody.
	if task.StopAsked {
		return nil
	}
	// Nor is one of a bot whose isolation is being switched.
	if _, held := s.switching.Load(task.Bot); held {
		return nil
	}
	if task.Lane != task.Bot {
		if may, err := s.mayGiveBeside(ctx, task); err != nil || !may {
			return err
		}
	}
	if m := task.Message; m.Woke != nil && (m.given() == nil || m.byWorkers() != nil) {
		may, err := s.stillWakes(ctx, task)
		if err != nil || !may {
			return err
		}
	}
	unread := 0
	if !task.Message.givenApart() {
		var err error
		if unread, err = s.repository.Unread(ctx, task.Bot); err != nil {
			return err
		}
	}
	content, err := s.content(ctx, task.Message, unread)
	if err != nil {
		return err
	}
	files, err := s.uploads(ctx, task.Message)
	if err != nil {
		return err
	}
	suggest, err := s.asks(ctx, task)
	if err != nil {
		return err
	}
	away := task.Sends().Away()
	given := Given{
		Content: content, Files: files, Suggest: suggest, SandboxOnly: away,
		// A held back reason of any kind is words the owner did not give here.
		ScreenConfirmed: task.Message.Here && task.Sends() == 0,
	}
	if err := s.converse(ctx, task, &given); err != nil {
		return err
	}
	if away && s.keptHere != nil {
		// Last, since what a bot may have at work changes meanwhile. The
		// daemon holds SandboxOnly from here on.
		kept, err := s.keptHere(ctx, task.Bot)
		if err != nil {
			return err
		}
		if kept {
			return s.notRun(ctx, id, ReasonNotBegun)
		}
	}
	// Kept before the daemon holds the task, which may ask at once.
	now, err := s.isolationOf(ctx, task.Bot)
	switch {
	case err == nil:
		if err := s.repository.KeepTurnUnder(ctx, id, now); err != nil {
			return err
		}
	case !errors.Is(err, ErrIsolationUnstated):
		return err
	}
	if work := task.Message.given(); work != nil && s.givenStill != nil {
		may, err := s.givenStill(ctx, task.Bot, id, *work)
		if err != nil {
			return err
		}
		if !may {
			return s.notRun(ctx, id, ReasonNotBegun)
		}
	}
	// Last of all: garam counts the turn as at work from here on.
	if begins, err := s.begins(ctx, task); err != nil || !begins {
		return err
	}
	var over []int64
	given.Content, over = s.withWorkersTold(ctx, task, given.Content)
	given.Content = s.telling(task.Bot, id, given.Content)
	err = s.bots.Give(ctx, task.Lane, id, given)
	switch {
	// A given identifier is one an earlier run gave and did not
	// record.
	case err == nil, errors.Is(err, ErrGiven):
		if err := s.repository.Given(ctx, id); err != nil {
			return err
		}
		return s.repository.DropWakeEvents(ctx, over)
	case errors.Is(err, ErrNoSandboxOnly):
		return s.notRun(ctx, id, ReasonNotBegun)
	case errors.Is(err, ErrGone), errors.Is(err, ErrRefused):
		return s.fail(ctx, id, err)
	}
	return err
}

// Turns implements Service.
func (s *service) Turns(ctx context.Context, bot string) ([]string, error) {
	waiting, err := s.repository.Waiting(ctx, bot)
	if err != nil {
		return nil, err
	}
	var turns []string
	running, err := s.repository.InHand(ctx, bot)
	if err != nil {
		return nil, err
	}
	// One in hand, where it is given, is not among those that wait.
	for _, task := range running {
		if task.State == TaskGiven {
			turns = append(turns, task.Message.ID)
		}
	}
	for _, task := range waiting {
		turns = append(turns, task.Message.ID)
	}
	return turns, nil
}

// HoldTurns implements Service.
func (s *service) HoldTurns(bots []string) (release func()) {
	for _, bot := range bots {
		s.switching.Store(bot, true)
		// A task being given now is given before this returns.
		s.hold(bot)()
	}
	return func() {
		for _, bot := range bots {
			s.switching.Delete(bot)
		}
	}
}

// content is the input the task of m gives its bot. A request from
// outside goes with the owner's instruction alone: no quote and no word
// of the mail that waits, which the Bot that does it cannot read.
func (s *service) content(ctx context.Context, m Message, unread int) (string, error) {
	if m.Outside != "" {
		return outsideInput(m.Sender, m.Body, m.Outside, m.OutsideCut), nil
	}
	if by := m.byWorkers(); by != nil {
		return s.workersContent(ctx, m, by, unread)
	}
	body, err := s.quoting(ctx, m)
	if err != nil {
		return "", err
	}
	about, err := s.aboutWorker(ctx, m.AboutWorker)
	if err != nil {
		return "", err
	}
	own := about + m.Body
	body, said := about+body, own
	note := m.CardNote
	// A message that answers no card may carry garam's line on earlier
	// ones, and is still told of the card that is open.
	if m.Card == "" && s.openCard != nil && m.Kind == KindChat && m.Sender == participant.OwnerID && m.Own {
		open, err := s.openCard(ctx, m.Recipient, cmp.Or(m.Chat, m.Recipient))
		if err != nil {
			return "", err
		}
		if open {
			note = strings.TrimPrefix(note+"\n\n"+OpenCardNote, "\n\n")
		}
	}
	if note != "" {
		body, said = note+"\n\n"+body, note+"\n\n"+own
	}
	sender := m.Sender
	// A wake sent again is garam's line still, and holds no Woke.
	if m.Woke != nil || m.Wake && m.Card == "" {
		sender = lineSender
	}
	content := input(sender, body, unread)
	// A message near the longest a task takes goes without its quote,
	// and then without garam's line.
	if !s.bots.Fits(content) {
		content = input(sender, said, unread)
	}
	if !s.bots.Fits(content) {
		content = input(sender, own, unread)
	}
	return content, nil
}

// mayBegin says whether the task must wait to begin. behindGiven may
// have it wait. One that started by itself waits while the stop switch
// is on, as one whose stop the daemon refused is not asked to stop any
// more. An automation's and given work wait where their bot was given a
// model key its engine has not started on, as they would run on the
// login the key was given in place of. One the owner runs again is the
// owner's press, and does not, as one that answers a card does not. A
// request from outside is not asked about here: the Bot that does it is
// another, and Bots decides for it.
func (s *service) mayBegin(ctx context.Context, task Task) (waits bool, err error) {
	if err := s.maySelfStart(ctx, task.Message); err != nil {
		if errors.Is(err, ErrStopped) {
			return true, nil
		}
		return false, err
	}
	if behind, err := s.behindGiven(ctx, task); err != nil || behind {
		return behind, err
	}
	if task.Message.given() != nil {
		return s.keyWaits(ctx, task.Bot)
	}
	if task.Message.Automation == "" || task.Message.RepliedTo != "" || task.Message.Card != "" || task.Message.Outside != "" {
		return false, nil
	}
	return s.keyWaits(ctx, task.Bot)
}

// keyWaits says whether bot was given a model key its engine has not
// started on.
func (s *service) keyWaits(ctx context.Context, bot string) (bool, error) {
	if s.engines == nil {
		return false, nil
	}
	runs, err := s.engines.RunsUnattended(ctx, bot)
	if err != nil || runs {
		return false, err
	}
	return s.engines.GivenKey(ctx, bot)
}

// notRun ends the task id, which was given to nobody, for reason.
func (s *service) notRun(ctx context.Context, id, reason string) error {
	if err := s.repository.Ended(ctx, id, s.now()); err != nil {
		return err
	}
	_, err := s.repository.Finish(ctx, id, TaskFailed, reason, nil)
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
	m.Marks = task.Sends()
	return m, nil
}

// saidAlready answers the identifier of the chat of reply's turn that
// says the same as reply does but for the space around it, or reply's
// own where there is none.
func (s *service) saidAlready(ctx context.Context, reply Message) (string, error) {
	if reply.Kind != KindChat || reply.Recipient != participant.OwnerID {
		return reply.ID, nil
	}
	said, err := s.repository.TurnChats(ctx, reply.RepliedTo, reply.Recipient)
	if err != nil {
		return "", err
	}
	for _, m := range slices.Backward(said) {
		if strings.TrimSpace(m.Body) == strings.TrimSpace(reply.Body) {
			return m.ID, nil
		}
	}
	return reply.ID, nil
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
	if reason == ReasonKeyLimit {
		return "[The task did not finish: the tokens a day that the bot may use of its model key are used up. " +
			"Ask again once the next day by UTC has begun.]"
	}
	if reason == ReasonNoSandbox {
		return "[The task did not finish: it began on another of the owner's devices, and the bot runs without isolation now. " +
			"The owner can ask again at the PC.]"
	}
	if reason == ReasonKeyRefused {
		return "[The task did not finish: the provider refused its model key. " +
			"Ask again once the person has given it a key that works.]"
	}
	if reason == ReasonOutOfMemory {
		return "[The task did not finish: it was stopped as memory ran short. " +
			"Ask again, with less at once.]"
	}
	if reason == ReasonOrganizationRefused || reason == ReasonOrganizationStopped {
		return "[The task was not started: the organization the bot works for does not let it do this now.]"
	}
	return "[The task failed: " + reason + ".]"
}

// fail ends a task the daemon will not run, keeping the word of a
// Refused, and answers its reason, so that it is reported.
func (s *service) fail(ctx context.Context, id string, reason error) error {
	if err := s.repository.Ended(ctx, id, s.now()); err != nil {
		return errors.Join(reason, err)
	}
	if _, err := s.repository.Finish(ctx, id, TaskFailed, reasonOf(reason), nil); err != nil {
		return errors.Join(reason, err)
	}
	return reason
}

func (s *service) take(ctx context.Context, task Task) error {
	if err := s.bots.Take(ctx, task.Lane, task.Message.ID); err != nil {
		return err
	}
	return s.repository.Taken(ctx, task.Message.ID)
}
