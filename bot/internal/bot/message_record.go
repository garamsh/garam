package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// MaxResult is the most bytes of a task's result a record keeps.
const MaxResult = 1 << 20

// MessageRecord is a message a daemon gave a bot. Its Outcome is empty while the message waits for its
// task's end. A record its client has taken keeps no result, and holds its identifier for as long as the
// bot lasts (MSG-7).
type MessageRecord struct {
	ID      string        `json:"id"`
	Outcome agent.Outcome `json:"outcome,omitempty"`
	Result  string        `json:"result,omitempty"`
	GivenAt time.Time     `json:"givenAt"`
	// StartedAt is when the host first began the message's task, and nil until it does. A task that runs
	// again on another engine account keeps its first start (MSG-11).
	StartedAt *time.Time `json:"startedAt,omitempty"`
	DoneAt    *time.Time `json:"doneAt,omitempty"`
	Taken     bool       `json:"taken,omitempty"`
	// Suggest is set where the client asked for what the person might say next. The suggestion itself is
	// kept in no record.
	Suggest bool `json:"suggest,omitempty"`
	// Conversation names the conversation the message is a turn of, empty for one of its own, and stays with
	// the record, so that forgetting the message finds it (MSG-16).
	Conversation string `json:"conversation,omitempty"`
	// Earlier is what was said in Conversation before. It goes once the message is done.
	Earlier string `json:"earlier,omitempty"`
	// ConversationStarted is set where Conversation began with the message's task.
	ConversationStarted bool `json:"conversationStarted,omitempty"`
	// SandboxOnly is set where the message's task runs in no workspace without a sandbox (MSG-17).
	SandboxOnly bool `json:"sandboxOnly,omitempty"`
	// ScreenConfirmed is set where the owner gave the message at this computer, so its task may use the
	// screen (MSG-19).
	ScreenConfirmed bool `json:"screenConfirmed,omitempty"`
	// GitHubRefused is set where the message's task is kept from GitHub (MSG-20), and GitHubNotHeld where it
	// ended for a workspace that cannot keep it.
	GitHubRefused bool `json:"githubRefused,omitempty"`
	GitHubNotHeld bool `json:"githubNotHeld,omitempty"`
	// NoSandbox is set where the message ended for SandboxOnly.
	NoSandbox bool `json:"noSandbox,omitempty"`
	// LoginEnded is set where the end of its engine's login cut the task short after it called a tool.
	LoginEnded bool `json:"loginEnded,omitempty"`
	// CredentialRefused is set where the task failed because the provider refused its credential.
	CredentialRefused bool `json:"credentialRefused,omitempty"`
	// MovedTo is the engine account the Bot had gone on to by itself when the message's task ran (MSG-13).
	MovedTo string `json:"movedTo,omitempty"`
	// Restarted is set where the task ran again from its start, for the session its run was in is gone (MSG-15).
	Restarted bool `json:"restarted,omitempty"`
	// MovedBack is set where MovedTo is the account the Bot runs on with no usage limit reached. It is back
	// there only once a task was done on it, so until then the move is nobody's to hear (Moved).
	MovedBack bool `json:"movedBack,omitempty"`

	// Retry, Said, Tried and Attempt are the host's and the daemon's exchange over a task that failed where it may
	// run again on another engine account (ADR 0072), and no client's. Retry is RetryAsked while the host
	// waits for the daemon's answer, then RetryRun or RetryNot, and empty once the message is done. Said is
	// the text of the run that failed, for the daemon to read. Tried holds the accounts the message ran on.
	Retry string   `json:"retry,omitempty"`
	Said  string   `json:"said,omitempty"`
	Tried []string `json:"tried,omitempty"`
	// Attempt is how often the task was run again so far, which names the run in hand to a later host.
	Attempt int `json:"attempt,omitempty"`
}

