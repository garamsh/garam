package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

type seatRegistrations []registeredbot.Registration

func (s seatRegistrations) List(context.Context) ([]registeredbot.Registration, error) { return s, nil }

type botMemories map[string]string

func (m botMemories) Memory(_ context.Context, bot, file string) (v1alpha1.MemoryFile, error) {
	return v1alpha1.MemoryFile{File: file, Content: m[bot+"/"+file]}, nil
}

type sentChats struct{ to, body []string }

func (c *sentChats) SendMessage(_ context.Context, bot, body, _ string) (message.Message, error) {
	c.to, c.body = append(c.to, bot), append(c.body, body)
	return message.Message{}, nil
}

func TestCopyToSeat_SendsTheSeatsBotOnlyWhatTheOwnerChoseAsTheyReadIt(t *testing.T) {
	sent := &sentChats{}
	s := NewSeatMemoryService(
		seatRegistrations{{ID: "r1", State: registeredbot.StateActive, Bot: "seat", Personal: "mine"}},
		botMemories{"mine/MEMORY.md": "- likes tea\n- lives by the river\n"}, sent)

	_, err := s.CopyToSeat(t.Context(), "r1", []MemoryPiece{{File: "MEMORY.md", Number: 1, Text: "- likes tea"}})

	require.NoError(t, err)
	assert.Equal(t, []string{"seat"}, sent.to)
	assert.Contains(t, sent.body[0], "> - likes tea")
	assert.NotContains(t, sent.body[0], "river")
}

func TestCopyToSeat_SendsNothingItCannotFindAsShown(t *testing.T) {
	shown := []MemoryPiece{{File: "MEMORY.md", Number: 1, Text: "- likes tea"}}
	for name, c := range map[string]struct {
		r      registeredbot.Registration
		pieces []MemoryPiece
	}{
		"the line changed": {
			registeredbot.Registration{ID: "r1", State: registeredbot.StateActive, Bot: "seat", Personal: "mine"},
			[]MemoryPiece{{File: "MEMORY.md", Number: 1, Text: "- likes coffee"}},
		},
		"the bot is shown with none": {
			registeredbot.Registration{ID: "r1", State: registeredbot.StateActive, Bot: "seat"}, shown,
		},
		"the bot is stopped": {
			registeredbot.Registration{ID: "r1", State: registeredbot.StateActive, Bot: "seat", Personal: "mine",
				Paused: registeredbot.PausedDeveloperMode}, shown,
		},
		"the bot was taken out": {
			registeredbot.Registration{ID: "r1", State: registeredbot.StateEnded, Bot: "seat", Personal: "mine"}, shown,
		},
	} {
		t.Run(name, func(t *testing.T) {
			sent := &sentChats{}
			s := NewSeatMemoryService(seatRegistrations{c.r}, botMemories{"mine/MEMORY.md": "- likes tea"}, sent)
			_, err := s.CopyToSeat(t.Context(), "r1", c.pieces)
			require.Error(t, err)
			assert.Empty(t, sent.to)
		})
	}
}
