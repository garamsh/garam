package message

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a bot's waits (ADR-0450 decision 21).
const (
	// WaitsHeld is how many waits a bot holds at once.
	WaitsHeld = 30
	// MinWait is the nearest a wait's time is ahead, MaxWait the
	// farthest.
	MinWait = time.Minute
	MaxWait = 30 * 24 * time.Hour
	// NoteRunes is the most a bot writes of one.
	NoteRunes = 200
)

// When is the time of a wait: At, or After from now where it is set.
type When struct {
	At    time.Time
	After time.Duration
	// Watch is what is waited for where it is not the time itself, which
	// is then the deadline. About names it in the wake's line, and Data
	// is what reads it.
	Watch *Watched
	// Note is what the bot wrote of the wait, for its owner to read. No
	// wake carries it (ADR-0474).
	Note string
}

// Watched is something outside garam that a wait is for.
type Watched struct {
	About, Data string
}

// Watch is a wait for something watched that has not ended.
type Watch struct {
	ID, Bot, Data string
}

// How a watched wait ended before its deadline.
const (
	// EndChanged is a change of what was waited for.
	EndChanged = "changed"
	// EndUngiven is a bot no longer given what reads it.
	EndUngiven = "ungiven"
	// EndUnreadable is a thing that can no longer be read.
	EndUnreadable = "unreadable"
)

// Wait is one wake a bot asked for at a time of its choosing.
type Wait struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
	// For names what is waited for, and At is then its deadline.
	For string `json:"for,omitempty"`
	// Note is the bot's own words, on one line. They are a bot's text and
	// are shown as text.
	Note string `json:"note,omitempty"`
	// Bot made it, at Made, which is zero for a wait of before.
	Bot  string    `json:"bot,omitempty"`
	Made time.Time `json:"made,omitzero"`
	// Isolation is how the bot's isolation stood when it made it
	// (WithIsolation).
	Isolation string `json:"-"`
	// Chat is the further chat it was made in, empty for the first.
	Chat string `json:"-"`
}

// AddWait implements Service.
func (s *service) AddWait(ctx context.Context, bot, task string, when When) (Wait, error) {
	// Read before the lock, which no message waits on a daemon for, and
	// used where the turn keeps none. A switch after this leaves the
	// wait with the answer of before, and so drops it.
	isolation, unread := s.isolationOf(ctx, bot)
	s.deciding.Lock()
	defer s.deciding.Unlock()

	running, err := s.inHand(ctx, bot, task, "wait")
	if err != nil {
		return Wait{}, err
	}
	// The wait is of the isolation the turn started under, however the
	// bot stands by now.
	if running.UnderKept {
		isolation, unread = running.Under, nil
	}
	// A wait that could wake nobody is refused and not kept.
	if running.Sends().Outside() {
		return Wait{}, errorx.New(errorx.KindPermissionDenied,
			"a turn that read outside content cannot make a wait")
	}
	may, err := s.wakesItself(ctx, bot)
	if err != nil {
		return Wait{}, err
	}
	if !may {
		return Wait{}, errorx.New(errorx.KindPermissionDenied, "garam does not wake you on this PC")
	}
	now := s.now()
	at := when.At
	if when.After != 0 {
		at = now.Add(when.After)
	}
	if ahead := at.Sub(now); ahead < MinWait || ahead > MaxWait {
		return Wait{}, errorx.New(errorx.KindInvalidArgument,
			"a wait is for a time at least 1 minute and at most 30 days ahead")
	}
	held, err := s.repository.Waits(ctx, bot)
	if err != nil {
		return Wait{}, err
	}
	if len(held) >= WaitsHeld {
		return Wait{}, errorx.New(errorx.KindInvalidArgument,
			fmt.Sprintf("you hold %d waits, the most at once: cancel one first", WaitsHeld))
	}
	if unread != nil {
		return Wait{}, errorx.New(errorx.KindUnavailable, "garam could not read how you run: try again")
	}
	note := oneLine(when.Note)
	if blank(note) {
		note = ""
	}
	if utf8.RuneCountInString(note) > NoteRunes {
		return Wait{}, errorx.New(errorx.KindInvalidArgument,
			fmt.Sprintf("a note is at most %d characters", NoteRunes))
	}
	// Rounded up to the second, so that it is never early.
	w := Wait{
		ID: rand.Text(), At: at.Add(time.Second - 1).UTC().Truncate(time.Second),
		Bot: bot, Made: now.UTC().Truncate(time.Millisecond), Note: note, Isolation: isolation,
	}
	var watched Watched
	if when.Watch != nil {
		watched, w.For = *when.Watch, when.Watch.About
	}
	// One step deeper than the turn, so that a wait that makes another
	// ends at the chain's depth.
	chat := waitChat(bot, running)
	return w, s.repository.AddWait(ctx, WakeEvent{
		Bot: bot, Chat: chat, Sender: bot, Ref: w.ID, Due: w.At, Watch: watched.Data, About: watched.About,
		Note: w.Note, Made: w.Made, Isolation: w.Isolation, Beginner: running.Message.beginner(),
		// The turn's marks go on to the wake it asked for (decision 13).
		Origin: Origin{Chain: running.Message.Chain, Depth: running.Message.Depth + 1, Marks: running.Sends()},
	})
}