// The values of a record's Retry.
const (
	// RetryAsked: the host asks whether the task is to run again, its message still waiting.
	RetryAsked = "asked"
	// RetryRun: the daemon moved the Bot to an account the message did not run on, so it runs again.
	RetryRun = "run"
	// RetryNot: the task is not run again, so its failure is its end.
	RetryNot = "not"
)

// The refusals of MessageRecords.
var (
	ErrMessageHeld = errors.New("the message identifier is held")
	ErrNoMessage   = errors.New("no message is held under that identifier")
)

// MessageRecords is one bot's message records, a file per message in a directory, so that the daemon
// that creates them and the host that ends them share them. A caller passes identifiers PutMessage
// takes.
type MessageRecords struct{ dir string }

// NewMessageRecords returns the records of dir, which need not exist until one is created.
func NewMessageRecords(dir string) *MessageRecords {
	return &MessageRecords{dir: dir}
}

// Create keeps a waiting record of id, and refuses an id a record is held under with ErrMessageHeld.
func (r *MessageRecords) Create(id string, givenAt time.Time) error {
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return fmt.Errorf("keep the message %s: %w", id, err)
	}
	staged, err := r.stage(MessageRecord{ID: id, GivenAt: givenAt})
	if err != nil {
		return fmt.Errorf("keep the message %s: %w", id, err)
	}
	defer func() { _ = os.Remove(staged) }()
	err = os.Link(staged, r.path(id))
	if errors.Is(err, fs.ErrExist) {
		return ErrMessageHeld
	}
	if err != nil {
		return fmt.Errorf("keep the message %s: %w", id, err)
	}
	return nil
}

// AsksSuggestion records that the client of the message id asked for a suggestion.
func (r *MessageRecords) AsksSuggestion(id string) error {
	return r.change(id, func(record *MessageRecord) { record.Suggest = true })
}

// ForSandboxAlone records that the task of the message id runs in no workspace without a sandbox.
func (r *MessageRecords) ForSandboxAlone(id string) error {
	return r.change(id, func(record *MessageRecord) { record.SandboxOnly = true })
}

// ConfirmsScreen records that the task of the message id may use the screen.
func (r *MessageRecords) ConfirmsScreen(id string) error {
	return r.change(id, func(record *MessageRecord) { record.ScreenConfirmed = true })
}

// RefusesGitHub records that the task of the message id is kept from GitHub.
func (r *MessageRecords) RefusesGitHub(id string) error {
	return r.change(id, func(record *MessageRecord) { record.GitHubRefused = true })
}

// TurnOf records that the message id is a turn of conversation, before which earlier was said.
func (r *MessageRecords) TurnOf(id, conversation, earlier string) error {
	return r.change(id, func(record *MessageRecord) { record.Conversation, record.Earlier = conversation, earlier })
}

// StartedConversation records that the conversation of the message id began with its task. An id with no
// record, or one that is done or of no conversation, is left as it is.
func (r *MessageRecords) StartedConversation(id string) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || record.Conversation == "" || record.ConversationStarted || record.Outcome != "" {
		return err
	}
	return r.change(id, func(record *MessageRecord) { record.ConversationStarted = true })
}

// change replaces the record of id with what do makes of it.
func (r *MessageRecords) change(id string, do func(*MessageRecord)) error {
	record, err := r.Get(id)
	if err != nil {
		return err
	}
	do(&record)
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep the message %s: %w", id, err)
	}
	return nil
}

// TurnsOf are the messages of the conversations, those done and taken among them. A record that cannot be
// read names none.
func (r *MessageRecords) TurnsOf(conversations []string) ([]MessageRecord, error) {
	if len(conversations) == 0 {
		return nil, nil
	}
	ids, err := r.held()
	if err != nil {
		return nil, err
	}
	var turns []MessageRecord
	for _, id := range ids {
		if record, err := r.Get(id); err == nil && slices.Contains(conversations, record.Conversation) {
			turns = append(turns, record)
		}
	}
	return turns, nil
}

