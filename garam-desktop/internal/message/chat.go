package message

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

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
	other, err := s.participants.Resolve(ctx, with)
	if err != nil {
		return errorx.Wrap(err, "find the chat")
	}
	// An archived chat is read and not written, as a deleted Bot's is.
	if change.Archived != nil && *change.Archived {
		s.suggested.Delete(other.ID)
	}
	return s.repository.SetChat(ctx, other.ID, change)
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
