package daemon

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// The directories of the state directory that hold the Bots' messages, one directory per Bot in each:
// the inboxes the host child reads, and the records it and the daemon keep.
const (
	inboxName    = "inbox"
	messagesName = "messages"
)

// InboxDir is where the state directory stateDir holds the Bots' inboxes.
func InboxDir(stateDir string) string { return filepath.Join(stateDir, inboxName) }

// MessagesDir is where the state directory stateDir holds the Bots' message records.
func MessagesDir(stateDir string) string { return filepath.Join(stateDir, messagesName) }

func (s *service) GiveMessage(name, id string, given v1alpha1.NewMessage) (v1alpha1.Message, error) {
	content, env, files := given.Content, given.Environment, given.Files
	switch {
	case !bot.ValidTaskID(id):
		return v1alpha1.Message{}, fmt.Errorf("%w: %q is not a message identifier", ErrInvalidRequest, id)
	case content == "" || len(content) > bot.MaxMessage:
		return v1alpha1.Message{}, fmt.Errorf("%w: content is 1 to %d bytes", ErrInvalidRequest, bot.MaxMessage)
	}
	// What it says names a variable at most, never a value (MSG-9).
	if err := agent.CheckEnvironment(env); err != nil {
		return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	// What it says names a file's position at most, never its name or content (MSG-10).
	if err := v1alpha1.CheckFiles(files); err != nil {
		return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	// What it says repeats neither (MSG-16).
	if err := agent.CheckTurn(given.Conversation, given.Earlier); err != nil {
		return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.recordsLocked(name)
	if err != nil {
		return v1alpha1.Message{}, err
	}
	at := s.clock()
	// The record comes first, so the host child never runs a message whose result it has nowhere to keep.
	if err := records.Create(id, at); errors.Is(err, bot.ErrMessageHeld) {
		return v1alpha1.Message{}, fmt.Errorf("%w: %s", ErrMessageHeld, id)
	} else if err != nil {
		return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	// The identifier was forgotten and given again.
	s.forgetStepsLocked(name, id)
	// The files come before the inbox file, so the host child never finds a message whose files are
	// not kept (MSG-10).
	inbox := filepath.Join(InboxDir(s.opts.StateDir), name)
	err = s.keepFilesLocked(name, id, files)
	if err == nil && given.Suggest {
		err = records.AsksSuggestion(id)
	}
	if err == nil && given.SandboxOnly {
		err = records.ForSandboxAlone(id)
	}
	if err == nil && given.ScreenConfirmed {
		err = records.ConfirmsScreen(id)
	}
	if err == nil && given.GitHubRefused {
		err = records.RefusesGitHub(id)
	}
	if err == nil && given.Conversation != "" {
		err = records.TurnOf(id, given.Conversation, given.Earlier)
	}
	if err == nil {
		err = os.MkdirAll(inbox, 0o770)
	}
	if err == nil {
		err = bot.PutMessage(inbox, id, strings.NewReader(content))
	}
	if err != nil {
		return v1alpha1.Message{}, fmt.Errorf("%w: %v", ErrNotKept, errors.Join(err, s.dropFilesLocked(name, id), records.Remove(id)))
	}
	if len(env) > 0 {
		if s.environments[name] == nil {
			s.environments[name] = map[string]map[string]string{}
		}
		s.environments[name][id] = maps.Clone(env)
	}
	return v1alpha1.Message{ID: id, State: v1alpha1.MessageWaiting, GivenAt: at}, nil
}

// MessageEnvironment is asked for as the message's task is given to the adapter, so it keeps that the
// task began: a removal of its records then knows that the adapter may run it.
func (s *service) MessageEnvironment(name, id string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.recordsLocked(name)
	if err != nil {
		return map[string]string{}, nil
	}
	record, err := records.Get(id)
	if errors.Is(err, bot.ErrNoMessage) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	// A task once done is never given again, so its variables are held no longer (interface 9's ENV-2).
	if record.Outcome != "" {
		s.forgetEnvironmentLocked(name, id)
		return nil, fmt.Errorf("%w: %s", ErrMessageDone, id)
	}
	// A message asked to stop begins no task again, a restarted host's included (STEPS-4).
	if slices.Contains(s.stoppingLocked(name), id) {
		if err := s.endStoppedLocked(records, name, id); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", ErrMessageDone, id)
	}
	// Every run of the task asks first, one after a restart of the daemon or on another account included.
	if decl, ok := s.botLocked(name); record.SandboxOnly && ok && s.unsandboxedLocked(decl) {
		if err := s.endLocked(records, name, id, records.FinishNoSandbox(id, s.clock())); err != nil {
			return nil, err
		}
		s.log.Info("a message for a sandbox alone ended: the bot's workspace has none", "bot", name, "task", id)
		return nil, fmt.Errorf("%w: %s", ErrMessageDone, id)
	}
	// What holds a Bot's tasks holds those of the Bots that work for it.
	lead, _ := s.leadLocked(name)
	if s.holding[name] > 0 || s.holding[lead] > 0 {
		return nil, fmt.Errorf("%w: %s begins no task while records of it are removed", ErrNotKept, name)
	}
	if (s.moving[name] > 0 || s.moving[lead] > 0) && record.StartedAt == nil {
		return nil, fmt.Errorf("%w: %s begins no task before its workspace is made anew", ErrNotKept, name)
	}
	if err := records.Start(id, s.clock().UTC()); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	env := maps.Clone(s.environments[name][id])
	if env == nil {
		env = map[string]string{}
	}
	return env, nil
}

// forgetEnvironmentLocked forgets the variables of the message id of the Bot name. s.mu is held.
func (s *service) forgetEnvironmentLocked(name, id string) {
	delete(s.environments[name], id)
	if len(s.environments[name]) == 0 {
		delete(s.environments, name)
	}
}

func (s *service) Message(name, id string) (v1alpha1.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, record, err := s.recordLocked(name, id)
	if err != nil {
		return v1alpha1.Message{}, err
	}
	m := message(record)
	m.NewsAt = s.newsLocked(records, name, id)
	if bot, ok := s.botLocked(name); ok && record.Outcome == "" && !s.runsLocked(records, name, id) {
		m.Reason = s.waitReasonLocked(bot)
	}
	m.MovedTo = s.movedToLocked(name, record.Moved())
	if record.Outcome == agent.OutcomeCompleted && !record.Taken {
		m.Suggestion = s.suggestions[name][id]
	}
	return m, nil
}

// movedToLocked is the name of the account a message moved to, empty where there is none or the place holds
// it no longer. s.mu is held.
func (s *service) movedToLocked(name, account string) string {
	decl, ok := s.botLocked(name)
	if account == "" || !ok {
		return ""
	}
	list, err := s.opts.Accounts.List(decl.Spec.Agent.Harness)
	if err != nil {
		s.log.Warn("the account a message moved to was not named", "bot", name, "error", err)
		return ""
	}
	for _, a := range list {
		if a.ID == account {
			return a.Label
		}
	}

	return ""
}

// runsLocked reports whether the task of the Bot's message runs now: it is the one in hand, the guard let
// it run, and its workspace was not stopped over its login since. s.mu is held.
func (s *service) runsLocked(records *bot.MessageRecords, name, id string) bool {
	if s.activity[name].message() != id || !s.ranOn[name].letRun {
		return false
	}
	stopped, _, err := records.CutShort(id)

	return err == nil && !stopped
}

func (s *service) TakeMessage(name, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, record, err := s.recordLocked(name, id)
	if err != nil {
		return err
	}
	if record.Outcome == "" {
		return fmt.Errorf("%w: %s", ErrMessageNotDone, id)
	}
	// The inbox may still hold a message whose end its host has not acknowledged.
	if err := bot.DropMessage(filepath.Join(InboxDir(s.opts.StateDir), name), id); err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	s.forgetEnvironmentLocked(name, id)
	delete(s.suggestions[name], id)
	if err := s.dropFilesLocked(name, id); err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	if err := records.Take(id); err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	s.forgetStepsLocked(name, id)
	return nil
}

// TakeSuggestion holds the suggestion of a message that asked for one and is not done yet.
func (s *service) TakeSuggestion(instance, name, id string, said hosting.Suggestion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return err
	}
	_, record, err := s.recordLocked(name, id)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !record.Suggest || record.Outcome != "" {
		return nil
	}
	if s.suggestions[name] == nil {
		s.suggestions[name] = map[string]string{}
	}
	s.suggestions[name][id] = said.Text
	return nil
}

// HoldTasks lets no message of the Bot name begin a task until release is called: its host is told to
// ask again.
func (s *service) HoldTasks(name string) (release func()) { return s.hold(s.holding, name) }

// Busy reports whether the Bot name has a task in hand.
func (s *service) Busy(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activity[name].busy()
}

// HoldNewTasks is HoldTasks for the messages of no task yet: the host of one that began may ask again.
func (s *service) HoldNewTasks(name string) (release func()) { return s.hold(s.moving, name) }

func (s *service) hold(holds map[string]int, name string) (release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	holds[name]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if holds[name]--; holds[name] == 0 {
			delete(holds, name)
		}
	}
}

// TasksBegun are the messages of the Bot name whose task began and has no end yet: the host may be another than
// the one that began it.
func (s *service) TasksBegun(name string) []string {
	return bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name)).Unfinished()
}