// DropEarlier removes what the message id carries of its conversation before it, which may be words
// that were deleted since.
func (r *MessageRecords) DropEarlier(id string) error {
	return r.change(id, func(record *MessageRecord) { record.Earlier = "" })
}

// Get answers the record of id, or ErrNoMessage.
func (r *MessageRecords) Get(id string) (MessageRecord, error) {
	data, err := os.ReadFile(r.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return MessageRecord{}, ErrNoMessage
	}
	if err != nil {
		return MessageRecord{}, fmt.Errorf("read the message %s: %w", id, err)
	}
	var record MessageRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return r.setAside(id, err)
	}
	return record, nil
}

// brokenSuffix ends the name a record that cannot be read is set aside under, after a "." and its own.
const brokenSuffix = ".broken"

// setAside ends the message id as failed, whose record holds what no record does, as why says, so that it
// holds up no other message and its client sees its end. The file is kept beside the records.
func (r *MessageRecords) setAside(id string, why error) (MessageRecord, error) {
	failed := func(err error) (MessageRecord, error) {
		return MessageRecord{}, fmt.Errorf("set the record of the message %s aside, which cannot be read (%w): %w", id, why, err)
	}
	info, err := os.Stat(r.path(id))
	if err != nil {
		return failed(err)
	}
	// The daemon and its host may both come upon it: they name it, and what takes its place, the same.
	written := info.ModTime().UTC()
	aside := filepath.Join(r.dir, fmt.Sprintf(".%s.%d%s", id, written.UnixNano(), brokenSuffix))
	if err := os.Link(r.path(id), aside); err != nil && !errors.Is(err, fs.ErrExist) {
		return failed(err)
	}
	record := MessageRecord{ID: id, Outcome: agent.OutcomeFailed, GivenAt: written, DoneAt: &written}
	if err := r.replace(record); err != nil {
		return failed(err)
	}
	slog.Error("a message's record cannot be read; the message ends as failed and the record is kept beside it", "message", id, "kept", aside, "error", why)

	return record, nil
}

// Finish records how the task of id ended, and its result cut to MaxResult bytes, and drops what KeepEnd keeps
// of it. An id with no record, a message no daemon gave, is left without one, and a record already done is left
// as it is.
func (r *MessageRecords) Finish(id string, outcome agent.Outcome, result string, doneAt time.Time) error {
	return r.finish(id, outcome, result, doneAt, false)
}

// FinishNoSandbox is Finish of a message for a sandbox alone whose Bot's workspace has none.
func (r *MessageRecords) FinishNoSandbox(id string, doneAt time.Time) error {
	return r.finish(id, agent.OutcomeFailed, "", doneAt, true)
}

// FinishGitHubNotHeld is Finish of a message to be kept from GitHub whose Bot's workspace cannot keep it.
func (r *MessageRecords) FinishGitHubNotHeld(id string, doneAt time.Time) error {
	if err := r.change(id, func(record *MessageRecord) { record.GitHubNotHeld = true }); err != nil {
		return err
	}
	return r.finish(id, agent.OutcomeFailed, "", doneAt, false)
}

func (r *MessageRecords) finish(id string, outcome agent.Outcome, result string, doneAt time.Time, noSandbox bool) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return r.noteTold(r.RunsOf(id)...)
	}
	if err != nil || record.Outcome != "" {
		return err
	}
	record.Outcome, record.Result, record.DoneAt = outcome, cut(result), &doneAt
	record.NoSandbox = noSandbox
	record.Retry, record.Said, record.Earlier = "", "", ""
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep the result of the message %s: %w", id, err)
	}
	return r.dropEnd(id)
}

// Start records that the task of id began at startedAt. An id with no record, a message no daemon gave,
// is left without one, and a record that holds a start already, or is done, is left as it is.
func (r *MessageRecords) Start(id string, startedAt time.Time) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || record.StartedAt != nil || record.Outcome != "" {
		return err
	}
	record.StartedAt = &startedAt
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep the start of the message %s: %w", id, err)
	}
	return nil
}

