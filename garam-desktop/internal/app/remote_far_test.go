package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/card"
	format "github.com/garamsh/garam/lib/remote"
)

func TestFarPCOf_GivesEachBotTheChatOfItAlone(t *testing.T) {
	got := farPCOf(remote.Far{
		Name: "Study PC", On: true, At: time.Unix(1, 0),
		Bots: []format.Bot{{ID: "haru", Name: "Haru"}, {ID: "mina", Name: "Mina"}},
		Chats: []format.Chat{
			{ID: "both", Bots: []string{"haru", "mina"}},
			{ID: "a1", Bots: []string{"haru"}, Further: true, Unread: 7},
			{ID: "a2", Bots: []string{"mina"}, Further: true},
			{ID: "c1", Bots: []string{"haru"}, Unread: 2, Last: &format.Preview{At: 9}},
		},
		Works: []format.Work{
			{Bot: "haru", Name: "done", State: "done"},
			{Bot: "mina", Name: "copying", State: remote.WorkRunning},
		},
	})

	require.Len(t, got.Bots, 2)
	assert.True(t, got.Answered)
	assert.Equal(t, RemoteFarBot{ID: "haru", Name: "Haru", Chat: "c1", Unread: 2, LastAt: 9}, got.Bots[0])
	assert.Equal(t, RemoteFarBot{ID: "mina", Name: "Mina", Working: true, Doing: "copying"}, got.Bots[1])
}

func TestFarChatOf_SaysWhatIsNotWholeAndWhatStaysThere(t *testing.T) {
	part := "half"
	got, err := farChatOf(remote.FarChat{Items: []format.Item{
		{ID: "m1", Place: 1, From: farOwner, Text: &part, TextBytes: 9},
		{Place: 2, Line: format.StaysOnHost},
		{ID: "m3", Place: 3, From: "haru", Card: &format.WaitingEntry{
			ID: "k", State: remote.EntryOpen, Here: true, Buttons: []format.Button{{Const: "yes", Title: "Allow"}},
		}},
		{ID: "m4", Place: 4, From: "haru", SendWaits: true, Card: &format.WaitingEntry{
			ID: "l", State: remote.EntryAnswered, Answer: &format.EntryAnswer{Pick: "yes"},
		}},
		{ID: "m5", Place: 5, From: "haru", Card: &format.WaitingEntry{
			ID: "s", Kind: string(card.KindSend), State: remote.EntryOpen, Here: true, Title: "To Noor", Text: "the text", Digest: "d",
			Buttons: []format.Button{{Const: "allow_once"}}, Facts: []format.Fact{{Name: "to", Value: "Noor"}},
		}},
		{ID: "m6", Place: 6, From: "haru", Card: &format.WaitingEntry{
			ID: "t", Kind: string(card.KindSend), State: remote.EntryAnswered, Text: "the text",
		}},
	}}, nil)

	require.NoError(t, err)
	require.Len(t, got.Items, 6)
	assert.Nil(t, got.Items[4].Card, "a send has no card here")
	assert.Nil(t, got.Items[5].Card)
	assert.True(t, got.Items[3].SendWaits)
	assert.NotNil(t, got.Items[3].Card, "beside the card of its message")
	assert.False(t, got.Items[2].SendWaits)
	assert.True(t, got.Items[0].Mine)
	assert.True(t, got.Items[0].Cut)
	assert.True(t, got.Items[1].Kept)
	assert.NotEmpty(t, got.Items[1].ID)
	assert.False(t, got.Items[2].Mine)
	assert.True(t, got.Items[2].Card.Open)
	assert.True(t, got.Items[2].Card.Here)
	assert.Equal(t, []RemoteFarButton{{Const: "yes", Title: "Allow"}}, got.Items[2].Card.Buttons)
	assert.False(t, got.Items[3].Card.Open)
	assert.Equal(t, "yes", got.Items[3].Card.Pick)
}