func (s *service) KeepTaskEnd(name string, events []agent.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.recordsLocked(name)
	kept := false
	if err == nil {
		kept, err = records.KeepEnd(events)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	if !kept {
		s.log.Info("the end that a bot's workspace kept of a task is dropped: its message has its end already or was forgotten", "bot", name)
	}

	return nil
}

func (s *service) TaskInHand(name string, begun []string) bool {
	s.mu.Lock()
	busy := s.activity[name].busy()
	s.mu.Unlock()
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name))

	return busy || slices.ContainsFunc(begun, func(id string) bool {
		record, err := records.Get(id)

		return err == nil && record.Outcome == "" || err != nil && !errors.Is(err, bot.ErrNoMessage)
	})
}

// Forgotten is what is to be removed of messages that are forgotten.
type Forgotten struct {
	// Runs are the identifiers the messages' tasks may have run under, none where the Bot was given none
	// of them.
	Runs []string
	// Began are the runs that were made of the messages and of the other turns of Conversations, each of which
	// a harness may hold words of.
	Began []string
	// Conversations are the conversations the messages are turns of. A harness's record of one is one for
	// all its turns, so it goes whole (MSG-16).
	Conversations []string
	// MayRun says that the adapter may run a task of one still, or of another turn of Conversations.
	MayRun bool
}