// Ask records that the task of id failed with the text said and that the host waits to hear whether it
// runs again. The record stays waiting, so a client reads one result alone (MSG-3). An id with no
// record answers ErrNoMessage, and one already done is left as it is.
func (r *MessageRecords) Ask(id, said string) error {
	record, err := r.Get(id)
	if err != nil {
		return err
	}
	if record.Outcome != "" {
		return nil
	}
	record.Retry, record.Said = RetryAsked, cut(said)
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep the retry of the message %s: %w", id, err)
	}
	return nil
}

// Answer records the daemon's answer to Ask, RetryRun or RetryNot, with the accounts the message ran on
// so far. It changes nothing where the host is not asking.
func (r *MessageRecords) Answer(id, retry string, tried []string) error {
	record, err := r.Get(id)
	if err != nil {
		return err
	}
	if record.Retry != RetryAsked {
		return nil
	}
	record.Retry, record.Tried = retry, tried
	if retry == RetryRun {
		record.Attempt++
	}
	if err := r.replace(record); err != nil {
		return fmt.Errorf("answer the retry of the message %s: %w", id, err)
	}
	return nil
}

// The files beside the records that keep a run whose login ended from being run again. The names of
// records hold no leading dot before an identifier's own, and none of these ends as a record's does.
const (
	// actedFile holds the identifier of the last message whose task called a tool. The host alone writes it.
	actedFile = ".acted"
	// givenFile names the run an adapter was last given, or was seen to have. The host alone writes it.
	givenFile = ".given"
	// loginStoppedFile is there from when the daemon stops the Bot's workspace over its engine's login
	// until the host has dealt with the run that was cut short. The daemon alone makes it.
	loginStoppedFile = ".login-stopped"
	// endFile holds the events of a run that ended with no host to read them. The daemon alone writes it, and
	// the message's end removes it.
	endFile = ".end"
	// toldFile names the runs of told, one a line.
	toldFile = ".told"
	// ranOnFile holds the engine account the Bot's last message ran on. The daemon alone writes it.
	ranOnFile = ".ran-on"
	// taskAccountFile holds the message in hand and the engine account and model its task started on. The
	// daemon alone writes it.
	taskAccountFile = ".task-account"
)

// maxEnds is the most runs whose end is kept: one message is in hand at a time, and those before it that nobody
// was told of are few.
const maxEnds = 4

// KeepEnd keeps the events of a run that ended with no host to read them, or whose end nobody was told of, for
// the host that is given the message again. One of a message that has its end, or whose task never began, is not
// kept, and it answers whether it was. One of no message held is, but for those of told: a controller's message
// has no record, and is handed out again.
func (r *MessageRecords) KeepEnd(events []agent.Event) (kept bool, err error) {
	if len(events) == 0 {
		return false, nil
	}
	run := events[0].Task
	held, err := r.holder(run)
	if err != nil || held != "" && !slices.Contains(r.Unfinished(), held) {
		return false, err
	}
	if held == "" {
		if told, err := r.told(); err != nil || slices.Contains(told, run) {
			return false, err
		}
	}
	ends, err := r.keptEnds()
	if err != nil {
		return false, err
	}
	ends = append(slices.DeleteFunc(ends, func(e agent.Event) bool { return e.Task == run }), events...)
	for tasks := tasksOf(ends); len(tasks) > maxEnds; tasks = tasks[1:] {
		ends = slices.DeleteFunc(ends, func(e agent.Event) bool { return e.Task == tasks[0] })
	}

	return true, r.writeEnds(ends)
}

// tasksOf are the tasks of events, in the order of their first.
func tasksOf(events []agent.Event) []string {
	var tasks []string
	for _, e := range events {
		if !slices.Contains(tasks, e.Task) {
			tasks = append(tasks, e.Task)
		}
	}

	return tasks
}

