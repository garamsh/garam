package message

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// The limits of the wakes between the owner's bots (ADR-0450 decision
// 17). An hour is the last 60 minutes.
const (
	// WakeDepth is the deepest a chain still wakes at.
	WakeDepth = 20
	// WakesPerHour is how many wakes a bot takes.
	WakesPerHour = 60
	// PairWakesPerHour is how many of them may name one sender with no
	// word of the owner's to the bot in between.
	PairWakesPerHour = 20

	wakeWindow = time.Hour
	// A bot whose wakes fail is woken again after firstBackoff, which
	// doubles up to maxBackoff, and the owner is told at failuresTold.
	firstBackoff = time.Minute
	maxBackoff   = time.Hour
	failuresTold = 5
	// senderRunes is the most of a sender's name a wake's line gives.
	senderRunes = 40
)

// Woke is what one wake was for.
type Woke struct {
	Messages int      `json:"messages"`
	Tasks    int      `json:"tasks"`
	Waits    int      `json:"waits,omitempty"`
	Names    []string `json:"names"`
	// Meeting is the title of the meeting that started, where one did.
	Meeting string `json:"meeting,omitempty"`
	// Page is that meeting's page.
	Page string `json:"page,omitempty"`
	// Switched are the bot's waits that ended with no wake, as how it is
	// isolated was switched. A line that holds them gives no task.
	Switched []SwitchedWait `json:"switched,omitempty"`
	// Idle names the bot's worker that was dismissed as nobody spoke to
	// it. A line that holds it gives no task.
	Idle string `json:"idle,omitempty"`
	// Given is the given work the line is of, where it is of one: the rest
	// is empty then.
	Given *GivenWork `json:"given,omitempty"`
	// Workers is what a wake by the bot's own workers is for. Given is
	// beside it where given work started them.
	Workers *WokeWorkers `json:"workers,omitempty"`
	// Stopped says the bot started on none of it, as the owner's stop
	// switch is on. No kept line says it.
	Stopped bool `json:"stopped,omitempty"`
}

// held is the line that says, in the chat with bot, which
// bots' messages it does not start on while the owner's stop switch is
// on; none where no message waits that would wake it.
func (s *service) held(ctx context.Context, bot string) (*Entry, error) {
	if s.waking == nil {
		return nil, nil
	}
	held, err := s.repository.StopSwitch(ctx)
	if err != nil || !held.On {
		return nil, err
	}
	letters, err := s.repository.Letters(ctx, bot)
	if err != nil {
		return nil, err
	}
	var senders []string
	var last time.Time
	count := 0
	for _, e := range letters {
		m, may, err := s.mayWake(ctx, e, s.isolationOf)
		if err != nil {
			return nil, err
		}
		if !may || m.Depth > WakeDepth {
			continue
		}
		count++
		if m.SentAt.After(last) {
			last = m.SentAt
		}
		if !slices.Contains(senders, e.Sender) {
			senders = append(senders, e.Sender)
		}
	}
	if count == 0 {
		return nil, nil
	}
	names, err := s.namesOf(ctx, senders)
	if err != nil {
		return nil, err
	}
	return &Entry{Message: Message{
		ID: heldLine + bot, Kind: KindChat, Sender: participant.OwnerID, Recipient: bot,
		SentAt: last, State: StateSent, Wake: true,
		Woke: &Woke{Messages: count, Names: s.shownNames(ctx, senders, names), Stopped: true},
	}}, nil
}

// heldLine begins the identifier of held's entry, which no message has:
// theirs hold no hyphen.
const heldLine = "held-"

