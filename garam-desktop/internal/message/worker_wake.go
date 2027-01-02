package message

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// workersFirst is how long a wake by workers waits behind the work that
// is given to the bot.
const workersFirst = 30 * time.Minute

// Workers answers what a wake by a worker is made of.
type Workers interface {
	// Ended answers how the worker's turn ended, with the worker as it
	// stands now. It is of KindNotFound where either is none.
	Ended(ctx context.Context, worker, turn string) (EndedWorker, error)
	// Lead answers the bot of the worker, the chat it was started in and
	// the worker's name, and is of KindNotFound where there is none.
	Lead(ctx context.Context, worker string) (bot, chat, name string, err error)
}

// errNotItsWorker is a message about a worker that is none of its bot's.
var errNotItsWorker = errorx.New(errorx.KindNotFound, "the bot has no such worker")

// mayBeAbout refuses a draft about a worker of another bot or chat, and one that
// is not the owner's chat.
func (s *service) mayBeAbout(ctx context.Context, d Draft) error {
	if d.AboutWorker == "" {
		return nil
	}
	if s.workers == nil || d.Kind != KindChat || d.Sender != participant.OwnerID || !d.Own || d.Automation != "" {
		return errNotItsWorker
	}
	bot, chat, _, err := s.workers.Lead(ctx, d.AboutWorker)
	// A new chat has no worker yet, and the first chat's ID is the bot's.
	if errorx.IsKind(err, errorx.KindNotFound) ||
		err == nil && (bot != d.Recipient || d.NewChat || chat != cmp.Or(d.Chat, d.Recipient)) {
		return errNotItsWorker
	}
	if err != nil {
		return errorx.Wrap(err, "read whose worker the message is about")
	}
	line, err := s.aboutWorker(ctx, d.AboutWorker)
	if err == nil && !s.Fits(line+d.Body) {
		err = ErrBody
	}
	return err
}

// aboutWorker is garam's line before the owner's words about worker, and
// empty for none.
func (s *service) aboutWorker(ctx context.Context, worker string) (string, error) {
	if worker == "" {
		return "", nil
	}
	name := ""
	if s.workers != nil {
		_, _, known, err := s.workers.Lead(ctx, worker)
		if err != nil && !errorx.IsKind(err, errorx.KindNotFound) {
			return "", errorx.Wrap(err, "read the worker a message is about")
		}
		name = known
	}
	return fmt.Sprintf("[From garam: the owner says this about your worker %q (%s).]\n\n", OneLine(name), worker), nil
}

// EndedWorker is a worker, one turn of which ended.
type EndedWorker struct {
	Bot, Chat, Name, Work string
	// StartedBy is the lead's turn that started it, and Beginner who
	// began that one.
	StartedBy string
	Beginner  Beginner
	Marks     Marks
	// Isolation is how the lead's isolation stood as the worker started.
	Isolation string
	// SplitFrom is the run of given work the worker's runs are split
	// from, empty for a worker of none.
	SplitFrom string
	How       WorkerEnd
	// Words are its last words, or its question.
	Words string
	// Failed is why the turn failed, as garam holds it, empty for none.
	Failed string
	// Stopped says that a person stopped it, and Over that its lead has
	// nothing to be told.
	Stopped, Over bool
}

// splitFrom is the run that the run of a wake by workers of given work
// is split from.
func (m Message) splitFrom() string {
	if by := m.byWorkers(); by != nil {
		return by.SplitFrom
	}
	return ""
}

// WithWorkers has the turns of workers wake the bots that started them.
func WithWorkers(w Workers) Option {
	return func(s *service) { s.workers = w }
}

// toldOf is what a lead is told of an event of its worker's.
type toldOf int

const (
	// toldNothing is an event that reaches no turn.
	toldNothing toldOf = iota
	// toldNext is one that wakes nobody: the next turn is told that it
	// was, and none of the worker's words.
	toldNext
	// toldNow is one that wakes the lead.
	toldNow
)

// endedOf is an event of a worker with what its wake is made of. Marks
// are the worker's and those of the turn that started it together.
type endedOf struct {
	event WakeEvent
	EndedWorker
	start Message
	marks Marks
}