func (r *MessageRecords) writeEnds(events []agent.Event) error {
	if len(events) == 0 {
		if err := os.Remove(filepath.Join(r.dir, endFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(events)
	if err != nil {
		return err
	}

	return r.note(endFile, string(data))
}

// maxTold is the most runs that toldFile names: a workspace keeps the end of the last task of its session alone.
const maxTold = 8

// told are the runs of no message held whose end is kept no more, for its message was told of it or its
// conversation was deleted.
func (r *MessageRecords) told() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(r.dir, toldFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read whose end is kept no more: %w", err)
	}

	return strings.Fields(string(data)), nil
}

// noteTold adds runs to told, and drops what KeepEnd keeps of them.
func (r *MessageRecords) noteTold(runs ...string) error {
	told, err := r.told()
	if err != nil {
		return err
	}
	told = append(slices.DeleteFunc(told, func(run string) bool { return slices.Contains(runs, run) }), runs...)
	if err := r.note(toldFile, strings.Join(told[max(0, len(told)-maxTold):], "\n")); err != nil {
		return err
	}
	ends, err := r.keptEnds()
	if err != nil {
		return err
	}

	return r.dropEnds(ends, runs)
}

// holder is the message held whose task run is a run of, empty for none.
func (r *MessageRecords) holder(run string) (string, error) {
	ids, err := r.held()
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if slices.Contains(r.RunsOf(id), run) {
			return id, nil
		}
	}

	return "", nil
}

// EndOf are the events KeepEnd keeps of run, none where it keeps none.
func (r *MessageRecords) EndOf(run string) ([]agent.Event, error) {
	ends, err := r.keptEnds()

	return slices.DeleteFunc(ends, func(e agent.Event) bool { return e.Task != run }), err
}

// keptEnds are the events KeepEnd keeps. What holds no events is dropped, and its tasks run again: a Bot's
// messages wait for the read.
func (r *MessageRecords) keptEnds() ([]agent.Event, error) {
	path := filepath.Join(r.dir, endFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the ends of tasks that nobody read: %w", err)
	}
	var events []agent.Event
	if err := json.Unmarshal(data, &events); err != nil {
		slog.Error("the end of a task that nobody read is broken; the task runs again", "path", path, "error", errors.Join(err, os.Remove(path)))
		return nil, nil
	}

	return events, nil
}

// ForgetEnds has no end kept of the runs of no message held, those KeepEnd keeps and last, the run the session
// ended last, empty for none: what they said may be of a conversation that was deleted.
func (r *MessageRecords) ForgetEnds(last string) error {
	ends, err := r.keptEnds()
	if err != nil {
		return err
	}
	var forgotten []string
	for _, run := range append(tasksOf(ends), last) {
		held, err := r.holder(run)
		if err != nil {
			return err
		}
		if held == "" && run != "" {
			forgotten = append(forgotten, run)
		}
	}
	if len(forgotten) == 0 {
		return nil
	}

	return r.noteTold(forgotten...)
}

// dropEnd removes what KeepEnd keeps of the runs of the message id.
func (r *MessageRecords) dropEnd(id string) error {
	ends, err := r.keptEnds()
	if err == nil {
		err = r.dropEnds(ends, r.RunsOf(id))
	}
	if err != nil {
		return fmt.Errorf("drop the end of a run of the message %s: %w", id, err)
	}

	return nil
}

func (r *MessageRecords) dropEnds(ends []agent.Event, runs []string) error {
	dropped := func(e agent.Event) bool { return slices.Contains(runs, e.Task) }
	if !slices.ContainsFunc(ends, dropped) {
		return nil
	}

	return r.writeEnds(slices.DeleteFunc(ends, dropped))
}

// Acted records that the task of id called a tool, so that a later host knows it too.
func (r *MessageRecords) Acted(id string) error { return r.note(actedFile, id) }

// Gave records that an adapter has run, a run of the message id, and so that a later host knows it too.
// anew says that it was given to a session that held no task: where the run had been given before, that one is
// gone and the task runs from its start again, which the record then says.
func (r *MessageRecords) Gave(id, run string, anew bool) error {
	before, err := os.ReadFile(filepath.Join(r.dir, givenFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read which run was given last: %w", err)
	}
	if string(before) != run {
		return r.note(givenFile, run)
	}
	if !anew {
		return nil
	}
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || record.Restarted || record.Outcome != "" {
		return err
	}
	record.Restarted = true
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep that the task of the message %s runs again: %w", id, err)
	}
	return nil
}

// Moved is the account the message's task moved to by itself, empty for none and for a way back that no
// completed task has borne out.
func (m MessageRecord) Moved() string {
	if m.MovedBack && m.Outcome != agent.OutcomeCompleted {
		return ""
	}

	return m.MovedTo
}

// RunsOn records that the task of id is about to run on the engine account, where home is the one the Bot
// would run on if no usage limit were reached. Where the Bot's last message ran on another and home is the
// same, the Bot moved by itself, and the record says where to, but for one that auto does not let go on
// by itself: the person who turned that off brought it back. The host is waiting to hear whether the task
// runs, so it writes no record meanwhile. A way back to home is not noted until a task is done there
// (Returned): one that meets the limit again says nothing. An id with no record is left without one.
func (r *MessageRecords) RunsOn(id, account, home string, auto bool) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil {
		return err
	}
	if record.MovedBack && record.MovedTo != account && record.Outcome == "" {
		// The run that went back did not stay there.
		record.MovedTo, record.MovedBack = "", false
		if err := r.replace(record); err != nil {
			return fmt.Errorf("keep that the message %s is not back: %w", id, err)
		}
	}
	now := account + "\n" + home
	last, err := os.ReadFile(filepath.Join(r.dir, ranOnFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read what the last message ran on: %w", err)
	}
	if string(last) == now {
		return nil
	}
	if ran, of, ok := strings.Cut(string(last), "\n"); ok && auto && of == home && ran != account && record.Outcome == "" {
		record.MovedTo, record.MovedBack = account, account == home
		if err := r.replace(record); err != nil {
			return fmt.Errorf("keep the account the message %s moved to: %w", id, err)
		}
		if record.MovedBack {
			return nil
		}
	}

	return r.note(ranOnFile, now)
}

// Returned records that a task of the message id was done: where it had gone back to the Bot's own account,
// the Bot is back there.
func (r *MessageRecords) Returned(id string) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || !record.MovedBack {
		return err
	}

	return r.note(ranOnFile, record.MovedTo+"\n"+record.MovedTo)
}