// WakeEvent is something that happened to Bot and may wake it: Sender
// sent it the message Ref, or wrote to it in the task of the page Ref
// where Task. One with Due is a wait Bot made itself, whose Ref is the
// wait and whose Sender is Bot.
type WakeEvent struct {
	ID               int64
	Bot, Sender, Ref string
	// Chat is the further chat a wait was made in, empty for the first
	// chat and for every other event, which are the first chat's.
	Chat string
	Task bool
	// Origin is a task's and a wait's: a message keeps its own.
	Origin Origin
	Due    time.Time
	// Watch, About and Ended are a watched wait's (Watched).
	Watch, About, Ended string
	// Seen is when what is watched was last read, zero where never.
	Seen time.Time
	// Note and Made are a wait's (Wait), kept with it and read by no wake.
	Note string
	Made time.Time
	// Isolation is a wait's (Wait).
	Isolation string
	// Beginner is who began the turn that made the wait.
	Beginner Beginner
	// Worker is the worker of Bot whose turn Ref ended, empty for every
	// other event.
	Worker string
	// Pressed is a request the owner starts by a press, and Unfinished a
	// held one whose turn did not end.
	Pressed, Unfinished bool
	// Quiet is a letter that wakes nobody.
	Quiet bool
}

// LimitKind is what holds a bot's wakes back.
type LimitKind int

const (
	// LimitHour is the hour's or a chain's limit, LimitFailing wakes that
	// failed in a row.
	LimitHour LimitKind = iota
	LimitFailing
	// LimitWorkers is WorkerWakes.
	LimitWorkers
)

// Limited is a bot whose wakes are held back, and by what.
type Limited struct {
	Bot  string
	Kind LimitKind
}

// Origin is where what a bot writes in a task stands: its wake chain and
// depth, and the marks it passes on.
type Origin struct {
	Chain string `json:"chain"`
	Depth int    `json:"depth"`
	Marks Marks  `json:"marks"`
}

// WithWaking has a message between bots wake its recipient. may says
// whether a bot may wake another and be woken: one of this PC's,
// registered with no organization and isolated. Without it nothing
// wakes.
func WithWaking(may func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.waking = may }
}

// WithOwnWakes says whether what the owner or the bot itself set going,
// a meeting of the owner's or a wait of the bot's, may wake a bot: also
// one that runs with no sandbox (ADR-0451 decision 11). Without it those
// are judged as what another bot sends.
func WithOwnWakes(may func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.own = may }
}

// WithIsolation says how bot's isolation stands: the same answer only
// while it was not switched, and empty where it never was. A wait made
// under another answer is dropped. Without it no bot's is switched.
func WithIsolation(of func(ctx context.Context, bot string) (string, error)) Option {
	return func(s *service) { s.isolation = of }
}

// isolationOf is WithIsolation's answer for bot, ErrUnreachable where
// it cannot be read.
func (s *service) isolationOf(ctx context.Context, bot string) (string, error) {
	if s.isolation == nil {
		return "", nil
	}
	now, err := s.isolation(ctx, bot)
	if err != nil {
		return "", fmt.Errorf("%w: read the isolation of %s: %w", ErrUnreachable, bot, err)
	}
	return now, nil
}

// wakesItself is WithOwnWakes' answer for bot.
func (s *service) wakesItself(ctx context.Context, bot string) (bool, error) {
	switch {
	case s.own != nil:
		return s.own(ctx, bot)
	case s.waking != nil:
		return s.waking(ctx, bot)
	}
	return false, nil
}

// wake announces to each bot with nothing to do what waits for it, in
// one line that carries none of it (decisions 2 and 3). While the owner's
// stop switch is on, nothing but what they pressed is announced.
func (s *service) wake(ctx context.Context) error {
	if s.waking == nil {
		return nil
	}
	// Read before the lock, which no message waits on a daemon for.
	read, err := s.readIsolations(ctx)
	if err != nil {
		return err
	}
	s.deciding.Lock()
	defer s.deciding.Unlock()

	held, err := s.repository.StopSwitch(ctx)
	if err != nil {
		return err
	}
	if err := s.repository.SettleWakes(ctx, s.now()); err != nil {
		return err
	}
	if err := s.forgetPresses(ctx); err != nil {
		return err
	}
	if err := s.forgetSwitched(ctx, read.of); err != nil {
		return err
	}
	if err := s.holdWhatWaits(ctx); err != nil {
		return err
	}
	events, err := s.repository.WakeEvents(ctx, s.now())
	if err != nil {
		return err
	}
	bots := map[string][]WakeEvent{}
	var order []string
	for _, e := range events {
		if _, ok := bots[e.Bot]; !ok {
			order = append(order, e.Bot)
		}
		bots[e.Bot] = append(bots[e.Bot], e)
	}
	var failed []error
	for _, bot := range order {
		err := s.wakeBot(ctx, bot, bots[bot], held.On, read.of)
		if err != nil && !errors.Is(err, ErrUnreachable) {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("wake %s", bot)))
		}
	}
	return errors.Join(failed...)
}