// workerTells is the one rule of which worker reaches its lead (ADR-0505
// decisions 9, 17 and 19): one of this very bot, under the isolation it
// started under, with its words only where the bot may be given them.
// Whether other bots may wake the lead does not bear on it.
func (s *service) workerTells(ctx context.Context, e WakeEvent, stands isolationAnswer) (endedOf, toldOf, error) {
	of := endedOf{event: e}
	lead, err := s.participants.Resolve(ctx, e.Bot)
	if errorx.IsKind(err, errorx.KindNotFound) {
		return of, toldNothing, nil
	}
	if err != nil {
		return of, toldNothing, err
	}
	of.EndedWorker, err = s.workers.Ended(ctx, e.Worker, e.Ref)
	if errorx.IsKind(err, errorx.KindNotFound) {
		return of, toldNothing, nil
	}
	if err != nil {
		return of, toldNothing, errorx.Wrap(err, "read how a worker ended")
	}
	if lead.ID != e.Bot || lead.Kind != participant.KindBot || of.Bot != e.Bot || of.Over {
		return of, toldNothing, nil
	}
	now, err := stands(ctx, e.Bot)
	if err != nil || now != of.Isolation {
		return of, toldNothing, err
	}
	of.start, err = s.repository.Message(ctx, of.StartedBy)
	if errors.Is(err, ErrUnknown) {
		return of, toldNothing, nil
	}
	if err != nil {
		return of, toldNothing, err
	}
	if of.start.Recipient != e.Bot || of.start.beginner() != of.Beginner || of.Beginner == (Beginner{}) {
		return of, toldNothing, nil
	}
	// A turn of given work has a worker only where the owner alone asked
	// for the work (decision 22), which the wake of a wait does not say.
	if work := of.start.given(); of.Beginner.Kind == BeginnerGiven && (work == nil || !work.OnlyOwner || of.SplitFrom == "") {
		return of, toldNothing, nil
	}
	took, err := s.repository.TurnMarks(ctx, e.Bot, of.StartedBy)
	if errors.Is(err, ErrNoTask) {
		return of, toldNothing, nil
	}
	if err != nil {
		return of, toldNothing, err
	}
	of.marks = of.Marks | took
	if of.marks.Away() && s.keptHere != nil {
		// It would be given no such turn.
		if kept, err := s.keptHere(ctx, e.Bot); err != nil || kept {
			return of, toldNothing, err
		}
	}
	if of.marks != 0 {
		open, err := s.unsandboxed(ctx, e.Bot)
		switch {
		case err != nil:
			return of, toldNothing, err
		case open && of.marks.Away():
			return of, toldNothing, nil
		case open:
			return of, toldNext, nil
		}
	}
	if of.Stopped {
		return of, toldNext, nil
	}
	return of, toldNow, nil
}

// wakeByWorkers wakes bot by those of events that are its workers', and
// says whether it did. One wake is of workers that the same one began. A
// worker that bears a mark has a wake of its own. At a chat's limit what
// waits for it is kept, and holds up no other chat.
func (s *service) wakeByWorkers(ctx context.Context, bot string, events []WakeEvent, stands isolationAnswer) (bool, error) {
	if s.workers == nil {
		return false, nil
	}
	var named []endedOf
	limited := false
	for _, e := range events {
		if e.Worker == "" || e.Quiet {
			continue
		}
		of, told, err := s.workerTells(ctx, e, stands)
		if err != nil {
			return false, err
		}
		if told != toldNow {
			if err := s.tellNoWake(ctx, e, told); err != nil {
				return false, err
			}
			continue
		}
		if len(named) == 0 {
			made, err := s.repository.WorkerWakes(ctx, bot, of.Chat)
			if err != nil {
				return false, err
			}
			if made >= WorkerWakes {
				limited = true
				continue
			}
		}
		if len(named) == 0 || joins(named[0], of) {
			named = append(named, of)
		}
	}
	if len(named) == 0 && !limited {
		return false, nil
	}
	if err := s.repository.Limit(ctx, bot, LimitWorkers, limited, s.now()); err != nil || len(named) == 0 {
		return false, err
	}
	return true, s.repository.AddWake(ctx, s.workersWake(bot, named), eventsOf(named), nil)
}