// TaskStart is what a message's task started on.
type TaskStart struct {
	Account string
	// Model is the one the task runs on, empty for the engine's own default. HasModel is unset where the
	// record names none, as one written before it did.
	Model    string
	HasModel bool
}

// TaskStarts records the engine account and model the task of the message id runs on, so that a later daemon
// knows them.
func (r *MessageRecords) TaskStarts(id, account, model string) error {
	return r.note(taskAccountFile, id+"\n"+account+"\n"+model)
}

// TaskStarted is what TaskStarts recorded of the message id, and false where it holds nothing of it.
func (r *MessageRecords) TaskStarted(id string) (TaskStart, bool, error) {
	data, err := os.ReadFile(filepath.Join(r.dir, taskAccountFile))
	if errors.Is(err, fs.ErrNotExist) {
		return TaskStart{}, false, nil
	}
	if err != nil {
		return TaskStart{}, false, fmt.Errorf("read what the task of the message %s runs on: %w", id, err)
	}
	of, rest, ok := strings.Cut(string(data), "\n")
	if !ok || of != id {
		return TaskStart{}, false, nil
	}
	account, model, named := strings.Cut(rest, "\n")

	return TaskStart{Account: account, Model: model, HasModel: named}, true, nil
}

// BroughtBack records that the person has the Bot run where it would with no usage limit reached, so that its
// next message there names no move.
func (r *MessageRecords) BroughtBack() error {
	last, err := os.ReadFile(filepath.Join(r.dir, ranOnFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read what the last message ran on: %w", err)
	}
	ran, home, ok := strings.Cut(string(last), "\n")
	if !ok || ran == home {
		return nil
	}

	return r.note(ranOnFile, home+"\n"+home)
}

// LoginStops records that the Bot's workspace is about to be stopped over its engine's login.
func (r *MessageRecords) LoginStops() error { return r.note(loginStoppedFile, "") }

// CutShort answers whether the workspace was stopped over its engine's login, and whether the task of id
// had called a tool, which is then not run again.
func (r *MessageRecords) CutShort(id string) (stopped, acted bool, err error) {
	if _, err := os.Lstat(filepath.Join(r.dir, loginStoppedFile)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("read why the workspace stopped: %w", err)
	}
	held, err := os.ReadFile(filepath.Join(r.dir, actedFile))
	if err != nil {
		// What cannot be read may say that it did.
		return true, !errors.Is(err, fs.ErrNotExist), nil
	}
	return true, string(held) == id, nil
}

// EndedByLogin records, before the task of id is finished, that the end of its engine's login ends it. An
// id with no record is left without one.
func (r *MessageRecords) EndedByLogin(id string) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || record.Outcome != "" {
		return err
	}
	record.LoginEnded = true
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep why the message %s failed: %w", id, err)
	}
	return nil
}

