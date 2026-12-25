package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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
	// LoginEnded is set where the end of its engine's login cut the task short after it called a tool.
	LoginEnded bool `json:"loginEnded,omitempty"`
	// MovedTo is the engine account the Bot had gone on to by itself when the message's task ran (MSG-13).
	MovedTo string `json:"movedTo,omitempty"`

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
		return MessageRecord{}, fmt.Errorf("read the message %s: %w", id, err)
	}
	return record, nil
}

// Finish records how the task of id ended, and its result cut to MaxResult bytes. An id with no
// record, a message no daemon gave, is left without one, and a record already done is left as it is.
func (r *MessageRecords) Finish(id string, outcome agent.Outcome, result string, doneAt time.Time) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil || record.Outcome != "" {
		return err
	}
	record.Outcome, record.Result, record.DoneAt = outcome, cut(result), &doneAt
	record.Retry, record.Said = "", ""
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
	// loginStoppedFile is there from when the daemon stops the Bot's workspace over its engine's login
	// until the host has dealt with the run that was cut short. The daemon alone makes it.
	loginStoppedFile = ".login-stopped"
	// endFile holds the events of a run that ended with no host to read them. The daemon alone writes it, and
	// the message's end removes it.
	endFile = ".end"
	// ranOnFile holds the engine account the Bot's last message ran on. The daemon alone writes it.
	ranOnFile = ".ran-on"
)

// KeepEnd keeps the events of a run that ended with no host to read them, for the host that is given the
// message again. A run of no message that waits for its end is not kept, and it answers whether it was one.
func (r *MessageRecords) KeepEnd(events []agent.Event) (kept bool, err error) {
	if len(events) == 0 || !slices.ContainsFunc(r.Unfinished(), func(id string) bool {
		return slices.Contains(r.RunsOf(id), events[0].Task)
	}) {
		return false, nil
	}
	data, err := json.Marshal(events)
	if err != nil {
		return false, err
	}

	return true, r.note(endFile, string(data))
}

// EndOf are the events KeepEnd keeps of run, none where it keeps none.
func (r *MessageRecords) EndOf(run string) ([]agent.Event, error) {
	data, err := os.ReadFile(filepath.Join(r.dir, endFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the end of a run: %w", err)
	}
	var events []agent.Event
	if err := json.Unmarshal(data, &events); err != nil {
		return nil, fmt.Errorf("read the end of a run: %w", err)
	}
	if len(events) == 0 || events[0].Task != run {
		return nil, nil
	}

	return events, nil
}

// dropEnd removes what KeepEnd keeps of a run of the message id.
func (r *MessageRecords) dropEnd(id string) error {
	for _, run := range r.RunsOf(id) {
		if events, err := r.EndOf(run); err == nil && events == nil {
			continue
		}
		if err := os.Remove(filepath.Join(r.dir, endFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("drop the end of a run of the message %s: %w", id, err)
		}
	}

	return nil
}

// Acted records that the task of id called a tool, so that a later host knows it too.
func (r *MessageRecords) Acted(id string) error { return r.note(actedFile, id) }

// RunsOn records that the task of id is about to run on the engine account, where home is the one the Bot
// would run on if no usage limit were reached. Where the Bot's last message ran on another and home is the
// same, the Bot moved by itself, and the record says where to, but for one that auto does not let go on
// by itself: the person who turned that off brought it back. The host is waiting to hear whether the task
// runs, so it writes no record meanwhile. An id with no record is left without one.
func (r *MessageRecords) RunsOn(id, account, home string, auto bool) error {
	record, err := r.Get(id)
	if errors.Is(err, ErrNoMessage) {
		return nil
	}
	if err != nil {
		return err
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
		record.MovedTo = account
		if err := r.replace(record); err != nil {
			return fmt.Errorf("keep the account the message %s moved to: %w", id, err)
		}
	}

	return r.note(ranOnFile, now)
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

// Take marks the record of id taken and drops its result. The record stays, so that Create refuses the
// identifier: a task that ran under it is not run again under it.
func (r *MessageRecords) Take(id string) error {
	record, err := r.Get(id)
	if err != nil {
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
	if err := os.Remove(r.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the message %s: %w", id, err)
	}
	return r.dropEnd(id)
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
	files, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the messages: %w", err)
	}
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || strings.HasPrefix(id, ".") {
			continue
		}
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
	files, err := os.ReadDir(r.dir)
	if err != nil {
		return nil
	}
	var unfinished []string
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || strings.HasPrefix(id, ".") {
			continue
		}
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
	files, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the messages: %w", err)
	}
	var runs []string
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || strings.HasPrefix(id, ".") {
			continue
		}
		runs = append(runs, r.RunsOf(id)...)
	}

	return runs, nil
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