// Origin implements Service.
func (s *service) Origin(ctx context.Context, bot, task string) (Origin, error) {
	sender, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return Origin{}, errorx.Wrap(err, fmt.Sprintf("find the sender %q", bot))
	}
	s.deciding.Lock()
	defer s.deciding.Unlock()

	m := s.message(KindMail, sender.ID, sender.ID, "", "")
	if err := s.place(ctx, &m, sender, task); err != nil {
		return Origin{}, err
	}
	return Origin{Chain: m.Chain, Depth: m.Depth, Marks: m.Marks}, nil
}

// Changes implements Service.
func (s *service) Changes(ctx context.Context) (int64, error) {
	return s.repository.LastWakeEvent(ctx)
}

// Happened implements Service.
func (s *service) Happened(ctx context.Context, from, to, page string, o Origin) error {
	if from == to || to == participant.OwnerID {
		return nil
	}
	return s.repository.AddTaskEvent(ctx, WakeEvent{Bot: to, Sender: from, Ref: page, Task: true, Origin: o})
}

// OwnerActed implements Service. What the owner did begins a chain of
// its own.
func (s *service) OwnerActed(ctx context.Context, to, page, act string, told bool) error {
	return s.repository.AddOwnerEvent(ctx, WakeEvent{
		Bot: to, Sender: participant.OwnerID, Ref: page, Task: true, Origin: Origin{Chain: act},
	}, act, told)
}

// ActsSince implements Service.
func (s *service) ActsSince(ctx context.Context) (time.Time, error) {
	return s.repository.ActsSince(ctx)
}

// ownerActed says that e is what the owner did on a task.
func (e WakeEvent) ownerActed() bool { return e.Task && e.Sender == participant.OwnerID }

// Seen implements Service.
func (s *service) Seen(ctx context.Context, bot, page string, upTo int64) error {
	return s.repository.SeenTask(ctx, bot, page, upTo)
}

// ForgetWakes implements Service.
func (s *service) ForgetWakes(ctx context.Context, bot string) error {
	return s.repository.ForgetWakes(ctx, bot)
}

// CanWake implements Service.
func (s *service) CanWake(ctx context.Context, bot string) (bool, error) {
	if s.waking == nil {
		return false, nil
	}
	return s.waking(ctx, bot)
}

// WakesFromBots implements Service.
func (s *service) WakesFromBots(ctx context.Context, bot string) (bool, error) {
	off, err := s.repository.WakeOff(ctx, bot)
	return !off, err
}

// SetWakesFromBots implements Service.
func (s *service) SetWakesFromBots(ctx context.Context, bot string, on bool) error {
	return s.repository.SetWakeOff(ctx, bot, !on)
}

// announced is an event a wake may name, with the message it is of.
type announced struct {
	event   WakeEvent
	message Message
}

