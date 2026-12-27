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

// The refusals of an answer from a device.
var (
	// ErrCardChanged is a card that is not as it was shown, or was
	// answered or taken back.
	ErrCardChanged = errorx.New(errorx.KindAborted, "the card changed or was answered")
	// ErrAnswerHere is a card that this PC's own screen alone answers.
	ErrAnswerHere = errorx.New(errorx.KindPermissionDenied, "the card is answered on this PC alone")
	// ErrMayHaveGone is a send of which nobody can say whether it went.
	ErrMayHaveGone = errorx.New(errorx.KindUnknown, "the send may have gone or not")
)

// Bot is a bot of this PC, as the devices are told of it.
type Bot struct {
	ID, Name, Look string
	// State is offline or online, and Work the message that has it at work
	// in the owner's chat, empty for none.
	State, Work string
	// Space is the space the bot is shown under, nil where that is not
	// known.
	Space *format.Space
	// Run names the run of the daemon and all else that has the bot shown.
	// Where it is the same at two times nothing hid the bot between them.
	// Empty is not known. It has had this one since Since, zero for not
	// known.
	Run   string
	Since time.Time
}

// Shown is which bots may be told of now.
type Shown struct {
	Bots []Bot
	// All are the IDs of every bot of the PC, those among them that no
	// device may know of.
	All []string
	// Run is that of a bot that never was in an organization.
	Run string
	// Place is that of the hub's last message, read before the rest: what
	// was said up to it was said before the daemon was asked.
	Place int64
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
	// Unread are the messages the owner has not read.
	Unread []string
}

// MessageChange is the latest change of a message, by the hub's number.
type MessageChange struct {
	Number  int64
	Message string
	Place   int64
	// At is when it was said.
	At   time.Time
	Gone bool
	// Line says that it is no message but the line in the place of some.
	Line bool
}

// Waiting is one thing that waits for the owner on this PC. It names no
// person: what waits here was written by a bot.
type Waiting struct {
	// Key tells it from everything else that waits, and Bot is whose it
	// is.
	Key, Kind, Bot string
	// Also are the others it is to, so that it is told of only where each
	// of them may be.
	Also []string
	// InChat says that it was asked in the owner's chat with Bot, and
	// Turn is the message there whose turn asked it, empty for none. It is
	// told of only where that message is.
	InChat      bool
	Turn        string
	Title, Text string
	Buttons     []format.Button
	Facts       []format.Fact
	At          time.Time
	// Made says which bots' words Title and Text are and when each made
	// them, nil where they are Bot's of At. It is told of only where each of
	// them was shown then.
	Made []Made
	// Digest is of all that an answer would do and that is shown of it,
	// empty for what no device answers.
	Digest string
	// State is EntryOpen where it is empty. Answer is what an
	// answered one was given, and Press names the press on another device
	// that gave it.
	State  string
	Answer *format.EntryAnswer
	Press  string
}

// Made is when a bot made something.
type Made struct {
	Bot string
	At  time.Time
}

// Press is the owner's answer to a card on another device.
type Press struct {
	// Card is the Waiting's Key, and Digest that which was shown.
	Card, Bot, Digest   string
	Action, Pick, Words string
	// Device is what the device is called, and ID the one press on it.
	Device, ID string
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
	Shown(ctx context.Context) (Shown, error)
	// Waiting is all that waits for the owner, the oldest first.
	Waiting(ctx context.Context) ([]Waiting, error)
	// Cards are those of the owner's chat with a bot, the ones that wait
	// no more among them.
	Cards(ctx context.Context, bot string) ([]Waiting, error)
	// Answer answers a card with what is kept of it here. The bot goes on
	// as from this PC's own screen, by a turn that began away from it. It
	// is ErrCardChanged where the card is not as the press names it.
	Answer(ctx context.Context, press Press) error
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
	// Chains are those of messages that began a chain of which the hub
	// still has a message.
	Chains(ctx context.Context, messages []string) ([]string, error)
}

// served is what the owner's other devices may know of at one moment.
// Every answer to a device and every word of one goes through it, so a
// bot that is not shown is one that never was.
type served struct {
	hub   Hub
	bots  []Bot
	names Names
	at    int64
	// hidden are the bots of the PC that no device may know of.
	hidden map[string]bool
}

// Names are the random IDs the devices know the bots and their chats by,
// and the spans of each bot, the first first.
type Names struct {
	Bot, Chat map[string]string
	Spans     map[string][]Span
}

// serve asks the hub which bots may be told of, and withdraws every
// other from the devices that were told of it. change is held.
func (s *service) serve(ctx context.Context, d device) (served, error) {
	now := s.now().UnixMilli()
	shown, err := s.hub.Shown(ctx)
	if err != nil {
		return served{}, err
	}
	names, withdrawn, err := s.repository.Name(ctx, shown, now)
	if err != nil {
		return served{}, err
	}
	if withdrawn {
		if err := s.eraseAll(ctx, d); err != nil {
			return served{}, err
		}
	}
	hidden := map[string]bool{}
	for _, bot := range shown.All {
		hidden[bot] = true
	}
	for _, bot := range shown.Bots {
		delete(hidden, bot.ID)
	}
	return served{hub: s.hub, bots: shown.Bots, names: names, at: now, hidden: hidden}, nil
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

// changes are the hub's, with one line for all that stays on this PC of
// the same time. They end before what is newer than the look at the bots.
func (v served) changes(ctx context.Context, bot string, after int64, limit int) ([]MessageChange, int64, bool, error) {
	if err := v.has(bot); err != nil {
		return nil, 0, false, err
	}
	all, through, more, err := v.hub.Changes(ctx, bot, after, limit)
	if err != nil {
		return nil, 0, false, err
	}
	var told []MessageChange
	lines := map[string]bool{}
	for _, one := range all {
		if one.Gone {
			told = append(told, one)
			after = one.Number
			continue
		}
		is, line := stands(v.names.Spans[bot], one.Place, one.At, v.at)
		switch {
		case is == standsLater:
			return told, after, false, nil
		case is == standsShown:
			told = append(told, one)
		case !lines[line]:
			lines[line] = true
			told = append(told, MessageChange{Number: one.Number, Message: line, Place: one.Place, Line: true})
		}
		after = one.Number
	}
	return told, through, more, nil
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

func (v served) answer(ctx context.Context, press Press) error {
	if err := v.has(press.Bot); err != nil {
		return err
	}
	return v.hub.Answer(ctx, press)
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
	case errors.Is(err, ErrCardChanged):
		return format.ReasonChanged
	case errors.Is(err, ErrAnswerHere):
		return format.ReasonAnswerOnHost
	case errors.Is(err, errLimit):
		return format.ReasonLimit
	}
	return format.ReasonUnavailable
}
