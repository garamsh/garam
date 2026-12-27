package remote

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// ErrNoBot is a bot, chat or message that the devices are not served,
// whether it is there or not.
var ErrNoBot = errorx.New(errorx.KindNotFound, "no such bot, chat or message is served to the devices")

// Bot is a bot of this PC, as the devices are told of it.
type Bot struct {
	ID, Name, Look string
	// State is offline, online or working.
	State string
}

// Message is a message of the owner's chat with a bot.
type Message struct {
	ID        string
	FromOwner bool
	At        time.Time
	Text      string
	RepliesTo string
	Files     int
	// Place orders the messages of the chat, and Read says that the owner
	// read it.
	Place int64
	Read  bool
	// State is waiting or begun for the owner's own, empty for a bot's.
	State string
}

// Conversation is the owner's chat with a bot.
type Conversation struct {
	Bot      string
	Name     string
	Archived bool
	Unread   int
	Last     Message
}

// MessageChange is the latest change of a message, by the hub's number.
type MessageChange struct {
	Number  int64
	Message string
	Place   int64
	Gone    bool
}

// Words are the owner's, to be put into their chat with a bot.
type Words struct {
	// Message is the ID that the hub's message takes. Written twice, they
	// are there once.
	Message, Bot, Text, RepliesTo string
}

// Hub is the owner's chats with the bots of this PC. Only a served
// calls it, but for Shown.
type Hub interface {
	// Shown are the bots that the owner's other devices may know of now:
	// no other place decides it. Where that cannot be told, every bot is
	// unavailable alike.
	Shown(ctx context.Context) ([]Bot, error)
	Conversations(ctx context.Context) ([]Conversation, error)
	// Changes are changes of a chat's messages after a number, lowest
	// first. They reach through a number, after which there are more.
	Changes(ctx context.Context, bot string, after int64, limit int) (changes []MessageChange, through int64, more bool, err error)
	// Messages are those of ids that the chat has.
	Messages(ctx context.Context, bot string, ids []string) ([]Message, error)
	// Write puts the owner's own words into the chat. They wake the bot.
	Write(ctx context.Context, words Words) error
	// MarkRead marks read what the bot said up to a place.
	MarkRead(ctx context.Context, bot string, place int64) error
}

// served is what the owner's other devices may know of at one moment.
// Every answer to a device and every word of one goes through it, so a
// bot that is not shown is one that never was.
type served struct {
	hub   Hub
	bots  []Bot
	names Names
}

// Names are the random IDs the devices know the bots and their chats by.
type Names struct {
	Bot, Chat map[string]string
}

// serve asks the hub which bots may be told of, and withdraws every
// other from the devices that were told of it. change is held.
func (s *service) serve(ctx context.Context, d device) (served, error) {
	bots, err := s.hub.Shown(ctx)
	if err != nil {
		return served{}, err
	}
	ids := make([]string, len(bots))
	for i, one := range bots {
		ids[i] = one.ID
	}
	names, withdrawn, err := s.repository.Name(ctx, ids)
	if err != nil {
		return served{}, err
	}
	if withdrawn {
		if err := s.eraseAll(ctx, d); err != nil {
			return served{}, err
		}
	}
	return served{hub: s.hub, bots: bots, names: names}, nil
}

// bot is the bot that a device names by its ID or its chat's.
func (v served) bot(bot, chat string) (string, error) {
	for _, one := range v.bots {
		if bot != "" && v.names.Bot[one.ID] == bot || chat != "" && v.names.Chat[one.ID] == chat {
			return one.ID, nil
		}
	}
	return "", ErrNoBot
}

func (v served) has(bot string) error {
	if _, ok := v.names.Bot[bot]; !ok {
		return ErrNoBot
	}
	return nil
}

func (v served) conversations(ctx context.Context) ([]Conversation, error) {
	all, err := v.hub.Conversations(ctx)
	if err != nil {
		return nil, err
	}
	var shown []Conversation
	for _, one := range all {
		if v.has(one.Bot) == nil {
			shown = append(shown, one)
		}
	}
	return shown, nil
}

func (v served) changes(ctx context.Context, bot string, after int64, limit int) ([]MessageChange, int64, bool, error) {
	if err := v.has(bot); err != nil {
		return nil, 0, false, err
	}
	return v.hub.Changes(ctx, bot, after, limit)
}

func (v served) messages(ctx context.Context, bot string, ids []string) (map[string]Message, error) {
	if err := v.has(bot); err != nil {
		return nil, err
	}
	all, err := v.hub.Messages(ctx, bot, ids)
	if err != nil {
		return nil, err
	}
	found := make(map[string]Message, len(all))
	for _, one := range all {
		found[one.ID] = one
	}
	return found, nil
}

func (v served) write(ctx context.Context, words Words) error {
	if err := v.has(words.Bot); err != nil {
		return err
	}
	return v.hub.Write(ctx, words)
}

func (v served) markRead(ctx context.Context, bot string, place int64) error {
	if err := v.has(bot); err != nil {
		return err
	}
	return v.hub.MarkRead(ctx, bot, place)
}

// reasonOf is what a request that failed is refused with. Only what a
// device may know is told apart.
func reasonOf(err error) format.Reason {
	switch {
	case errors.Is(err, ErrNoBot):
		return format.ReasonUnknown
	case errors.Is(err, errLimit):
		return format.ReasonLimit
	}
	return format.ReasonUnavailable
}