// wakeBot wakes bot by those of events that may wake it now. What the
// owner pressed is their own start: it has a turn to itself, which neither
// the stop switch, a limit nor the wait after a failure holds. What the
// hour holds back stays for a later pass, what a chain's depth holds
// back waits for the owner, and both are told to the owner once
// (decision 20).
func (s *service) wakeBot(
	ctx context.Context, bot string, events []WakeEvent, stopped bool, stands isolationAnswer,
) error {
	for _, e := range events {
		if !e.Pressed {
			continue
		}
		m, may, err := s.mayWake(ctx, e, stands)
		if err != nil {
			return err
		}
		if may {
			return s.announce(ctx, bot, []announced{{event: e, message: m}})
		}
		if err := s.repository.DropWakeEvents(ctx, []int64{e.ID}); err != nil {
			return err
		}
	}
	if stopped {
		return nil
	}
	now := s.now()
	inRow, last, err := s.repository.WakeFailures(ctx, bot)
	if err != nil {
		return err
	}
	if err := s.repository.Limit(ctx, bot, LimitFailing, inRow >= failuresTold, now); err != nil {
		return err
	}
	if inRow > 0 && now.Before(last.Add(backoff(inRow))) {
		return nil
	}
	// What waits longest goes first, and where nothing of its kind may go,
	// or it cannot be judged, the other does.
	kinds := []func(context.Context, string, []WakeEvent, isolationAnswer) (bool, error){s.wakeByOthers, s.wakeByWorkers}
	if byWorkersFirst(events) {
		slices.Reverse(kinds)
	}
	var failed []error
	for _, wake := range kinds {
		made, err := wake(ctx, bot, events, stands)
		if err != nil && !errors.Is(err, ErrUnreachable) {
			failed = append(failed, err)
		}
		if made {
			break
		}
	}
	return errors.Join(failed...)
}

// wakeByOthers wakes bot by what is not its workers', and says whether
// it did.
func (s *service) wakeByOthers(ctx context.Context, bot string, events []WakeEvent, stands isolationAnswer) (bool, error) {
	now := s.now()
	made, err := s.repository.WakesSince(ctx, bot, now.Add(-wakeWindow))
	if err != nil {
		return false, err
	}
	word, err := s.repository.OwnersWord(ctx, bot)
	if err != nil {
		return false, err
	}
	pairSince := now.Add(-wakeWindow)
	if word.After(pairSince) {
		pairSince = word
	}
	var named []announced
	var dropped []int64
	limited := false
	for _, e := range events {
		// A quiet one wakes nobody, also where it could not be judged above.
		if e.Pressed || e.Quiet || e.Worker != "" {
			continue
		}
		m, may, err := s.mayWake(ctx, e, stands)
		if err != nil {
			return false, err
		}
		if !may {
			dropped = append(dropped, e.ID)
			continue
		}
		if m.Depth > WakeDepth {
			dropped, limited = append(dropped, e.ID), true
			continue
		}
		// A wake is a turn of one chat: another chat's waits for the next.
		if len(named) > 0 && e.Chat != named[0].event.Chat {
			continue
		}
		var pair int
		// The limit of a pair is of two bots, which a wait is not.
		if e.Due.IsZero() {
			if pair, err = s.repository.WakesNaming(ctx, bot, e.Sender, pairSince); err != nil {
				return false, err
			}
		}
		// Neither limit holds what the owner did (ADR-0504).
		if !e.ownerActed() && (made >= WakesPerHour || pair >= PairWakesPerHour) {
			limited = true
			continue
		}
		named = append(named, announced{event: e, message: m})
	}
	if err := s.repository.DropWakeEvents(ctx, dropped); err != nil {
		return false, err
	}
	if err := s.repository.Limit(ctx, bot, LimitHour, limited, now); err != nil || len(named) == 0 {
		return false, err
	}
	return true, s.announce(ctx, bot, named)
}

// backoff is how long after the last of failed wakes in a row the next
// one is made.
func backoff(failed int) time.Duration {
	wait := firstBackoff
	for i := 1; i < failed && wait < maxBackoff; i++ {
		wait *= 2
	}
	return min(wait, maxBackoff)
}

