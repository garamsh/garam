package daemon_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// furtherChat is a hub whose bot ada has a further chat running apart,
// its side Bot at work on that chat's turn.
func furtherChat(t *testing.T, chats func(message.Service) daemon.Chats) (h *hub, side string) {
	t.Helper()
	h = placeHub(t, "ada", "bo")
	local := place.New(nil)
	h.messages = message.NewService(messagesqlite.New(h.db), h.participants, h.permissions, messagedaemon.New(local),
		time.Now, message.WithNewChats(), message.WithChatBots(
			func(ctx context.Context, side, bot string) (bool, error) {
				return true, local.DeclareChat(ctx, side, bot)
			}))
	h.opts = append(h.opts, daemon.WithChats(chats(h.messages)))
	h.run(t, 0)
	m, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "ada", Body: "beside", NewChat: true,
	})
	require.NoError(t, err)
	_, err = h.messages.Deliver(t.Context())
	require.NoError(t, err)
	sides, err := h.messages.ChatSides(t.Context())
	require.NoError(t, err)
	require.Len(t, sides["ada"], 1)
	side = sides["ada"][0]
	require.NoError(t, h.api.StartMessageTask(side, "work", m.ID))
	return h, side
}

func asTheyAre(s message.Service) daemon.Chats { return s }

// [safety] The call of a further chat's side Bot is its bot's, and the
// side Bot lists what its bot does.
func TestServer_AChatsSideBotCallsAsItsBot(t *testing.T) {
	h, side := furtherChat(t, asTheyAre)

	require.NoError(t, h.tools.ReadyChat(t.Context(), side, "ada"))

	assert.False(t, h.call(t, side, "list_documents", map[string]any{}).IsError)
	own, ok := h.list(t, "ada")
	require.True(t, ok)
	beside, ok := h.list(t, side)
	require.True(t, ok)
	assert.Equal(t, own, beside)
}

// A list put on every bot is put on its chats' side Bots too.
func TestServer_PutsABotsListOnItsChats(t *testing.T) {
	h, side := furtherChat(t, asTheyAre)

	require.NoError(t, h.tools.Publish(t.Context()))

	list, ok := h.list(t, side)
	require.True(t, ok)
	assert.Contains(t, list.Instructions, "ada")
	assert.NotEmpty(t, list.Tools)
}

// outOfTurn says every call is of no turn its caller has in hand.
type outOfTurn struct{ message.Service }

func (outOfTurn) Caller(context.Context, string, string) (string, error) {
	return "", message.ErrNoTask
}

// [safety] A call of no turn its caller has in hand reaches no tool.
func TestServer_RefusesACallOfAnotherChatsTurn(t *testing.T) {
	h, side := furtherChat(t, func(s message.Service) daemon.Chats { return outOfTurn{s} })
	require.NoError(t, h.tools.ReadyChat(t.Context(), side, "ada"))

	refused := h.call(t, side, bottool.ListWaits, map[string]any{})

	assert.True(t, refused.IsError)
	assert.Contains(t, text(t, refused), "no turn in hand")
}

// [safety] A chat whose list was not put is said so, and takes no turn.
func TestServer_ReadyChatSaysAListWasNotPut(t *testing.T) {
	h, _ := furtherChat(t, asTheyAre)

	// The daemon is gone.
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))

	assert.Error(t, h.tools.ReadyChat(t.Context(), "chat-1", "ada"))
}
