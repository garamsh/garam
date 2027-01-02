package message

import (
	"cmp"
	"context"
	"errors"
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

// AskedCall implements Service.
func (s *service) AskedCall(ctx context.Context, bot, task, call string) error {
	if _, err := s.inHand(ctx, bot, task, "keep the call"); err != nil {
		return err
	}
	return s.repository.KeepCall(ctx, task, call)
}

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
}

// Unfinished is a chat of Bot's whose deletion was cut off.
type Unfinished struct {
	Chat string
	Bot  string
	// WrittenSince says the owner wrote in the chat after asking for the
	// deletion.
	WrittenSince bool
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
// does not bring the chat back. It is kept as asked for until it answers,
// so that ResumeDeletions finishes one the app's end cut off; one that
// failed is the owner's to ask again (ADR-0413 errata).
func (s *service) DeleteChat(ctx context.Context, with string) (Deletion, error) {
	if err := s.repository.BeginDeletion(ctx, with, s.now().UTC()); err != nil {
		return Deletion{}, err
	}
	deleted, err := s.deleteChat(ctx, with)
	// A context that ended is the app closing, or the asker gone.
	if err != nil && ctx.Err() != nil {
		return Deletion{}, err
	}
	if ended := s.repository.EndDeletion(context.WithoutCancel(ctx), with); ended != nil {
		err = errors.Join(err, ended)
	}
	if err != nil {
		return Deletion{}, err
	}
	return deleted, nil
}

// ResumeDeletions implements Service. A chat the owner has written in
// since is left as it is, so that no word written after the deletion was
// asked for goes with it.
func (s *service) ResumeDeletions(ctx context.Context) ([]Unfinished, error) {
	all, err := s.repository.Deletions(ctx)
	if err != nil {
		return nil, err
	}
	var finished []Unfinished
	var failed []error
	for _, d := range all {
		if !d.WrittenSince {
			if _, err := s.deleteChat(ctx, d.Chat); err != nil {
				failed = append(failed, err)
				continue
			}
			finished = append(finished, d)
		}
		if err := s.repository.EndDeletion(ctx, d.Chat); err != nil {
			failed = append(failed, err)
		}
	}
	return finished, errors.Join(failed...)
}

// deleteChat is DeleteChat without what keeps it as asked for.
func (s *service) deleteChat(ctx context.Context, with string) (Deletion, error) {
	said, release, err := s.holdChat(ctx, with)
	if err != nil {
		return Deletion{}, err
	}
	defer release()

	var deleted Deletion
	var ids []string
	forgotten := map[string]bool{}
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
				given[m.Bot] = append(given[m.Bot], m.ID)
			}
		}
		if len(added) == 0 {
			break
		}
		ids = append(ids, added...)
		if err := s.forget(ctx, added, given, &deleted); err != nil {
			return Deletion{}, err
		}
		if said, err = s.repository.ChatMessages(ctx, participant.OwnerID, with); err != nil {
			return Deletion{}, err
		}
	}
	if err := s.repository.DeleteMessages(ctx, ids); err != nil {
		return Deletion{}, err
	}
	// A suggestion is drawn from the words, so it goes with them.
	s.suggested.Delete(with)
	return deleted, s.repository.ForgetChat(ctx, with)
}

// forget ends the waiting tasks of the messages ids and has the daemon
// forget those given to each bot, saying in deleted what stays.
func (s *service) forget(ctx context.Context, ids []string, given map[string][]string, deleted *Deletion) error {
	if err := s.repository.EndChatTasks(ctx, ids); err != nil {
		return err
	}
	for _, bot := range slices.Sorted(maps.Keys(given)) {
		kept, err := s.bots.Forget(ctx, bot, given[bot])
		if errors.Is(err, ErrGone) {
			deleted.BotRemoved = true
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

// hold holds delivery to bot until release is called.
func (s *service) hold(bot string) (release func()) {
	mu := s.delivery(bot)
	mu.Lock()
	return mu.Unlock
}

// delivery is what holds delivery to bot.
func (s *service) delivery(bot string) *sync.Mutex {
	held, _ := s.delivering.LoadOrStore(bot, &sync.Mutex{})
	return held.(*sync.Mutex)
}
