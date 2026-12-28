package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

// RemoteFarChanged is emitted when what another PC of the owner's said
// changes, or what was said to it does.
const RemoteFarChanged = "remote-far-changed"

// farOwner is what an item says it is from where the owner wrote it.
const farOwner = "owner"

// RemoteFarPC is another PC of the owner's that runs bots.
type RemoteFarPC struct {
	ID   string
	Name string
	On   bool
	// Answered says that it has said what it has, at least once.
	Answered bool
	Bots     []RemoteFarBot
}

// RemoteFarBot is a bot of another PC, with the chat the owner has with
// it.
type RemoteFarBot struct {
	ID   string
	Name string
	Look string
	// Working says that a work of it is under way, and Doing its name.
	Working bool
	Doing   string
	// Chat is "" until the first message.
	Chat     string
	LastAt   int64
	Unread   int
	Archived bool
}

// RemoteFarChat is a chat of another PC as far as it is held.
type RemoteFarChat struct {
	Items []RemoteFarItem
	// Older says that there are messages before these.
	Older   bool
	Working bool
	Doing   string
	// Wrote is what was said from here that Items do not show.
	Wrote []RemoteFarWrote
}

// RemoteFarItem is one message of it.
type RemoteFarItem struct {
	ID    string
	Place int
	// Mine is one the owner wrote.
	Mine bool
	At   int64
	Text string
	// Cut says that Text is not the whole of it yet.
	Cut   bool
	Files int
	// Kept says that the item stands for what is read on that PC alone.
	Kept   bool
	Quoted string
	Card   *RemoteFarCard
}

// RemoteFarCard is what a bot asks under a message.
type RemoteFarCard struct {
	ID      string
	Title   string
	Text    string
	Facts   []RemoteFarFact
	Buttons []RemoteFarButton
	Digest  string
	// Open says that it still waits, and Here that this device may answer
	// it.
	Open bool
	Here bool
	Pick string
}

// RemoteFarFact is one thing that PC says of what is asked.
type RemoteFarFact struct {
	Name  string
	Value string
}

// RemoteFarButton is one answer a card offers.
type RemoteFarButton struct {
	Const string
	Title string
	Note  string
}

// RemoteFarWrote is what was said from here: words, or a press on a card.
type RemoteFarWrote struct {
	ID     string
	Card   string
	Pick   string
	Text   string
	State  string
	Reason string
	At     int64
}

// Fars are the other PCs that run bots, none where remote use is off or
// this PC does not view them. Asking keeps them saying what they have.
func (s *RemoteScreenService) Fars(ctx context.Context) ([]RemoteFarPC, error) {
	err := s.remote.ShowFars(ctx)
	var fars []remote.Far
	if err == nil {
		fars, err = s.remote.Fars(ctx)
	}
	switch {
	case errors.Is(err, remote.ErrOff), errors.Is(err, remote.ErrOtherAccount), errors.Is(err, remote.ErrSignedOut),
		errors.Is(err, remote.ErrStopped):
		return []RemoteFarPC{}, nil
	case err != nil:
		return nil, worded(err)
	}
	out := make([]RemoteFarPC, len(fars))
	for i, one := range fars {
		out[i] = farPCOf(one)
	}
	return out, nil
}

func farPCOf(one remote.Far) RemoteFarPC {
	pc := RemoteFarPC{ID: hex.EncodeToString(one.ID[:]), Name: one.Name, On: one.On, Answered: !one.At.IsZero(), Bots: []RemoteFarBot{}}
	for _, bot := range one.Bots {
		out := RemoteFarBot{ID: bot.ID, Name: bot.Name, Look: bot.Look}
		out.Working, out.Doing = working(one.Works, func(w format.Work) bool { return w.Bot == bot.ID })
		for _, chat := range one.Chats {
			// The chat the owner has with a bot is the one of it alone.
			if len(chat.Bots) != 1 || chat.Bots[0] != bot.ID {
				continue
			}
			out.Chat, out.Unread, out.Archived = chat.ID, int(chat.Unread), chat.Archived
			if chat.Last != nil {
				out.LastAt = chat.Last.At
			}
			break
		}
		pc.Bots = append(pc.Bots, out)
	}
	return pc
}

// working says whether one of works that of chooses is under way, and its
// name.
func working(works []format.Work, of func(format.Work) bool) (bool, string) {
	for _, work := range works {
		if work.State == remote.WorkRunning && of(work) {
			return true, work.Name
		}
	}
	return false, ""
}

// OpenFar is a chat of a PC, asked for anew; the page calls it while the
// chat shows, which keeps that PC saying what changes.
func (s *RemoteScreenService) OpenFar(ctx context.Context, pc, chat string) (RemoteFarChat, error) {
	host, err := deviceID(pc)
	if err != nil {
		return RemoteFarChat{}, err
	}
	return farChatOf(s.remote.OpenFar(ctx, host, chat))
}