// EndForgottenMessages ends the messages of the Bot name whose records are to be removed, so that no
// task of one begins, and answers what is to be removed of them (MSG-13). A task of one in hand is
// ended with it, and a pending stop then completes as at any task's end. Where the adapter may run one
// still while the Bot works on a task that is none of them, which ending that run would cut, they are
// refused and none is ended. Another turn of their conversation that waits loses what it carries of
// what was said before.
func (s *service) EndForgottenMessages(name string, ids []string) (forgotten Forgotten, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.recordsLocked(name)
	if err != nil {
		return Forgotten{}, err
	}
	for _, id := range ids {
		if !bot.ValidTaskID(id) {
			return Forgotten{}, fmt.Errorf("%w: %q is not a message identifier", ErrInvalidRequest, id)
		}
	}
	a := s.activity[name]
	held := make([]bot.MessageRecord, 0, len(ids))
	inHand := false
	for _, id := range ids {
		record, err := records.Get(id)
		if errors.Is(err, bot.ErrNoMessage) {
			continue
		}
		if err != nil {
			return Forgotten{}, fmt.Errorf("%w: %v", ErrNotKept, err)
		}
		held = append(held, record)
		if record.Outcome == "" && a.message() == id {
			inHand, forgotten.MayRun = true, true
		}
		mayRun, err := mayRunStill(records, record)
		if err != nil {
			return Forgotten{}, err
		}
		forgotten.MayRun = forgotten.MayRun || mayRun
		if c := record.Conversation; c != "" && !slices.Contains(forgotten.Conversations, c) {
			forgotten.Conversations = append(forgotten.Conversations, c)
		}
	}
	turns, err := records.TurnsOf(forgotten.Conversations)
	if err != nil {
		return Forgotten{}, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	for _, turn := range turns {
		mayRun, err := mayRunStill(records, turn)
		if err != nil {
			return Forgotten{}, err
		}
		forgotten.MayRun = forgotten.MayRun || mayRun || a.message() == turn.ID
		if !slices.Contains(ids, turn.ID) {
			forgotten.Began = append(forgotten.Began, turn.Began()...)
		}
	}
	if forgotten.MayRun && a.busy() && !inHand {
		return Forgotten{}, fmt.Errorf("%w: %s works on another task, so a task that may run still cannot be ended yet", ErrNotKept, name)
	}
	for _, record := range held {
		// The host may set a message aside after its records were last removed.
		if err := bot.DropMessage(filepath.Join(InboxDir(s.opts.StateDir), name), record.ID); err != nil {
			return Forgotten{}, fmt.Errorf("%w: %v", ErrNotKept, err)
		}
		delete(s.suggestions[name], record.ID)
		forgotten.Runs = append(forgotten.Runs, records.RunsOf(record.ID)...)
		forgotten.Began = append(forgotten.Began, record.Began()...)
		if record.Outcome == "" {
			if err := records.Finish(record.ID, agent.OutcomeStopped, "", s.clock()); err != nil {
				return Forgotten{}, fmt.Errorf("%w: %v", ErrNotKept, err)
			}
		}
	}
	for _, turn := range turns {
		if turn.Earlier == "" || slices.Contains(ids, turn.ID) {
			continue
		}
		if err := records.DropEarlier(turn.ID); err != nil {
			return Forgotten{}, fmt.Errorf("%w: %v", ErrNotKept, err)
		}
	}
	if s.stops[name] == stopPending && !a.busy() && slices.Contains(ids, s.awaited[name]) {
		s.completeStopLocked(name)
	}
	if inHand {
		a.cancel(s.clock())
		delete(s.ranOn, name)
		if s.stops[name] == stopPending {
			s.completeStopLocked(name)
		} else {
			s.writeStatus(s.objects[v1alpha1.KindBot+"/"+name])
		}
		s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
	}
	return forgotten, nil
}

// mayRunStill reports whether the adapter may run a task of the message of record still. A task stopped is
// no proof that the adapter's run of it has returned.
func mayRunStill(records *bot.MessageRecords, record bot.MessageRecord) (bool, error) {
	if record.StartedAt == nil || record.Outcome != "" && record.Outcome != agent.OutcomeStopped {
		return false, nil
	}
	if record.DoneAt == nil {
		return true, nil
	}
	returned, err := records.RanAfter(*record.DoneAt)
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrNotKept, err)
	}

	return !returned, nil
}

