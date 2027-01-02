package remote

import (
	"context"
	"errors"
	"slices"
	"strings"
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
	// State is offline or online.
	State string
	// Works are the messages that have it at work in the owner's chats,
	// none while it does none of those.
	Works []ChatMessage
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

// ChatRef is one of the owner's chats with a bot, by the hub's IDs.
type ChatRef struct {
	ID, Bot string
}

// ChatMessage is a message of one of the owner's chats.
type ChatMessage struct {
	Chat, Message string
}

// Shown is which bots may be told of now.
type Shown struct {
	Bots []Bot
	// Chats are the chats of the bots of Bots, also those nothing was said
	// in, a bot's first one before its others.
	Chats []ChatRef
	// All are the IDs of every bot of the PC, those among them that no
	// device may know of.
	All []string
	// Names are what the bots of All are called, by their IDs.
	Names map[string]string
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

// Conversation is one of the owner's chats with a bot, one that
// something was said in.
type Conversation struct {
	Chat, Bot string
	// Name is the chat's own, empty for one that is called by its bot.
	Name string
	// NamedAt is when Name was given, zero for none.
	NamedAt  time.Time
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
	// Chat is the owner's chat with Bot that it was asked in, empty for
	// none, and Turn the message there whose turn asked it, empty for
	// none. It is told of only where that message is.
	Chat string
	Turn string
	// Under is the message of that chat which this PC shows it under,
	// empty while it shows it nowhere there.
	Under       string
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

// The states of a work that is in hand. One that ended has another.
const (
	WorkWaiting  = "waiting"
	WorkRunning  = "running"
	WorkStopping = "stopping"
)

// Work is one work of a bot, done for a message of a chat.
type Work struct {
	// Message is the ID of that message, and Chat the owner's chat it is
	// of: the bot's first where the message is in none.
	Message, Chat, Bot, Name string
	Done, Total              *int
	State                    string
	StartedAt, EndedAt       time.Time
	Steps                    int
}

// InHand says whether the work has not ended.
func (w Work) InHand() bool {
	return w.State == WorkWaiting || w.State == WorkRunning || w.State == WorkStopping
}

// WorkStep is one step of a work, as this PC's own screen shows it.
type WorkStep struct {
	ID, Parent, Name, Tool, Kind, Title, Command, State, Output string
	// OutputBytes is the size of the whole output where Output is not all
	// of it, zero where it is.
	OutputBytes        int
	ExitCode           *int
	StartedAt, EndedAt time.Time
}

// The refusals of a stop.
var (
	// ErrWorkEnded is a stop of a work that has ended.
	ErrWorkEnded = errorx.New(errorx.KindFailedPrecondition, "the work has ended")
	// ErrStopHere is a work that this PC's own screen alone can see to.
	ErrStopHere = errorx.New(errorx.KindPermissionDenied, "the work is not stopped from a device")
)

// Words are the owner's, to be put into one of their chats with a bot.
type Words struct {
	// Message is the ID that the hub's message takes. Written twice, they
	// are there once.
	Message, Chat, Bot, Text, RepliesTo string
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
	// Cards are those of one of the owner's chats, the ones that wait no
	// more among them.
	Cards(ctx context.Context, chat string) ([]Waiting, error)
	// Answer answers a card with what is kept of it here. The bot goes on
	// as from this PC's own screen, by a turn that began away from it. It
	// is ErrCardChanged where the card is not as the press names it.
	Answer(ctx context.Context, press Press) error
	Conversations(ctx context.Context) ([]Conversation, error)
	// Changes are changes of a chat's messages after a number, lowest
	// first. They reach through a number, after which there are more.
	Changes(ctx context.Context, chat string, after int64, limit int) (changes []MessageChange, through int64, more bool, err error)
	// Messages are those of ids that the chat has.
	Messages(ctx context.Context, chat string, ids []string) ([]Message, error)
	// Write puts the owner's own words into the chat they name, and into
	// no other. They wake the bot.
	Write(ctx context.Context, words Words) error
	// MarkRead marks read what the bot said up to a place.
	MarkRead(ctx context.Context, chat string, place int64) error
	// Chains are those of messages that began a chain of which the hub
	// still has a message.
	Chains(ctx context.Context, messages []string) ([]string, error)
	// Works are those in hand, and those that ended a short while ago.
	Works(ctx context.Context) ([]Work, error)
	// WorksOf are the works done for those of messages that have one.
	WorksOf(ctx context.Context, messages []string) ([]Work, error)
	Steps(ctx context.Context, message string) ([]WorkStep, error)
	// Stop asks a bot to stop a work. It is ErrWorkEnded where the work
	// has ended.
	Stop(ctx context.Context, message string) error
	// LastChange is a number that rises with each change of a chat, a work
	// or a card.
	LastChange(ctx context.Context) (int64, error)
}

// served is what the owner's other devices may know of at one moment.
// Every answer to a device and every word of one goes through it, so a
// bot that is not shown is one that never was.
type served struct {
	hub   Hub
	bots  []Bot
	chats []ChatRef
	names Names
	at    int64
	// hidden are the bots of the PC that no device may know of, and unsaid
	// their IDs and names, in lower case.
	hidden map[string]bool
	unsaid []string
}

// Names are the random IDs the devices know the bots and the chats by,
// each by the hub's ID, and the spans of each bot, the first first.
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
	var unsaid []string
	for bot := range hidden {
		for _, word := range []string{bot, shown.Names[bot]} {
			if word != "" {
				unsaid = append(unsaid, strings.ToLower(word))
			}
		}
	}
	return served{hub: s.hub, bots: shown.Bots, chats: shown.Chats, names: names, at: now, hidden: hidden, unsaid: unsaid}, nil
}

// addressed is the chat that a device names by its ID, by its bot's,
// which means the bot's first, or by both, which then have to belong
// together.
func (v served) addressed(bot, chat string) (ChatRef, error) {
	for _, one := range v.chats {
		if (bot != "" || chat != "") && v.has(one.Bot) == nil &&
			(bot == "" || v.names.Bot[one.Bot] == bot) && (chat == "" || v.names.Chat[one.ID] == chat) {
			return one, nil
		}
	}
	return ChatRef{}, ErrNoBot
}

// chat is a chat that the devices may know of, by the hub's ID.
func (v served) chat(id string) (ChatRef, error) {
	at := slices.IndexFunc(v.chats, func(c ChatRef) bool { return c.ID == id })
	if at < 0 || v.has(v.chats[at].Bot) != nil {
		return ChatRef{}, ErrNoBot
	}
	return v.chats[at], nil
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
		// One made since the chats were named is told of at the next look.
		if _, named := v.names.Chat[one.Chat]; named && v.has(one.Bot) == nil {
			shown = append(shown, one)
		}
	}
	return shown, nil
}

// changes are the hub's, with one line for all that stays on this PC of
// the same time. They end before what is newer than the look at the bots.
func (v served) changes(ctx context.Context, of ChatRef, after int64, limit int) ([]MessageChange, int64, bool, error) {
	if err := v.has(of.Bot); err != nil {
		return nil, 0, false, err
	}
	all, through, more, err := v.hub.Changes(ctx, of.ID, after, limit)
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
		is, line := stands(v.names.Spans[of.Bot], one.Place, one.At, v.at)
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

func (v served) messages(ctx context.Context, of ChatRef, ids []string) (map[string]Message, error) {
	if err := v.has(of.Bot); err != nil {
		return nil, err
	}
	all, err := v.hub.Messages(ctx, of.ID, ids)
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

func (v served) markRead(ctx context.Context, of ChatRef, place int64) error {
	if err := v.has(of.Bot); err != nil {
		return err
	}
	return v.hub.MarkRead(ctx, of.ID, place)
}

// daemonWait bounds what is asked of the bots' daemon for a device, since
// the lock that a removal waits for is held meanwhile.
const daemonWait = 10 * time.Second

// namesHidden says whether one of texts names a bot that no device may
// know of (ADR-0457 decision 17).
func (v served) namesHidden(texts ...string) bool {
	for _, text := range texts {
		low := strings.ToLower(text)
		if slices.ContainsFunc(v.unsaid, func(word string) bool { return strings.Contains(low, word) }) {
			return true
		}
	}
	return false
}

// seen are those of all that a device may know of: of a bot that is shown,
// and not begun while it was not (ADR-0457 decision 21). A name that names
// a hidden bot is left out, and so is the number of steps where there is a
// hidden bot, since it would count those that are left out.
func (v served) seen(all []Work) []Work {
	all = slices.DeleteFunc(all, func(w Work) bool {
		return v.has(w.Bot) != nil || !w.StartedAt.IsZero() && !madeShown(v.names.Spans[w.Bot], w.StartedAt, v.at)
	})
	for i := range all {
		if v.namesHidden(all[i].Name) {
			all[i].Name = ""
		}
		if len(v.hidden) > 0 {
			all[i].Steps = 0
		}
	}
	return all
}

// works are those in hand or just ended that a device may know of.
func (v served) works(ctx context.Context) ([]Work, error) {
	all, err := v.hub.Works(ctx)
	return v.seen(all), err
}

// worksOf are those of messages that a device may know of.
func (v served) worksOf(ctx context.Context, messages []string) ([]Work, error) {
	all, err := v.hub.WorksOf(ctx, messages)
	return v.seen(all), err
}

// stepsOf are the steps of a work that a device may know of.
func (v served) stepsOf(ctx context.Context, bot, message string) ([]WorkStep, error) {
	if err := v.has(bot); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, daemonWait)
	defer cancel()
	all, err := v.hub.Steps(ctx, message)
	return slices.DeleteFunc(all, func(one WorkStep) bool {
		return !madeShown(v.names.Spans[bot], one.StartedAt, v.at) ||
			v.namesHidden(one.ID, one.Parent, one.Name, one.Tool, one.Kind, one.Title, one.Command, one.State, one.Output)
	}), err
}

func (v served) stopWork(ctx context.Context, bot, message string) error {
	if err := v.has(bot); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, daemonWait)
	defer cancel()
	return v.hub.Stop(ctx, message)
}

// pressed says whether a card of some chat already took press.
func (v served) pressed(ctx context.Context, press string) (bool, error) {
	for _, chat := range v.chats {
		all, err := v.hub.Cards(ctx, chat.ID)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(all, func(one Waiting) bool { return one.Press == press }) {
			return true, nil
		}
	}
	return false, nil
}

// reasonOf is what a request that failed is refused with. Only what a
// device may know is told apart.
func reasonOf(err error) format.Reason {
	switch {
	case errors.Is(err, ErrNoBot):
		return format.ReasonUnknown
	case errors.Is(err, ErrCardChanged):
		return format.ReasonChanged
	case errors.Is(err, ErrWorkEnded):
		return format.ReasonTooLate
	case errors.Is(err, ErrAnswerHere), errors.Is(err, ErrStopHere):
		return format.ReasonAnswerOnHost
	}
	return format.ReasonUnavailable
}
