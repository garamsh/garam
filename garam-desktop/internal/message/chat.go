package message

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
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
}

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

// DeleteChat implements Service. It holds delivery to the chat's bots,
// so that no task of the chat is given while its records go, and removes
// the words only after every record is gone, so that deleting again
// finishes what failed (ADR-0413 decisions 4 and 9). The chat is read
// again until it holds nothing new, so that what a bot says meanwhile
// does not bring the chat back.
func (s *service) DeleteChat(ctx context.Context, with string) (Deletion, error) {
	said, release, err := s.holdChat(ctx, with)
	if err != nil {
		return Deletion{}, err
	}
	defer release()

	var deleted Deletion
	var ids []string
	forgotten := map[string]bool{}
	// beside are the lanes that are side Bots.
	beside := map[string]bool{}
	for {
		var added []string
		given := map[string][]string{}
		for _, m := range said {
			if forgotten[m.ID] {
				continue
			}
			forgotten[m.ID] = true
			added = append(added, m.ID)
			if m.Bot != "" {
				given[m.Lane] = append(given[m.Lane], m.ID)
				beside[m.Lane] = m.Lane != m.Bot
			}
		}
		if len(added) == 0 {
			break
		}
		ids = append(ids, added...)
		if err := s.forget(ctx, added, given, beside, &deleted); err != nil {
			return Deletion{}, err
		}
		if said, err = s.repository.ChatMessages(ctx, participant.OwnerID, with); err != nil {
			return Deletion{}, err
		}
	}
	// A further chat's side Bot goes with it.
	chat, err := s.repository.Chat(ctx, with)
	if err != nil && !errors.Is(err, ErrUnknownChat) {
		return Deletion{}, err
	}
	if err := s.repository.DeleteMessages(ctx, ids, with); err != nil {
		return Deletion{}, err
	}
	if chat.SideBot != "" && s.chatGone != nil {
		if err := s.chatGone(ctx, chat.SideBot); err != nil {
			// The chat is deleted; the sweep of the next run takes it.
			slog.WarnContext(ctx, "what a deleted chat left was not removed", "bot", chat.Bot, "error", err)
		}
	}
	// A suggestion is drawn from the words, so it goes with them.
	s.suggested.Delete(with)
	return deleted, nil
}

// forget ends the waiting tasks of the messages ids and has the daemon
// forget those given to each bot, saying in deleted what stays.
func (s *service) forget(
	ctx context.Context, ids []string, given map[string][]string, beside map[string]bool, deleted *Deletion,
) error {
	if err := s.repository.EndChatTasks(ctx, ids); err != nil {
		return err
	}
	for _, bot := range slices.Sorted(maps.Keys(given)) {
		kept, err := s.bots.Forget(ctx, bot, given[bot])
		if errors.Is(err, ErrGone) {
			// A side Bot that is not there was not yet made, or went with
			// its chat, and left nothing.
			deleted.BotRemoved = deleted.BotRemoved || !beside[bot]
			continue
		}
		if err != nil {
			return errorx.Wrap(err, "forget the conversation at the daemon")
		}
		if kept.By != "" {
			deleted.KeptBy = kept.By
			deleted.Missing = cmp.Or(kept.Missing, deleted.Missing)
			deleted.Retries = deleted.Retries || kept.Retries
		}
	}
	return nil
}

// holdChat answers the chat's messages with delivery held to every bot
// they gave a task, until release is called.
func (s *service) holdChat(ctx context.Context, with string) (said []ChatMessage, release func(), err error) {
	var bots []string
	release = func() {}
	for {
		said, err = s.repository.ChatMessages(ctx, participant.OwnerID, with)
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
