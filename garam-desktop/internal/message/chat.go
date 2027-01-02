package message

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// Chat is one chat of the owner with a bot (ADR-0505 decisions 1 to 7).
// A bot's first chat has the bot's ID, so what names a bot's one chat
// names it still; another has an ID of its own and runs as a Bot of its
// own at the daemon.
type Chat struct {
	ID  string `json:"id"`
	Bot string `json:"bot"`
	// First says it is the bot's first chat.
	First bool `json:"first"`
	// Name is empty for a chat nothing has named.
	Name     string      `json:"name"`
	NamedBy  ChatNamedBy `json:"namedBy,omitempty"`
	Archived bool        `json:"archived"`
	// SideBot is the name of the Bot at the daemon that runs the chat,
	// empty for a first chat, which the bot itself runs.
	SideBot   string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	// NamedAt is when the name was last given, zero for none.
	NamedAt time.Time `json:"-"`
	// TurnedAt is when the last turn of it ended, zero for none.
	TurnedAt time.Time `json:"turnedAt,omitzero"`
}

// Lane is what the chat's tasks run in (Task.Lane).
func (c Chat) Lane() string { return cmp.Or(c.SideBot, c.Bot) }

// ChatNamedBy says who gave a chat its name.
type ChatNamedBy string

// Who names a chat. The owner's name stays; a bot's replaces what the
// first message gave.
const (
	NamedByMessage ChatNamedBy = "message"
	NamedByBot     ChatNamedBy = "bot"
	NamedByOwner   ChatNamedBy = "owner"
)

// ErrUnknownChat is an ID that is no chat of the bot it is used for.
var ErrUnknownChat = errorx.New(errorx.KindNotFound, "there is no such chat")

// ErrNoNewChats is a new chat asked of a hub that makes none.
var ErrNoNewChats = errorx.New(errorx.KindFailedPrecondition, "a bot has one chat here")

// WithNewChats lets the owner begin further chats with a bot.
func WithNewChats() Option {
	return func(s *service) { s.newChats = true }
}

// ChatBots makes the side Bot side hold a chat of bot's, as bot is now,
// before a turn is given to it. It answers false where bot's chats do not
// run apart: they then take turns as bot.
type ChatBots func(ctx context.Context, side, bot string) (apart bool, err error)

// WithChatBots has each further chat's turns run in a side Bot of its
// own (ADR-0505 decision 1). Without it every chat takes turns as its bot.
func WithChatBots(bots ChatBots) Option {
	return func(s *service) { s.chatBots = bots }
}

// ErrKeysUnread is a chat whose side Bot cannot be given its secrets
// while the keyring is locked.
var ErrKeysUnread = errorx.New(errorx.KindUnavailable, "the keys cannot be read now")

// chatRests is how long a further chat has had no turn before its side
// Bot is stopped (ADR-0505 decision 4).
const chatRests = 10 * time.Minute

// RestingChat is a further chat that had no turn for a while and that
// nothing waits on: no turn to come, no open card and no wait.
type RestingChat struct {
	Bot, Side string
	// Since is when its last turn ended, or when the chat was made.
	Since time.Time
}

// ChatRest stops the side Bot side, and answers false where something
// still runs there.
type ChatRest func(ctx context.Context, side string) (rested bool, err error)

// WithChatRest has the side Bot of a chat that rests stopped. The chat's
// next turn starts it again.
func WithChatRest(rest ChatRest) Option {
	return func(s *service) { s.chatRest = rest }
}

// restChats stops the side Bots of the chats that rest.
func (s *service) restChats(ctx context.Context) error {
	if s.chatRest == nil {
		return nil
	}
	resting, err := s.repository.RestingChats(ctx, s.now().Add(-chatRests))
	if err != nil {
		return err
	}
	var failed []error
	for _, chat := range resting {
		// Asked of the daemon once for one rest.
		if since, done := s.rested.Load(chat.Side); done && chat.Since.Equal(since.(time.Time)) {
			continue
		}
		if err := s.restChat(ctx, chat); err != nil && !errors.Is(err, ErrUnreachable) {
			failed = append(failed, fmt.Errorf("stop a resting chat of %s: %w", chat.Bot, err))
		}
	}
	return errors.Join(failed...)
}