// stillWakes judges the pending wake task again by the rule it was made
// under, since what the rule reads may have changed. A wake that no
// longer holds is taken back: what may still wake waits to be announced
// again, the rest wakes nobody, and every message stays in the inbox.
func (s *service) stillWakes(ctx context.Context, task Task) (bool, error) {
	if woke := task.Message.Woke; woke.Page != "" {
		return s.stillMeets(ctx, task)
	}
	events, err := s.repository.EventsOf(ctx, task.Message.ID)
	if err != nil {
		return false, err
	}
	// What was pressed for it may have been taken away since.
	if len(events) == 0 {
		return false, s.repository.TakeBackWake(ctx, task.Message.ID)
	}
	if task.Message.byWorkers() != nil {
		return s.stillByWorkers(ctx, task, events)
	}
	var dropped []int64
	var ended []SwitchedWait
	for _, e := range events {
		_, may, err := s.mayWake(ctx, e, s.isolationOf)
		if err != nil {
			return false, err
		}
		if !may && !e.Due.IsZero() {
			switched, err := s.switched(ctx, e.Bot, e.Isolation, s.isolationOf)
			if err != nil {
				return false, err
			}
			if switched {
				ended = append(ended, SwitchedWait{For: e.About, At: e.Due})
			}
		}
		if !may {
			if _, err := s.holdForOwner(ctx, e); err != nil {
				return false, err
			}
			dropped = append(dropped, e.ID)
		}
	}
	// Only here is a request started: what is taken back below, or was
	// made and never given, stays unread.
	if len(dropped) == 0 {
		err := s.start(ctx, task.Bot, events)
		return err == nil, err
	}
	if err := s.repository.DropWakeEvents(ctx, dropped); err != nil {
		return false, err
	}
	if err := s.repository.TakeBackWake(ctx, task.Message.ID); err != nil {
		return false, err
	}
	return false, s.saySwitched(ctx, task.Bot, ended)
}

// stillMeets judges a meeting's pending wake again, which no event
// made: the bot may have been registered, or the meeting's page marked,
// since. One that no longer holds is taken back and not made again.
func (s *service) stillMeets(ctx context.Context, task Task) (bool, error) {
	may, err := s.wakesItself(ctx, task.Bot)
	if err != nil {
		return false, err
	}
	marks, err := s.repository.ItemsMarked(ctx, []string{task.Message.Woke.Page})
	if err != nil || (may && !marks.Outside()) {
		return err == nil, err
	}
	return false, s.repository.TakeBackWake(ctx, task.Message.ID)
}

// mayWake is the one rule of who wakes whom (decisions 4 to 8). It
// answers where the event stands, and false for every case it does not
// know: a sender or a bot it cannot vouch for, a message, a task or a
// wait with a mark, and a bot that is registered or not isolated. A wait
// has no sender but the bot, so who may wake it from others does not
// hold it back.
func (s *service) mayWake(ctx context.Context, e WakeEvent, stands isolationAnswer) (Message, bool, error) {
	m, known, err := s.happened(ctx, e)
	// Only the owner's press starts what is marked (ADR-0451 decision 15).
	if err != nil || !known || m.Marks.Outside() && !e.Pressed {
		return m, false, err
	}
	// A bot with no sandbox is given nothing that began away from this PC
	// (ADR-0457 decision 22), and a wake that carried it would hold back
	// all the wake carries.
	if m.Marks.Away() {
		open, err := s.unsandboxed(ctx, e.Bot)
		if err != nil || open {
			return m, false, err
		}
	}
	// A wake already announced for a wait is judged by this again.
	if !e.Due.IsZero() {
		switched, err := s.switched(ctx, e.Bot, e.Isolation, stands)
		if err != nil || switched {
			return m, false, err
		}
	}
	// A wait is the bot's own, and every other event one of a sender's.
	ids, waking := []string{e.Bot}, s.wakesItself
	if e.Due.IsZero() && !e.ownerActed() {
		waking = s.waking
		if e.Sender == e.Bot {
			return m, false, nil
		}
		// The switch is over what wakes with no press.
		if !e.Pressed {
			if off, err := s.repository.WakeOff(ctx, e.Bot); err != nil || off {
				return m, false, err
			}
		}
		ids = []string{e.Sender, e.Bot}
		// A bot with no sandbox is woken by another only where its owner
		// lets that one's requests start by themselves (ADR-0451
		// decisions 11 and 13), whether that one runs isolated or not.
		open, err := s.unsandboxed(ctx, e.Bot)
		if err != nil {
			return m, false, err
		}
		switch {
		case open:
			chosen, err := s.chosen(ctx, e)
			if err != nil || !chosen {
				return m, false, err
			}
			waking = s.wakesItself
		case e.Pressed:
			return m, false, nil
		}
	}
	for _, id := range ids {
		p, err := s.participants.Resolve(ctx, id)
		if errorx.IsKind(err, errorx.KindNotFound) {
			return m, false, nil
		}
		if err != nil {
			return m, false, err
		}
		if p.ID != id || p.Kind != participant.KindBot {
			return m, false, nil
		}
		may, err := waking(ctx, id)
		if err != nil || !may {
			return m, false, err
		}
	}
	return m, true, nil
}

