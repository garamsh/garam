package message

import (
	"context"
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
	return s.repository.SetChat(ctx, other.ID, change)
}

// DeleteChat implements Service. It holds delivery to the chat's bots,
// so that no task of the chat is given while its records go, and removes
// the words only after every record is gone, so that deleting again
// finishes what failed (ADR-0413 decisions 4 and 9).
func (s *service) DeleteChat(ctx context.Context, with string) (Deletion, error) {
	said, release, err := s.holdChat(ctx, with)
	if err != nil {
		return Deletion{}, err
	}
	defer release()

	ids := make([]string, 0, len(said))
	given := map[string][]string{}
	for _, m := range said {
		ids = append(ids, m.ID)
		if m.Bot != "" {
			given[m.Bot] = append(given[m.Bot], m.ID)
		}
	}
	if err := s.repository.EndChatTasks(ctx, ids); err != nil {
		return Deletion{}, err
	}
	var deleted Deletion
	for _, bot := range slices.Sorted(maps.Keys(given)) {
		kept, err := s.bots.Forget(ctx, bot, given[bot])
		if err != nil {
			return Deletion{}, errorx.Wrap(err, "forget the conversation at the daemon")
		}
		if kept != "" {
			deleted.KeptBy = kept
		}
	}
	if err := s.repository.DeleteMessages(ctx, ids); err != nil {
		return Deletion{}, err
	}
	return deleted, s.repository.ForgetChat(ctx, with)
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
	held, _ := s.delivering.LoadOrStore(bot, &sync.Mutex{})
	mu := held.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