// waitChat is what a wait made by the turn running of bot says its chat
// is: empty for the first.
func waitChat(bot string, running Task) string {
	if running.Message.Chat == bot {
		return ""
	}
	return running.Message.Chat
}

// waitsOf are the waits made in the chat of the turn running.
func (s *service) waitsOf(ctx context.Context, bot string, running Task) ([]Wait, error) {
	all, err := s.repository.Waits(ctx, bot)
	chat := waitChat(bot, running)
	return slices.DeleteFunc(all, func(w Wait) bool { return w.Chat != chat }), err
}

// blank says whether text shows nothing: spaces and characters drawn
// as none, such as U+3164.
func blank(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool {
		return !unicode.IsSpace(r) && r != '\u2800' &&
			!unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector, unicode.Cf)
	})
}

// Waits implements Service.
func (s *service) Waits(ctx context.Context, bot, task string) ([]Wait, error) {
	running, err := s.inHand(ctx, bot, task, "list its waits")
	if err != nil {
		return nil, err
	}
	return s.waitsOf(ctx, bot, running)
}

// CancelWait implements Service.
func (s *service) CancelWait(ctx context.Context, bot, task, id string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	running, err := s.inHand(ctx, bot, task, "cancel a wait")
	if err != nil {
		return err
	}
	held, err := s.waitsOf(ctx, bot, running)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(held, func(w Wait) bool { return w.ID == id }) {
		return errNoSuchWait
	}
	return s.cancel(ctx, bot, id)
}

// HeldWaits implements Service.
func (s *service) HeldWaits(ctx context.Context) ([]Wait, error) {
	return s.repository.HeldWaits(ctx)
}

// DropWait implements Service.
func (s *service) DropWait(ctx context.Context, bot, id string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	return s.cancel(ctx, bot, id)
}

func (s *service) cancel(ctx context.Context, bot, id string) error {
	dropped, err := s.repository.CancelWait(ctx, bot, id)
	if err == nil && !dropped {
		return errNoSuchWait
	}
	return err
}

var errNoSuchWait = errorx.New(errorx.KindNotFound, "you hold no such wait")

// Watches implements Service.
func (s *service) Watches(ctx context.Context) ([]Watch, error) {
	return s.repository.Watches(ctx, s.now())
}

// Watching implements Service.
func (s *service) Watching(ctx context.Context, id, data string, seen time.Time) error {
	return s.repository.Watching(ctx, id, data, seen)
}

// EndWatch implements Service.
func (s *service) EndWatch(ctx context.Context, id, how string) error {
	return s.repository.EndWatch(ctx, id, how, s.now())
}