// LoginStops keeps that the Bot's workspace is about to be stopped over its engine's login, so that a
// task it cuts short after a tool call is not run again (bot ADR 0109). It is called with any lock held,
// and the workspace is stopped whatever comes of it.
func LoginStops(stateDir, name string) error {
	return bot.NewMessageRecords(filepath.Join(MessagesDir(stateDir), name)).LoginStops()
}

// recordsLocked is the message records of the Bot name. s.mu is held.
func (s *service) recordsLocked(name string) (*bot.MessageRecords, error) {
	if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; !ok {
		return nil, fmt.Errorf("%w: no object %s/%s", ErrNotFound, v1alpha1.KindBot, name)
	}
	return bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name)), nil
}

// recordLocked is the record the Bot name holds under id, one its client has not taken. s.mu is held.
func (s *service) recordLocked(name, id string) (*bot.MessageRecords, bot.MessageRecord, error) {
	records, err := s.recordsLocked(name)
	if err != nil {
		return nil, bot.MessageRecord{}, err
	}
	notHeld := fmt.Errorf("%w: %s holds no message %q", ErrNotFound, name, id)
	if !bot.ValidTaskID(id) {
		return nil, bot.MessageRecord{}, notHeld
	}
	record, err := records.Get(id)
	if errors.Is(err, bot.ErrNoMessage) || record.Taken {
		return nil, bot.MessageRecord{}, notHeld
	}
	return records, record, err
}