// joins says whether the wake by first may be by of too.
func joins(first, of endedOf) bool {
	return first.Chat == of.Chat && first.Beginner == of.Beginner && first.SplitFrom == of.SplitFrom &&
		first.marks == 0 && of.marks == 0
}

func eventsOf(named []endedOf) []int64 {
	ids := make([]int64, len(named))
	for i, of := range named {
		ids[i] = of.event.ID
	}
	return ids
}

// tellNoWake keeps that e wakes nobody: for the next turn to be told, or
// not at all.
func (s *service) tellNoWake(ctx context.Context, e WakeEvent, told toldOf) error {
	if told == toldNext {
		return s.repository.QuietWorker(ctx, e.ID)
	}
	return s.repository.DropWakeEvents(ctx, []int64{e.ID})
}

// workersWake is garam's line of the workers named. It is never the
// owner's word, and it is bound as the turn that started them was: to its
// automation, and to the work it was given. It stands where that turn
// stood in its chain, and no step deeper.
func (s *service) workersWake(bot string, named []endedOf) Message {
	deepest := named[0]
	by := &WokeWorkers{From: named[0].StartedBy, SplitFrom: named[0].SplitFrom}
	said := make([]string, len(named))
	marks := Marks(0)
	for i, of := range named {
		by.Ended = append(by.Ended, WokeWorker{ID: of.event.Worker, Name: OneLine(of.Name), Turn: of.event.Ref, How: of.How})
		said[i] = by.Ended[i].line()
		marks |= of.marks
		if of.start.Depth > deepest.start.Depth {
			deepest = of
		}
	}
	by.TheirMark = len(named) == 1 && named[0].Marks.Outside()
	m := s.message(KindChat, participant.OwnerID, bot, "[From garam, not the owner] "+strings.Join(said, " "), "")
	m.Chain, m.Depth = deepest.start.Chain, deepest.start.Depth
	m.ByItself, m.Wake, m.Marks, m.Beginner = true, true, marks, named[0].Beginner
	m.Woke = &Woke{Names: []string{}, Workers: by}
	switch m.Beginner.Kind {
	case BeginnerAutomation:
		m.Automation = m.Beginner.ID
	case BeginnerGiven:
		work := *deepest.start.given()
		// Only the work itself goes before the owner's words.
		work.Late = false
		m.Woke.Given = &work
		if !work.Owners {
			m.Sender = bot
		}
	}
	if m.Sender == participant.OwnerID {
		// A worker's end is a turn of the chat that started it.
		m.Chat = named[0].Chat
	}
	return m
}

// line is all that garam itself says of w.
func (w WokeWorker) line() string {
	what := "is done"
	switch w.How {
	case WorkerAsked:
		what = "asks you something"
	case WorkerFailed:
		what = "could not finish"
	}
	return fmt.Sprintf("Your worker %q (%s) %s.", w.Name, w.ID, what)
}

// stillByWorkers judges the pending wake task by workers again, since a
// worker may have been dismissed, answered or marked meanwhile. One that
// does not hold as it is is taken back, and what may still wake waits to
// be announced again.
func (s *service) stillByWorkers(ctx context.Context, task Task, events []WakeEvent) (bool, error) {
	if s.workers == nil {
		return false, nil
	}
	// One it is for may have been read meanwhile.
	holds := len(events) == len(task.Message.byWorkers().Ended)
	for _, e := range events {
		of, told, err := s.workerTells(ctx, e, s.isolationOf)
		if err != nil {
			return false, err
		}
		if told == toldNow {
			holds = holds && of.marks&^task.Message.Marks == 0
			continue
		}
		holds = false
		if err := s.tellNoWake(ctx, e, told); err != nil {
			return false, err
		}
	}
	if holds {
		return true, nil
	}
	return false, s.repository.TakeBackWake(ctx, task.Message.ID)
}

// The bytes of one worker's words a wake is given: at most the first and,
// where a task does not hold them, half of that again down to the last.
const (
	maxWorkerWords = 32 << 10
	minWorkerWords = 256
)

