package app

import (
	"context"
	"errors"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/stretchr/testify/assert"
)

func TestByChat_KeysEachChatsBotByItsChat(t *testing.T) {
	s := NewPlaceService(nil, nil, nil, nil, WithSideChats(
		func(_ context.Context, side string) (string, bool, error) {
			switch side {
			case "chat-1":
				return "c1", true, nil
			case "chat-2":
				return "", false, nil
			}
			return "", false, errors.New("not read")
		}))
	side := place.ChatBot{Of: "mira", State: place.Bot{Name: "chat-1"}}

	got := s.byChat(t.Context(), map[string]place.ChatBot{"chat-1": side, "chat-2": {}, "chat-3": {}})

	assert.Equal(t, map[string]place.ChatBot{"c1": side}, got)
}
