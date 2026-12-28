package remote

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	format "github.com/garamsh/garam/lib/remote"
)

// openChat is a chat that is held up to the change held, and the word
// that asked for more of it.
func openChat(held int64) (*far, *farChat) {
	of := newFar()
	chat := &farChat{items: map[string]format.Item{}, held: &held}
	of.read["c"] = chat
	return of, chat
}

func pageAt(sealed int64, answers *format.RandomID) *heard {
	return &heard{head: format.Head{At: sealed}, word: format.Word{Answers: answers}}
}

func TestTookPage_NothingCountsAsHeldPastALostPage(t *testing.T) {
	s := &service{}
	of, chat := openChat(5)
	chat.stale = true

	s.tookPage(context.Background(), pageAt(1, nil), of, format.ChatPageData{Chat: "c", Change: 9})

	assert.Equal(t, int64(5), *chat.held)
}

// deaf is a repository that says nothing but what a test sets.
type deaf struct {
	Repository
	use error
}

func (d *deaf) Use(context.Context) (Use, error) { return Use{}, d.use }

func (d *deaf) Stamp(context.Context, string, format.Hash, format.Class, int64) (int64, int64, bool, error) {
	return 0, 0, false, errors.New("not sent in this test")
}

func TestTookPage_WhatChangedGoesOnFromTheHostsChange(t *testing.T) {
	s := &service{repository: &deaf{}, now: time.Now, log: slog.New(slog.DiscardHandler)}
	of, chat := openChat(5)
	asked := format.NewRandomID()
	chat.behind, chat.asked = true, asked

	// A page of nothing but what is gone.
	s.tookPage(context.Background(), pageAt(1, &asked), of, format.ChatPageData{Chat: "c", Change: 9, Gone: []string{"m"}, More: true})

	assert.Equal(t, int64(9), *chat.held)
}

func view(number int64, bots ...string) format.ViewData {
	data := format.ViewData{Number: number, At: number, Page: 1, Pages: 1, Whole: true}
	for _, id := range bots {
		data.Bots = append(data.Bots, format.Bot{ID: id, Name: id})
		data.Chats = append(data.Chats, format.Chat{ID: "chat of " + id, Bots: []string{id}})
	}
	return data
}

func TestErase_DeletesOnlyWhatWasSealedBeforeIt(t *testing.T) {
	bot := format.EraseData{Items: []format.ItemRef{{Kind: "bot", ID: "mira"}}}
	of := newFar()
	of.on = true
	require.True(t, of.take(view(1, "mira"), 10))

	of.erase(bot, 5)
	assert.Len(t, of.bots, 1, "one that came late deletes nothing sealed after it")

	of.erase(bot, 20)
	assert.Empty(t, of.bots)
	assert.Empty(t, of.chats)

	of.take(view(2, "mira", "noah"), 15)
	assert.NotContains(t, of.bots, "mira", "what was sealed before it is passed over")
	assert.NotContains(t, of.chats, "chat of mira")
	assert.Contains(t, of.bots, "noah")

	of.take(view(3, "mira"), 30)
	assert.Contains(t, of.bots, "mira", "what is served again is taken")

	of.erase(format.EraseData{All: true}, 40)
	assert.Empty(t, of.bots)
	assert.True(t, of.on)
	assert.False(t, of.take(view(4, "mira"), 35))
	assert.True(t, of.take(view(5, "mira"), 45))

	of.erase(format.EraseData{}, 40+erasedFor.Milliseconds()+1)
	assert.Empty(t, of.erased, "what was named is forgotten after eight days")
}

func TestErase_DeletesAMessageOfAChatThatIsRead(t *testing.T) {
	s := &service{}
	of, chat := openChat(0)
	s.tookPage(context.Background(), pageAt(10, nil), of, format.ChatPageData{
		Chat: "c", Change: 2, Items: []format.Item{{ID: "m1", Place: 1, Change: 1}, {ID: "m2", Place: 2, Change: 2}},
	})

	of.erase(format.EraseData{Items: []format.ItemRef{{Kind: "message", ID: "m1"}}}, 20)
	require.Len(t, chat.items, 1)

	s.tookPage(context.Background(), pageAt(15, nil), of, format.ChatPageData{
		Chat: "c", Change: 3, Items: []format.Item{{ID: "m1", Place: 1, Change: 3}},
	})
	assert.Len(t, chat.items, 1)
}

func TestTake_HoldsNoMoreThanTheLimits(t *testing.T) {
	of := newFar()
	endless := format.ViewData{Number: 1, Page: 1, Pages: 2, Whole: true}
	for i := range 500 {
		id := fmt.Sprint(i)
		endless.Entries = append(endless.Entries, format.WaitingEntry{ID: id, At: int64(i)})
		endless.Works = append(endless.Works, format.Work{ID: id, StartedAt: int64(i)})
		endless.Bots = append(endless.Bots, format.Bot{ID: id})
	}
	assert.False(t, of.take(endless, 1))
	assert.Len(t, of.entries, 2*mostListed)
	assert.Len(t, of.works, 2*mostListed)
	assert.Len(t, of.bots, 2*mostBots)

	endless.Page = 2
	assert.True(t, of.take(endless, 1))
	assert.Len(t, of.entries, mostListed)
	assert.Len(t, of.bots, mostBots)

	endless.Number, endless.Page, endless.Pages = 2, 1, mostPages+1
	assert.False(t, of.take(endless, 2))
	assert.Nil(t, of.putting.pages)
}

func TestTookPage_HoldsTheLatestItemsUpToTheLimit(t *testing.T) {
	s := &service{}
	of, chat := openChat(0)
	for first := 0; first < mostHeldItems+pageItems; first += pageItems {
		page := format.ChatPageData{Chat: "c", Change: int64(first)}
		for i := first; i < first+pageItems; i++ {
			page.Items = append(page.Items, format.Item{ID: fmt.Sprint(i), Place: int64(i), Change: int64(i)})
		}
		s.tookPage(context.Background(), pageAt(1, nil), of, page)
	}

	assert.Len(t, chat.items, mostHeldItems)
	require.NotNil(t, chat.floor)
	assert.Equal(t, int64(pageItems), *chat.floor)
}

func TestTakePart_ReadsNoFurtherThanTheTextGoes(t *testing.T) {
	text := "ab"
	chat := &farChat{items: map[string]format.Item{"m": {ID: "m", Text: &text, TextBytes: 3}}}

	assert.False(t, (&service{}).takePart(context.Background(), device{}, format.Hash{}, chat, format.MessagePartData{Message: "m", From: 2, Text: "cd"}))
	assert.Equal(t, "ab", *chat.items["m"].Text)
}

func TestViewing_KeepsWhatIsHeldWhereItCouldOnlyNotBeRead(t *testing.T) {
	repository := &deaf{use: errors.New("the disk is busy")}
	s := &service{repository: repository, fars: map[format.Hash]*far{{1}: newFar()}}

	_, err := s.Fars(context.Background())
	require.Error(t, err)
	assert.Len(t, s.fars, 1)

	repository.use = nil
	_, err = s.Fars(context.Background())
	require.ErrorIs(t, err, ErrOff)
	assert.Empty(t, s.fars)
}