// restChat stops chat's side Bot with its lane held, so that no turn is
// given to it meanwhile.
func (s *service) restChat(ctx context.Context, chat RestingChat) error {
	release, held := s.tryHoldLane(Task{Bot: chat.Bot, Lane: chat.Side})
	if !held {
		return nil
	}
	defer release()
	rested, err := s.chatRest(ctx, chat.Side)
	if rested {
		s.rested.Store(chat.Side, chat.Since)
	}
	return err
}

// ChatGone removes the side Bot of a deleted chat and what it was given.
type ChatGone func(ctx context.Context, side string) error

// WithChatGone has a deleted chat's side Bot removed.
func WithChatGone(gone ChatGone) Option {
	return func(s *service) { s.chatGone = gone }
}

// ChatSweep removes what is left of chats that were deleted.
type ChatSweep func(ctx context.Context) error

// WithChatSweep has sweep run with the deliveries until it has succeeded
// once.
func WithChatSweep(sweep ChatSweep) Option {
	return func(s *service) { s.chatSweep = sweep }
}

// ChatSides implements Service.
func (s *service) ChatSides(ctx context.Context) (map[string][]string, error) {
	return s.repository.ChatSides(ctx)
}

// ChatOfSide implements Service.
func (s *service) ChatOfSide(ctx context.Context, side string) (string, bool, error) {
	chat, found, err := s.repository.ChatOfSide(ctx, side)
	return chat.ID, found, err
}

// Caller implements Service.
func (s *service) Caller(ctx context.Context, name, task string) (string, error) {
	chat, found, err := s.repository.ChatOfSide(ctx, name)
	if err != nil {
		return "", err
	}
	bot := name
	if found {
		bot = chat.Bot
	}
	t, err := s.repository.Task(ctx, task)
	switch {
	case errors.Is(err, ErrUnknown) && !found:
		return bot, nil
	case errors.Is(err, ErrUnknown):
		return "", ErrNoTask
	case err != nil:
		return "", err
	// A turn is called from the Bot it was given to and no other.
	case t.Lane != name && (found || t.Bot == name):
		return "", ErrNoTask
	}
	return bot, nil
}

// sideBot draws the name of a further chat's Bot at the daemon.
func sideBot() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "chat-" + hex.EncodeToString(b)
}

// NewChats implements Service.
func (s *service) NewChats() bool { return s.newChats }

// FirstWords names a chat by what began it: its first line, cut short.
func FirstWords(body string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) <= firstWordsMax {
		return line
	}
	return strings.TrimSpace(string([]rune(line)[:firstWordsMax])) + "…"
}

const firstWordsMax = 40

// Chats implements Service.
func (s *service) Chats(ctx context.Context, bot string) ([]Chat, error) {
	return s.repository.Chats(ctx, bot)
}

// Chat implements Service.
func (s *service) Chat(ctx context.Context, id string) (Chat, error) {
	return s.repository.Chat(ctx, id)
}

// MaxChatName is the most characters of a name the owner gives a chat.
const MaxChatName = 80

// ErrChatName is a name longer than MaxChatName.
var ErrChatName = errorx.New(errorx.KindInvalidArgument, "the chat's name is too long")

// ChatChange is what the owner changes of a chat; a nil field stays.
type ChatChange struct {
	// Name replaces the chat's name, and an empty one removes it.
	Name     *string `json:"name,omitempty"`
	Archived *bool   `json:"archived,omitempty"`
}

// ChatMessage is one message of a chat, and the bot it gave a task,
// empty where it woke none.
type ChatMessage struct {
	ID  string
	Bot string
	// Lane is the Bot at the daemon the task was given to.
	Lane string
}