// happened answers where e stands: the message it is of, or for a task
// its origin with what the task's page is marked.
func (s *service) happened(ctx context.Context, e WakeEvent) (Message, bool, error) {
	if !e.Due.IsZero() {
		return Message{Chain: e.Origin.Chain, Depth: e.Origin.Depth, Marks: e.Origin.Marks}, true, nil
	}
	if e.Task {
		marks, err := s.repository.ItemsMarked(ctx, []string{e.Ref})
		return Message{Chain: e.Origin.Chain, Depth: e.Origin.Depth, Marks: e.Origin.Marks | marks}, true, err
	}
	m, err := s.repository.Message(ctx, e.Ref)
	if errors.Is(err, ErrUnknown) {
		return Message{}, false, nil
	}
	return m, err == nil && m.Sender == e.Sender && m.Recipient == e.Bot, err
}

// announce gives bot one wake for all of named, which are of one chat: a
// turn of that chat with the owner, in the deepest chain among them
// (decisions 6 and 18).
func (s *service) announce(ctx context.Context, bot string, named []announced) error {
	deepest := named[0].message
	var marks Marks
	var senders []string
	var ids []int64
	var ended []string
	tasks, owners := 0, 0
	for _, a := range named {
		marks |= a.message.Marks
		ids = append(ids, a.event.ID)
		switch {
		case !a.event.Due.IsZero():
			ended = append(ended, waitLine(a.event))
		case a.event.Task:
			tasks++
		}
		if a.event.ownerActed() {
			owners++
		}
		if a.event.Due.IsZero() && !slices.Contains(senders, a.event.Sender) {
			senders = append(senders, a.event.Sender)
		}
		if a.message.Depth > deepest.Depth {
			deepest = a.message
		}
	}
	names, err := s.namesOf(ctx, senders)
	if err != nil {
		return err
	}
	messages := len(named) - tasks - len(ended)
	m := s.message(KindChat, participant.OwnerID, bot, wakeLine(messages, tasks, names, ended), "")
	m.Chain, m.Depth, m.Chat = deepest.Chain, deepest.Depth, named[0].event.Chat
	// What the owner pressed has a turn to itself, and is their start.
	m.ByItself, m.Wake, m.Marks = !named[0].event.Pressed, true, marks
	m.Beginner = oneBeginner(named)
	m.Woke = &Woke{Messages: messages, Tasks: tasks, Waits: len(ended), Names: s.shownNames(ctx, senders, names)}
	// The hour's limit counts the senders a wake names, and a wake of
	// waits alone names the bot. The owner is not counted, so a wake of
	// what they did alone is none of the hour's.
	counted := slices.DeleteFunc(slices.Clone(senders), func(id string) bool { return id == participant.OwnerID })
	if len(counted) == 0 && owners < len(named) {
		counted = []string{bot}
	}
	senders = counted
	err = s.repository.AddWake(ctx, m, ids, senders)
	if errors.Is(err, ErrUnknownChat) {
		// The chat was deleted as the event was made. It wakes nobody, and
		// left it would stay ahead of the bot's other events.
		return s.repository.DropWakeEvents(ctx, ids)
	}
	return err
}