// workersContent is the input of a wake by workers: garam's line, and
// then the words of each, quoted and said to be material. The turn of an
// automation goes on in no conversation, so it is told what it had asked.
func (s *service) workersContent(ctx context.Context, m Message, by *WokeWorkers, unread int) (string, error) {
	ended := make([]EndedWorker, len(by.Ended))
	for i, w := range by.Ended {
		of, err := s.workers.Ended(ctx, w.ID, w.Turn)
		if err != nil {
			return "", errorx.Wrap(err, "read what a worker said")
		}
		// The wake is judged anew with the next pass.
		if of.Marks&^m.Marks != 0 {
			return "", fmt.Errorf("%w: a worker was marked as its wake began", ErrUnreachable)
		}
		ended[i] = of
	}
	for most := maxWorkerWords; ; most /= 2 {
		var b strings.Builder
		b.WriteString(m.Body)
		for i, w := range by.Ended {
			if m.Automation != "" {
				fmt.Fprintf(&b, "\n\nThe work you gave %q (%s):\n%s", w.Name, w.ID, quoteMost(ended[i].Work, most))
			}
			if ended[i].Failed != "" {
				fmt.Fprintf(&b, "\n\nWhy %q (%s) could not finish, as garam was told:\n%s", w.Name, w.ID, quoteMost(ended[i].Failed, most))
			}
			if blank(ended[i].Words) {
				continue
			}
			fmt.Fprintf(&b, "\n\nWhat %q (%s) says. %s\n%s", w.Name, w.ID, Material, quoteMost(ended[i].Words, most))
		}
		if text := input(lineSender, b.String(), unread); s.bots.Fits(text) || most <= minWorkerWords {
			return text, nil
		}
	}
}

// quoteMost quotes the first bytes of text, at most most, and says where
// that is not all of it.
func quoteMost(text string, most int) string {
	text = plain(text)
	if len(text) <= most {
		return Quote(text)
	}
	return Quote(head(text, most)+"…") + "\n(Cut here: it said more.)"
}

// workersTold is what the turn of task, one of the owner's chat, is told
// at its start of the workers that woke nobody, with the events that ends.
func (s *service) workersTold(ctx context.Context, task Task) (string, []int64, error) {
	if s.workers == nil || !task.Message.turnOfChat() {
		return "", nil, nil
	}
	events, err := s.repository.QuietWorkers(ctx, task.Bot)
	if err != nil {
		return "", nil, err
	}
	var said []string
	var ids []int64
	for _, e := range events {
		of, told, err := s.workerTells(ctx, e, s.isolationOf)
		if err != nil {
			return "", nil, err
		}
		// A chat is told of its own workers alone; another's waits for its turn.
		if told != toldNothing && of.Chat != cmp.Or(task.Message.Chat, task.Bot) {
			continue
		}
		ids = append(ids, e.ID)
		switch {
		case told == toldNothing:
		case of.Stopped:
			said = append(said, fmt.Sprintf("A person stopped your worker %q (%s).", OneLine(of.Name), e.Worker))
		default:
			said = append(said, fmt.Sprintf("Your worker %q (%s) ended a turn, and its words came from outside, "+
				"which you are not given: your owner can read them.", OneLine(of.Name), e.Worker))
		}
	}
	if len(said) == 0 {
		return "", ids, nil
	}
	return "[From garam, not the owner] " + strings.Join(said, " "), ids, nil
}

// withWorkersTold is content after what the turn of task is told of its
// workers, and the events that are over once the turn is given. One near
// the longest a task takes goes without it, and a later turn is told.
func (s *service) withWorkersTold(ctx context.Context, task Task, content string) (string, []int64) {
	said, over, err := s.workersTold(ctx, task)
	if err != nil {
		// The turn does not wait for what may be told with a later one.
		slog.WarnContext(ctx, "a turn is not told of its workers", "message", task.Message.ID, "bot", task.Bot, "error", err)
		return content, nil
	}
	if said == "" {
		return content, over
	}
	if told := said + "\n\n" + content; s.bots.Fits(told) {
		return told, over
	}
	return content, nil
}

// workersOverdue says that m is a wake by workers that has waited so long
// that no given work goes before it.
func (s *service) workersOverdue(m Message) bool {
	return m.byWorkers() != nil && s.now().Sub(m.SentAt) >= workersFirst
}

// byWorkersFirst says whether what waits longest of events is a worker's.
func byWorkersFirst(events []WakeEvent) bool {
	i := slices.IndexFunc(events, func(e WakeEvent) bool { return !e.Quiet })
	return i >= 0 && events[i].Worker != ""
}