// RefusedCredential records, before the task of id is finished, that the provider refused its
// credential. An id with no record is left without one.
func (r *MessageRecords) RefusedCredential(id string) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || record.Outcome != "" {
		return err
	}
	record.CredentialRefused = true
	if err := r.replace(record); err != nil {
		return fmt.Errorf("keep why the message %s failed: %w", id, err)
	}
	return nil
}

// LoginStopSeen forgets the stop CutShort answered.
func (r *MessageRecords) LoginStopSeen() error {
	if err := os.Remove(filepath.Join(r.dir, loginStoppedFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("forget why the workspace stopped: %w", err)
	}
	return nil
}

func (r *MessageRecords) note(name, text string) error {
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return fmt.Errorf("keep %s: %w", name, err)
	}
	staged, err := r.stageFile([]byte(text))
	if err == nil {
		err = os.Rename(staged, filepath.Join(r.dir, name))
	}
	if err != nil {
		return fmt.Errorf("keep %s: %w", name, err)
	}
	return nil
}

// cut is text cut to MaxResult bytes at a rune boundary.
func cut(text string) string {
	if len(text) <= MaxResult {
		return text
	}
	end := MaxResult
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}

// Take marks the record of id taken and drops its result, and what setAside kept of it. The record stays, so that Create refuses the
// identifier: a task that ran under it is not run again under it.
func (r *MessageRecords) Take(id string) error {
	record, err := r.Get(id)
	if err != nil {
		return err
	}
	if err := r.dropAside(id); err != nil {
		return err
	}
	if err := r.dropSteps(id); err != nil {
		return err
	}
	record.Result, record.Taken = "", true
	if err := r.replace(record); err != nil {
		return fmt.Errorf("take the message %s: %w", id, err)
	}
	return nil
}

// replace writes record in place of the one held under its identifier.
func (r *MessageRecords) replace(record MessageRecord) error {
	staged, err := r.stage(record)
	if err != nil {
		return err
	}
	if err := os.Rename(staged, r.path(record.ID)); err != nil {
		_ = os.Remove(staged)
		return err
	}
	return nil
}

// Remove drops the record of id, where one is held.
func (r *MessageRecords) Remove(id string) error {
	if err := errors.Join(r.dropAside(id), r.dropEnd(id), r.dropSteps(id)); err != nil {
		return err
	}
	if err := os.Remove(r.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the message %s: %w", id, err)
	}

	return nil
}