// namesOf are the names of senders as a wake's line tells them to a
// bot.
func (s *service) namesOf(ctx context.Context, senders []string) ([]string, error) {
	names := make([]string, len(senders))
	for i, id := range senders {
		p, err := s.participants.Resolve(ctx, id)
		if err != nil {
			return nil, err
		}
		names[i] = OneLine(p.Name)
	}
	return names, nil
}

// shownNames are names, those of senders, as the app says them to the
// owner: the owner under the name they are signed in by, never this
// PC's account. Where they have none the line names nobody, since naming
// the others alone would give them what the owner did.
func (s *service) shownNames(ctx context.Context, senders, names []string) []string {
	i := slices.Index(senders, participant.OwnerID)
	if i < 0 {
		return names
	}
	own := ""
	if s.ownerName != nil {
		own = OneLine(s.ownerName(ctx))
	}
	if own == "" {
		return []string{}
	}
	shown := slices.Clone(names)
	shown[i] = own
	return shown
}

// wakeLine is all a wake says: how many messages and task changes came
// and from whom, and how each of the bot's own waits ended.
func wakeLine(messages, tasks int, names, waits []string) string {
	var came []string
	tools := "inbox"
	if messages > 0 {
		came = append(came, counted(messages, "new message"))
	}
	if tasks > 0 {
		came = append(came, counted(tasks, "task change"))
		tools = "task"
		if messages > 0 {
			tools = "inbox and task"
		}
	}
	line := "[From garam, not the owner]"
	if len(came) > 0 {
		line += fmt.Sprintf(" %s: %s. Read them with your %s tools.",
			strings.Join(came, ", "), strings.Join(names, ", "), tools)
	}
	for _, wait := range waits {
		line += " " + wait
	}
	return line
}

// waitLine says how the wait e ended. It holds what the bot itself
// named and nothing that was read for it.
func waitLine(e WakeEvent) string {
	switch {
	case e.Watch == "":
		return fmt.Sprintf("The time you waited for has come: %s.", e.Due.UTC().Format(time.RFC3339))
	case e.Ended == EndChanged:
		return fmt.Sprintf("The state of %s changed.", e.About)
	case e.Ended == EndUngiven:
		return fmt.Sprintf("Your wait for %s ended: you are no longer given the GitHub connector.", e.About)
	case e.Ended == EndUnreadable:
		return fmt.Sprintf("Your wait for %s ended: it can no longer be read.", e.About)
	}
	// The deadline: what happened since the last read is not known here.
	if e.Seen.IsZero() {
		return fmt.Sprintf("Your wait for %s ended at its time, and garam never read it: read it now.", e.About)
	}
	return fmt.Sprintf("Your wait for %s ended at its time. It had not changed when garam last read it, at %s.",
		e.About, e.Seen.UTC().Format(time.RFC3339))
}

func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// oneLine is text on one line, with no control or formatting character.
func oneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf)
	}), " ")
}

// OneLine is name as a wake's line gives it, a sender's or a meeting's:
// it is another's text, so it is one line, of bounded length, with no
// control character (decision 2).
func OneLine(name string) string {
	name = oneLine(name)
	if runes := []rune(name); len(runes) > senderRunes {
		return string(runes[:senderRunes]) + "…"
	}
	return name
}

// Woken implements Service.
func (s *service) Woken(ctx context.Context, bot, task string) (bool, error) {
	running, err := s.inHand(ctx, bot, task, "read")
	if errors.Is(err, ErrNoTask) {
		return false, nil
	}
	m := running.Message
	return m.Wake && (m.given() == nil || m.byWorkers() != nil), err
}

// TellLimited implements Service.
func (s *service) TellLimited(ctx context.Context, tell func(Limited) error) error {
	bots, err := s.repository.ClaimLimited(ctx, s.now())
	if err != nil {
		return err
	}
	var failed []error
	for _, bot := range bots {
		failed = append(failed, tell(bot))
	}
	return errors.Join(failed...)
}