// ChatCut is a deletion of a chat that was asked for and has not ended. It
// takes what the chat held when it was asked for and what bots answer to
// that, and nothing else said later.
type ChatCut struct {
	Chat string
	Bot  string
	// UpTo bounds the messages it takes by their sequence, zero once they
	// are gone, and AskedAt bounds the cards.
	AskedAt time.Time
	UpTo    int64
	// Tries counts the times finishing it failed, and NextAt is when it is
	// tried again.
	Tries  int
	NextAt time.Time
}

// ErrDeletedAgain is a deletion another one of the same chat took over.
var ErrDeletedAgain = errorx.New(errorx.KindAborted, "the chat is being deleted again")

// The waits between the tries at a deletion that keeps failing.
const (
	firstRetry   = 5 * time.Second
	longestRetry = 6 * time.Hour
)

// Deletion says what a deleted chat left.
type Deletion struct {
	// KeptBy is the engine that keeps a record of the conversation which
	// the PC's daemon cannot remove, empty where nothing is left.
	KeptBy string `json:"keptBy"`
	// Missing names the program this PC lacks to remove that record, empty
	// where that is not why it stays.
	Missing string `json:"missing"`
	// Retries says that the PC goes on trying to remove that record.
	Retries bool `json:"retries"`
	// BotRemoved says a bot of the conversation is gone from the PC's
	// daemon, so what its engine recorded may still be there.
	BotRemoved bool `json:"botRemoved"`
	// AskedAt is when the deletion was asked for, which what goes with the
	// chat is bounded by.
	AskedAt time.Time `json:"-"`
}

// left says whether the deletion left anything to tell.
func (d Deletion) left() bool { return d.KeptBy != "" || d.BotRemoved }

// SetChat implements Service.
func (s *service) SetChat(ctx context.Context, with string, change ChatChange) error {
	if change.Name != nil {
		name := strings.TrimSpace(*change.Name)
		if utf8.RuneCountInString(name) > MaxChatName {
			return ErrChatName
		}
		change.Name = &name
	}
	id, err := s.chatNamed(ctx, with)
	if err != nil {
		return err
	}
	// An archived chat is read and not written, as a deleted Bot's is.
	if change.Archived != nil && *change.Archived {
		s.suggested.Delete(id)
	}
	return s.repository.SetChat(ctx, id, change)
}

// chatNamed answers the ID of the chat with names: a chat's own ID, or
// a participant, whose first chat it is.
func (s *service) chatNamed(ctx context.Context, with string) (string, error) {
	chat, err := s.repository.Chat(ctx, with)
	if err == nil {
		return chat.ID, nil
	}
	if !errors.Is(err, ErrUnknownChat) {
		return "", err
	}
	other, err := s.participants.Resolve(ctx, with)
	if err != nil {
		return "", errorx.Wrap(err, "find the chat")
	}
	return other.ID, nil
}

// DeleteChat implements Service. It takes what the chat held when it was
// asked for, and what is said meanwhile stays in the chat. It holds
// delivery to the chat's bots, so that no task of the chat is given while
// its records go, and removes the words only after every record is gone,
// so that deleting again finishes what failed (ADR-0413 decisions 4 and
// 9). It is kept as asked for until EndDeletion, so that ResumeDeletions
// finishes one that was cut off; one that answered with a failure is the
// owner's to ask again (ADR-0413 errata).
func (s *service) DeleteChat(ctx context.Context, with string) (Deletion, error) {
	defer s.hold(deletionOf + with)()
	cut, err := s.repository.BeginDeletion(ctx, with, s.now().UTC())
	if err != nil {
		return Deletion{}, err
	}
	deleted, err := s.deleteCut(ctx, cut)
	if err == nil {
		return deleted, nil
	}
	// A context that ended is the app closing, or the asker gone.
	if ctx.Err() != nil {
		return Deletion{}, err
	}
	return Deletion{}, errors.Join(err, s.repository.EndDeletion(context.WithoutCancel(ctx), with))
}

// EndDeletion implements Service.
func (s *service) EndDeletion(ctx context.Context, chat string) error {
	return s.repository.EndDeletion(ctx, chat)
}

