package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

func TestOpened_AClickOpensTheChatAndMessageOrElseTheBotItTellsOf(t *testing.T) {
	tests := []struct {
		name    string
		told    app.Notification
		event   string
		carried any
	}{
		{"a reply", app.Notification{ID: "m1", Chat: "mira", Title: "mira replied"}, openChatEvent,
			chatOpened{Participant: "mira", Message: "m1"}},
		{"a bot's chat answering nothing", app.Notification{ID: "c1", Chat: "mira", Title: "mira wrote to you"}, openChatEvent,
			chatOpened{Participant: "mira", Message: "c1"}},
		{"a further chat", app.Notification{ID: "m2", Chat: "mira", Thread: "mira~2"}, openChatEvent,
			chatOpened{Participant: "mira", Message: "m2", Chat: "mira~2"}},
		{"a Bot's fault", app.Notification{Bot: "mira", Title: "mira couldn't start"}, openBotEvent, "mira"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, carried, ok := opened(data(tt.told))

			assert.True(t, ok)
			assert.Equal(t, tt.event, event)
			assert.Equal(t, tt.carried, carried)
		})
	}
	_, _, ok := opened(map[string]interface{}{})
	assert.False(t, ok, "a click carrying nothing opens nothing")
	_, _, ok = opened(map[string]interface{}{chatKey: "mira"})
	assert.False(t, ok, "a chat with no message opens nothing")
}