// dropAside removes what setAside kept of id.
func (r *MessageRecords) dropAside(id string) error {
	files, err := os.ReadDir(r.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the broken records of the message %s: %w", id, err)
	}
	for _, file := range files {
		if !asideOf(file.Name(), id) {
			continue
		}
		if err := os.Remove(filepath.Join(r.dir, file.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove a broken record of the message %s: %w", id, err)
		}
	}

	return nil
}

// asideOf reports whether setAside gave the name to a record of id. Another's id may begin with id and a ".".
func asideOf(name, id string) bool {
	written, begins := strings.CutPrefix(name, "."+id+".")
	written, ends := strings.CutSuffix(written, brokenSuffix)
	_, err := strconv.ParseInt(written, 10, 64)

	return begins && ends && err == nil
}

// path is the file of id's record. Its suffix keeps an id of "." or ".." a file's name.
func (r *MessageRecords) path(id string) string {
	return filepath.Join(r.dir, id+".json")
}

// stage writes record whole to a new file beside the records, and answers its path.
func (r *MessageRecords) stage(record MessageRecord) (string, error) {
	data, err := json.Marshal(record)
	if err != nil {
		return "", err
	}
	return r.stageFile(data)
}

func (r *MessageRecords) stageFile(data []byte) (string, error) {
	staged, err := os.CreateTemp(r.dir, ".record-")
	if err != nil {
		return "", err
	}
	_, err = staged.Write(data)
	if err == nil {
		err = staged.Sync()
	}
	if closeErr := staged.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(staged.Name())
		return "", err
	}
	return staged.Name(), nil
}

// RanAfter reports whether the task of a message that began after at has run to its end. An adapter
// starts a task's run only once every run before it has returned, so no run stopped before at is left.
func (r *MessageRecords) RanAfter(at time.Time) (bool, error) {
	ids, err := r.held()
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		// A record that cannot be read says nothing of its run.
		record, err := r.Get(id)
		if err == nil && record.StartedAt != nil && record.StartedAt.After(at) &&
			(record.Outcome == agent.OutcomeCompleted || record.Outcome == agent.OutcomeFailed) {
			return true, nil
		}
	}

	return false, nil
}

// Unfinished are the messages whose task began and has no end yet. One whose record cannot be read may be.
func (r *MessageRecords) Unfinished() []string {
	ids, _ := r.held()
	var unfinished []string
	for _, id := range ids {
		record, err := r.Get(id)
		if err != nil && !errors.Is(err, ErrNoMessage) || err == nil && record.StartedAt != nil && record.Outcome == "" {
			unfinished = append(unfinished, id)
		}
	}

	return unfinished
}

// Runs are the identifiers the adapter may have been given a task of a held message under: each
// message's own, and those of its runs again at another account.
func (r *MessageRecords) Runs() ([]string, error) {
	ids, err := r.held()
	var runs []string
	for _, id := range ids {
		runs = append(runs, r.RunsOf(id)...)
	}

	return runs, err
}

// held are the identifiers of the messages held.
func (r *MessageRecords) held() ([]string, error) {
	files, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the messages: %w", err)
	}
	var ids []string
	for _, file := range files {
		if id, ok := strings.CutSuffix(file.Name(), ".json"); ok && !strings.HasPrefix(id, ".") {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// Began are the identifiers the message's task did begin under, none where no host began it. Unlike RunsOf,
// it names no run that was never made.
func (r MessageRecord) Began() []string {
	if r.StartedAt == nil {
		return nil
	}
	runs := []string{r.ID}
	for attempt := range r.Attempt {
		runs = append(runs, taskRun(r.ID, attempt+1))
	}

	return runs
}

// RunsOf are the identifiers the adapter may have been given a task of the message id under.
func (r *MessageRecords) RunsOf(id string) []string {
	// A record that cannot be read names its message all the same.
	record, _ := r.Get(id)
	runs := []string{id}
	// The last account tried is noted only once its run failed.
	for attempt := range max(len(record.Tried), record.Attempt) + 1 {
		runs = append(runs, taskRun(id, attempt+1))
	}

	return runs
}