// ResumeDeletions implements Service.
func (s *service) ResumeDeletions(ctx context.Context, drop DropOfChat) error {
	all, err := s.repository.Deletions(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, cut := range all {
		if cut.NextAt.After(s.now()) {
			continue
		}
		if err := s.resume(ctx, cut.Chat, drop); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// resume finishes the deletion of chat, unless one is under way.
func (s *service) resume(ctx context.Context, chat string, drop DropOfChat) error {
	mu := s.delivery(deletionOf + chat)
	if !mu.TryLock() {
		return nil
	}
	defer mu.Unlock()
	// Read again under the lock: the one listed may have ended or been
	// asked for again since.
	all, err := s.repository.Deletions(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(all, func(c ChatCut) bool { return c.Chat == chat })
	if at < 0 {
		return nil
	}
	cut := all[at]
	deleted, err := s.deleteCut(ctx, cut)
	if err == nil && drop != nil {
		err = drop(ctx, cut.Bot, cut.Chat, cut.AskedAt)
	}
	// What stays at the engine is said once, also while the rest is tried
	// again.
	if deleted.left() {
		err = errors.Join(err, s.repository.KeepLeft(ctx, cut, deleted))
	}
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		wait := min(firstRetry<<min(cut.Tries, 20), longestRetry)
		return errors.Join(err, s.repository.DeferDeletion(ctx, cut.Chat, s.now().Add(wait)))
	}
	return s.repository.EndDeletion(ctx, cut.Chat)
}

// deletionOf names the lock of one chat's deletion among those delivery
// holds.
const deletionOf = "deletion of "

// TakeLeft implements Service.
func (s *service) TakeLeft(ctx context.Context, bot string) (Deletion, error) {
	return s.repository.TakeLeft(ctx, bot)
}

// deleteCut deletes what cut takes.
func (s *service) deleteCut(ctx context.Context, cut ChatCut) (Deletion, error) {
	// First, and before delivery is held: the chat's workers go before
	// anything of the chat does.
	if s.closes != nil {
		release, err := s.closes(ctx, cut.Bot, cut.Chat, cut.AskedAt)
		if release != nil {
			defer release()
		}
		if err != nil {
			return Deletion{}, errorx.Wrap(err, "dismiss the chat's workers")
		}
	}
	said, release, err := s.holdCut(ctx, cut)
	if err != nil {
		return Deletion{}, err
	}
	defer release()

	deleted := Deletion{AskedAt: cut.AskedAt}
	ids := make([]string, 0, len(said))
	given := map[string][]string{}
	// beside are the lanes that are side Bots.
	beside := map[string]bool{}
	for _, m := range said {
		ids = append(ids, m.ID)
		if m.Bot != "" {
			given[m.Lane] = append(given[m.Lane], m.ID)
			beside[m.Lane] = m.Lane != m.Bot
		}
	}
	// kept is what the daemon says stays of each lane's messages.
	kept := map[string]Kept{}
	if len(ids) > 0 {
		if err := s.forget(ctx, ids, given, beside, kept, &deleted); err != nil {
			return Deletion{}, err
		}
	}
	chat, err := s.repository.Chat(ctx, cut.Chat)
	if err != nil && !errors.Is(err, ErrUnknownChat) {
		return Deletion{}, err
	}
	if err := s.repository.DeleteCut(ctx, cut, ids); err != nil {
		return Deletion{}, err
	}
	// A further chat's side Bot goes with it, and stays with a chat that
	// was written in since.
	removed := ""
	if chat.SideBot != "" && s.chatGone != nil {
		switch _, err := s.repository.Chat(ctx, cut.Chat); {
		case errors.Is(err, ErrUnknownChat):
			if err := s.chatGone(ctx, chat.SideBot); err != nil {
				// The chat is deleted; the sweep of the next run takes it.
				slog.WarnContext(ctx, "what a deleted chat left was not removed", "bot", chat.Bot, "error", err)
				break
			}
			removed = chat.SideBot
		case err != nil:
			slog.WarnContext(ctx, "what a deleted chat left was not removed", "bot", chat.Bot, "error", err)
		}
	}
	// What an engine keeps of a side Bot's tasks is in that Bot's own
	// folders, so it went with the Bot, whatever the daemon said before.
	for _, lane := range slices.Sorted(maps.Keys(kept)) {
		if k := kept[lane]; lane != removed {
			deleted.KeptBy = k.By
			deleted.Missing = cmp.Or(k.Missing, deleted.Missing)
			deleted.Retries = deleted.Retries || k.Retries
		}
	}
	// A suggestion is drawn from the words, so it goes with them.
	s.suggested.Delete(cut.Chat)
	return deleted, nil
}

// forget ends the waiting tasks of the messages ids and has the daemon
// forget those given to each bot, saying in deleted what stays.
func (s *service) forget(
	ctx context.Context, ids []string, given map[string][]string, beside map[string]bool,
	kept map[string]Kept, deleted *Deletion,
) error {
	if err := s.repository.EndChatTasks(ctx, ids); err != nil {
		return err
	}
	for _, bot := range slices.Sorted(maps.Keys(given)) {
		k, err := s.bots.Forget(ctx, bot, given[bot])
		if errors.Is(err, ErrGone) {
			// A side Bot that is not there was not yet made, or went with
			// its chat, and left nothing.
			deleted.BotRemoved = deleted.BotRemoved || !beside[bot]
			continue
		}
		if err != nil {
			return errorx.Wrap(err, "forget the conversation at the daemon")
		}
		if k.By != "" {
			kept[bot] = k
		}
	}
	return nil
}

// holdCut answers the messages cut takes with delivery held to every bot
// they gave a task, until release is called.
func (s *service) holdCut(ctx context.Context, cut ChatCut) (said []ChatMessage, release func(), err error) {
	var bots []string
	release = func() {}
	for {
		said, err = s.repository.CutMessages(ctx, cut)
		if err != nil {
			release()
			return nil, nil, err
		}
		more := slices.Clone(bots)
		for _, m := range said {
			if m.Bot != "" && !slices.Contains(more, m.Bot) {
				more = append(more, m.Bot)
			}
		}
		if len(more) == len(bots) {
			return said, release, nil
		}
		// Taken anew in one order, so that two deletions cannot wait on
		// each other.
		release()
		slices.Sort(more)
		bots = more
		releases := make([]func(), 0, len(bots))
		for _, bot := range bots {
			releases = append(releases, s.hold(bot))
		}
		release = func() {
			for _, r := range releases {
				r()
			}
		}
	}
}

// hold holds delivery to every lane of bot until release is called.
func (s *service) hold(bot string) (release func()) {
	mu := s.delivery(bot)
	mu.Lock()
	return mu.Unlock
}

// holdLane holds delivery to the lane of task until release is called,
// and leaves the bot's other lanes going.
func (s *service) holdLane(task Task) (release func()) {
	bot, lane := s.delivery(task.Bot), s.laneDelivery(task.Lane)
	bot.RLock()
	lane.Lock()
	return func() {
		lane.Unlock()
		bot.RUnlock()
	}
}

// tryHoldLane is holdLane where nothing holds the lane, and else reports
// false.
func (s *service) tryHoldLane(task Task) (release func(), held bool) {
	bot, lane := s.delivery(task.Bot), s.laneDelivery(task.Lane)
	if !bot.TryRLock() {
		return nil, false
	}
	if !lane.TryLock() {
		bot.RUnlock()
		return nil, false
	}
	return func() {
		lane.Unlock()
		bot.RUnlock()
	}, true
}

// delivery is what holds delivery to bot: to write for all of its lanes,
// and to read for one of them.
func (s *service) delivery(bot string) *sync.RWMutex {
	held, _ := s.delivering.LoadOrStore(bot, &sync.RWMutex{})
	return held.(*sync.RWMutex)
}

// laneDelivery is what holds delivery to one lane.
func (s *service) laneDelivery(lane string) *sync.Mutex {
	held, _ := s.lanes.LoadOrStore(lane, &sync.Mutex{})
	return held.(*sync.Mutex)
}
