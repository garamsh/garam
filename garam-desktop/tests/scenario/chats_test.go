package scenario_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// The owner begins a second chat with a bot, has both at work at once,
// stops one, changes the bot, goes on in both and deletes the second.
func TestStory_TwoChatsOfABotWorkAtOnce(t *testing.T) {
	s := beginWith(t, func(p *app.HubParts) { p.NewChats = true })
	s.hostSandbox(t)
	local := place.New(nil)
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	require.NoError(t, local.SetKind(t.Context(), "scout", place.KindHostSandbox))
	s.serve(t)
	chats := app.NewMessageService(s.hub.Messages)

	first, err := chats.SendMessage(t.Context(), "scout", "one", "")
	require.NoError(t, err)
	second, err := chats.BeginChat(t.Context(), "scout", "two", nil)
	require.NoError(t, err)
	require.NotEqual(t, "scout", second.Chat)
	s.deliver(t)
	sides, err := local.SidesOf(t.Context(), "scout")
	require.NoError(t, err)
	require.Len(t, sides, 1)
	side := sides[0].Name
	begun := func(bot string) given {
		t.Helper()
		fresh := s.daemon.fresh(bot)
		require.Len(t, fresh, 1, "%s was given one task", bot)
		s.daemon.take(fresh[0])
		require.NoError(t, s.daemon.StartMessageTask(bot, "work", fresh[0].id))
		return fresh[0]
	}
	// ends is the harness of bot ending its turn id.
	ends := func(bot, id, outcome string) {
		t.Helper()
		require.NoError(t, s.daemon.FinishMessage(bot, id, outcome, outcome))
		require.NoError(t, s.daemon.EndTask(bot, outcome, nil, 0))
		s.deliver(t)
	}
	// Both are in hand: neither chat waits for the other.
	one, two := begun("scout"), begun(side)

	require.NoError(t, chats.StopWork(t.Context(), two.id))
	ends(side, two.id, v1alpha1.OutcomeCancelled)
	assert.NotEqual(t, message.TaskGiven, s.said(t, second.Chat, second.ID).Task, "the second chat's turn stopped")
	assert.Equal(t, message.TaskGiven, s.said(t, "scout", first.ID).Task, "and the first's goes on")
	ends("scout", one.id, v1alpha1.OutcomeDone)
	assert.Equal(t, message.TaskDone, s.said(t, "scout", first.ID).Task)

	require.NoError(t, local.SetModel(t.Context(), "scout", "claude-opus-5"))
	_, err = chats.SendInChat(t.Context(), "scout", "scout", "three", "", nil)
	require.NoError(t, err)
	_, err = chats.SendInChat(t.Context(), "scout", second.Chat, "four", "", nil)
	require.NoError(t, err)
	s.deliver(t)
	three, four := begun("scout"), begun(side)
	now, err := local.Describe(t.Context(), side)
	require.NoError(t, err)
	assert.Equal(t, "claude-opus-5", now.Settings.Definition.Model, "the second chat runs as the bot is now")
	ends(side, four.id, v1alpha1.OutcomeDone)
	ends("scout", three.id, v1alpha1.OutcomeDone)

	s.clock.advance(11 * time.Minute)
	s.deliver(t)
	now, err = local.Describe(t.Context(), side)
	require.NoError(t, err)
	assert.True(t, now.Stopped || now.Stopping, "a chat that rests holds no process")
	_, err = chats.SendInChat(t.Context(), "scout", second.Chat, "five", "", nil)
	require.NoError(t, err)
	s.deliver(t)
	now, err = local.Describe(t.Context(), side)
	require.NoError(t, err)
	assert.False(t, now.Stopped || now.Stopping, "and its next turn starts it again")
	ends(side, begun(side).id, v1alpha1.OutcomeDone)

	_, err = chats.DeleteChat(t.Context(), second.Chat)
	require.NoError(t, err)

	_, err = local.Describe(t.Context(), side)
	assert.ErrorIs(t, err, place.ErrNotFound)
	kept, err := s.hub.Messages.Conversation(t.Context(), participant.OwnerID, "scout")
	require.NoError(t, err)
	assert.NotEmpty(t, kept, "the first chat stays")
}

// hostSandbox has the daemon's place run bots in the host sandbox, where
// alone a further chat runs apart.
func (s *story) hostSandbox(t *testing.T) {
	t.Helper()
	inner := s.daemon.Handler()
	s.daemon.mu.Lock()
	defer s.daemon.mu.Unlock()
	s.daemon.serveWork = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != v1alpha1.Prefix+"/place" {
			return false
		}
		recorder := httptest.NewRecorder()
		inner.ServeHTTP(recorder, r)
		var held v1alpha1.Place
		if err := json.Unmarshal(recorder.Body.Bytes(), &held); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return true
		}
		held.Providers = []v1alpha1.Provider{{Name: "host-sandbox", Ready: true}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(held)
		return true
	}
}

// said is the message id as the conversation of chat shows it.
func (s *story) said(t *testing.T, chat, id string) message.Entry {
	t.Helper()
	entries, err := s.hub.Messages.Conversation(t.Context(), participant.OwnerID, chat)
	require.NoError(t, err)
	for _, e := range entries {
		if e.ID == id {
			return e
		}
	}
	require.Fail(t, "the chat shows no message "+id)
	return message.Entry{}
}