// message is a record as the API answers it, its outcome in ACT-4's words.
func message(r bot.MessageRecord) v1alpha1.Message {
	m := v1alpha1.Message{ID: r.ID, State: v1alpha1.MessageWaiting, GivenAt: r.GivenAt, Restarted: r.Restarted, ConversationStarted: r.ConversationStarted}
	if r.StartedAt != nil {
		started := r.StartedAt.Truncate(time.Second)
		m.StartedAt = &started
	}
	if r.Outcome == "" {
		return m
	}
	m.State, m.Result = v1alpha1.MessageDone, r.Result
	switch r.Outcome {
	case agent.OutcomeCompleted:
		m.Outcome = v1alpha1.OutcomeDone
	case agent.OutcomeStopped:
		m.Outcome = v1alpha1.OutcomeCancelled
	default:
		m.Outcome = v1alpha1.OutcomeFailed
		if r.GitHubNotHeld {
			m.Reason = v1alpha1.ReasonGitHubNotHeld
		} else if r.NoSandbox {
			m.Reason = v1alpha1.ReasonNoSandbox
		} else if r.LoginEnded {
			m.Reason = v1alpha1.ReasonSignInLost
		} else if r.CredentialRefused {
			m.Reason = v1alpha1.ReasonCredentialRefused
		} else if accounts.EmptyBalance(r.Result) {
			m.Reason = v1alpha1.ReasonBalanceEmpty
		}
	}
	if r.DoneAt != nil {
		done := r.DoneAt.Truncate(time.Second)
		m.DoneAt = &done
	}
	return m
}

// dropMessagesLocked drops the messages and results of a Bot that no longer exists. The inbox's
// directory stays, since a host part may still read it. s.mu is held.
func (s *service) dropMessagesLocked(name string) {
	delete(s.environments, name)
	delete(s.stopping, name)
	for key := range s.steps {
		if of, id, _ := strings.Cut(key, "/"); of == name {
			s.forgetStepsLocked(name, id)
		}
	}
	delete(s.suggestions, name)
	if err := os.RemoveAll(filepath.Join(AttachmentsDir(s.opts.StateDir), name)); err != nil {
		s.log.Error("a deleted Bot's files are not dropped", "bot", name, "error", err)
	}
	if err := os.RemoveAll(filepath.Join(MessagesDir(s.opts.StateDir), name)); err != nil {
		s.log.Error("a deleted Bot's messages are not dropped", "bot", name, "error", err)
	}
	inbox := filepath.Join(InboxDir(s.opts.StateDir), name)
	entries, err := os.ReadDir(inbox)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Error("a deleted Bot's inbox is not read", "bot", name, "error", err)
	}
	for _, e := range entries {
		if err := os.Remove(filepath.Join(inbox, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.log.Error("a deleted Bot's message is not dropped", "bot", name, "error", err)
		}
	}
}

// sweepMessagesLocked drops what an earlier start left that no message can end: the messages of a Bot
// the place no longer holds, and a record whose message never reached its inbox. It runs before any
// host child does. s.mu is held.
func (s *service) sweepMessagesLocked() error {
	bots, err := os.ReadDir(MessagesDir(s.opts.StateDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the messages: %w", err)
	}
	for _, dir := range bots {
		name := dir.Name()
		if s.withheld[name] {
			continue
		}
		records, err := s.recordsLocked(name)
		if err != nil {
			s.dropMessagesLocked(name)
			continue
		}
		files, err := os.ReadDir(filepath.Join(MessagesDir(s.opts.StateDir), name))
		if err != nil {
			return fmt.Errorf("read the messages of %s: %w", name, err)
		}
		stops, err := records.StopsAsked()
		if err != nil {
			return err
		}
		if len(stops) > 0 {
			if s.stopping == nil {
				s.stopping = map[string][]string{}
			}
			s.stopping[name] = stops
		}
		for _, file := range files {
			id, ok := strings.CutSuffix(file.Name(), ".json")
			if !ok {
				continue
			}
			record, err := records.Get(id)
			if err != nil {
				s.log.Warn("a message record is not read", "bot", name, "message", id, "error", err)
				continue
			}
			_, err = os.Stat(filepath.Join(InboxDir(s.opts.StateDir), name, id))
			if record.Outcome == "" && errors.Is(err, os.ErrNotExist) {
				if err := records.Remove(id); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// messageStartedLocked keeps that the task of the message messageID began now, which the message's
// reader sees as its start (MSG-11). A task of no message, or of one the daemon does not hold, keeps
// nothing. s.mu is held.
func (s *service) messageStartedLocked(name, messageID string) {
	if !bot.ValidTaskID(messageID) {
		return
	}
	records, err := s.recordsLocked(name)
	if err != nil {
		return
	}
	if err := records.Start(messageID, s.clock().UTC()); err != nil {
		s.log.Error("the start of a message is not kept", "bot", name, "message", messageID, "error", err)
	}
}