// HeldFar is that chat as it is held, asking nothing.
func (s *RemoteScreenService) HeldFar(ctx context.Context, pc, chat string) (RemoteFarChat, error) {
	host, err := deviceID(pc)
	if err != nil {
		return RemoteFarChat{}, err
	}
	return farChatOf(s.remote.Held(ctx, host, chat))
}

func farChatOf(chat remote.FarChat, err error) (RemoteFarChat, error) {
	if err != nil {
		return RemoteFarChat{}, worded(err)
	}
	out := RemoteFarChat{Items: []RemoteFarItem{}, Older: chat.Older, Wrote: []RemoteFarWrote{}}
	out.Working, out.Doing = working(chat.Works, func(format.Work) bool { return true })
	for _, one := range chat.Items {
		item := RemoteFarItem{
			ID: one.ID, Place: int(one.Place), Mine: one.From == farOwner, At: one.At, Files: int(one.Files),
			Kept: one.Line == format.StaysOnHost,
		}
		if item.Kept {
			// A line has no ID; its place tells it from the others.
			item.ID = fmt.Sprintf("%s:%d", one.Line, one.Place)
		}
		if one.Text != nil {
			item.Text, item.Cut = *one.Text, int64(len(*one.Text)) < one.TextBytes
		}
		if one.Quoted != nil {
			item.Quoted = one.Quoted.Text
		}
		if one.Card != nil {
			item.Card = farCardOf(*one.Card)
		}
		out.Items = append(out.Items, item)
	}
	for _, one := range chat.Wrote {
		out.Wrote = append(out.Wrote, RemoteFarWrote{
			ID: hex.EncodeToString(one.ID[:]), Card: one.Card, Pick: one.Pick, Text: one.Text,
			State: string(one.State), Reason: string(one.Reason), At: one.At,
		})
	}
	return out, nil
}

func farCardOf(one format.WaitingEntry) *RemoteFarCard {
	card := &RemoteFarCard{
		ID: one.ID, Title: one.Title, Text: one.Text, Digest: one.Digest, Open: one.State == remote.EntryOpen, Here: one.Here,
		Facts: []RemoteFarFact{}, Buttons: []RemoteFarButton{},
	}
	for _, fact := range one.Facts {
		card.Facts = append(card.Facts, RemoteFarFact{Name: fact.Name, Value: fact.Value})
	}
	for _, button := range one.Buttons {
		card.Buttons = append(card.Buttons, RemoteFarButton(button))
	}
	if one.Answer != nil {
		card.Pick = one.Answer.Pick
	}
	return card
}

// OlderFar asks for the messages before those held.
func (s *RemoteScreenService) OlderFar(ctx context.Context, pc, chat string) error {
	host, err := deviceID(pc)
	if err != nil {
		return err
	}
	return worded(s.remote.OlderFar(ctx, host, chat))
}

// RestFar asks for the rest of a message's words.
func (s *RemoteScreenService) RestFar(ctx context.Context, pc, chat, message string) error {
	host, err := deviceID(pc)
	if err != nil {
		return err
	}
	return worded(s.remote.RestFar(ctx, host, chat, message))
}

// ReadFar tells that PC that the chat was read up to place.
func (s *RemoteScreenService) ReadFar(ctx context.Context, pc, chat string, place int) error {
	host, err := deviceID(pc)
	if err != nil {
		return err
	}
	return worded(s.remote.ReadFar(ctx, host, chat, int64(place)))
}

// WriteFar says text to a bot of a PC; it waits here until that PC takes
// it. A chat not begun is named by its bot, with chat "".
func (s *RemoteScreenService) WriteFar(ctx context.Context, pc, chat, bot, text string) error {
	host, err := deviceID(pc)
	if err != nil {
		return err
	}
	_, err = s.remote.WriteFar(ctx, host, chat, bot, text)
	return worded(err)
}

// AnswerFar presses a button of a card of a PC.
func (s *RemoteScreenService) AnswerFar(ctx context.Context, pc, card, digest, pick string) error {
	host, err := deviceID(pc)
	if err != nil {
		return err
	}
	return worded(s.remote.AnswerFar(ctx, host, card, digest, pick))
}

// TakeBackFar takes back what was said and no PC began on.
func (s *RemoteScreenService) TakeBackFar(ctx context.Context, pc, word string) error {
	host, err := deviceID(pc)
	if err != nil {
		return err
	}
	of, err := approvalOf(word)
	if err != nil {
		return err
	}
	return worded(s.remote.TakeBackFar(ctx, host, of))
}
